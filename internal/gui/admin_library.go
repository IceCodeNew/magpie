package gui

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/library"
)

// The management API's Library routes (new_niu_ma on X): the Library's
// instructions and skills, written from a script on another computer
// without Git sync, by a key that carries Library (access.Key.Library) and
// nothing else under AdminPath needs (gateway's admin decides who reaches
// them). Each write is the Library page's own (POST /api/library/…), so
// the two can't drift; what they answer is cut down to the instructions,
// or the skills, since the page's whole view carries the MCP servers, and
// with them their keys and headers.
//
// Left out on purpose: the MCP servers, plugins, hooks, subagents and the
// rest, a skill from a folder on this computer or over SSH (git would sign
// in with this computer's own key, library.RemoteSkillSource), a skill
// installed into a project's folder, and a skill's files read or edited
// one by one.

// adminLibrarySkillActions are the skills actions the API takes.
var adminLibrarySkillActions = []string{"install", "update", "update-all", "remove", "rm", "agents", "auto-update"}

// adminSkillsJSON is what the skills routes answer: the Library's skills,
// whether they update by themselves, and what a write did.
type adminSkillsJSON struct {
	Skills           []library.SkillView `json:"skills"`
	AutoUpdateSkills bool                `json:"autoUpdateSkills"`
	Result           *library.Result     `json:"result,omitempty"`
}

func adminSkills(res *library.Result) (adminSkillsJSON, error) {
	v, err := library.Read(nil)
	out := adminSkillsJSON{Skills: []library.SkillView{}, Result: res}
	if v != nil {
		out.Skills, out.AutoUpdateSkills = v.Skills, v.AutoUpdateSkills
	}
	return out, err
}

func adminResultError(w http.ResponseWriter, status int, code, msg string, res *library.Result) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct {
		Error  map[string]string `json:"error"`
		Result *library.Result   `json:"result,omitempty"`
	}{map[string]string{"message": msg, "type": "permission_error", "code": code}, res})
}

// adminLibraryRoutes adds the Library's routes to mux, served by app's.
func adminLibraryRoutes(mux *http.ServeMux, app http.Handler) {
	toApp := func(w http.ResponseWriter, r *http.Request, to string, body []byte) {
		// what the key has installed is fetched as anyone could, never
		// with the user's GitHub token or git sign-ins (library.Anonymous)
		r2 := r.Clone(library.Anonymous(r.Context()))
		r2.URL.Path, r2.URL.RawPath = to, ""
		r2.Body = io.NopCloser(bytes.NewReader(body))
		r2.ContentLength = int64(len(body))
		app.ServeHTTP(w, r2)
	}
	mux.HandleFunc("GET /library/agents", func(w http.ResponseWriter, r *http.Request) {
		res, err := library.Glance(nil)
		if err != nil {
			adminError(w, http.StatusInternalServerError, err.Error())
			return
		}
		list := make([]map[string]string, len(res.Agents))
		for i, a := range res.Agents {
			list[i] = map[string]string{"id": a.ID, "name": a.Name}
		}
		writeJSON(w, map[string]any{"agents": list})
	})
	mux.HandleFunc("GET /library/instructions", func(w http.ResponseWriter, r *http.Request) {
		v, err := instructionsView(nil)
		if err != nil {
			adminError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, v)
	})
	// the page's save, which answers with the instructions alone
	mux.HandleFunc("POST /library/instructions/{action}", func(w http.ResponseWriter, r *http.Request) {
		action := r.PathValue("action")
		if !slices.Contains([]string{"save", "set", "agents"}, action) {
			adminError(w, http.StatusNotFound, "this action is not in the management API")
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			adminError(w, http.StatusBadRequest, err.Error())
			return
		}
		switch action {
		case "set":
			if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || len(bytes.TrimSpace(body)) == 0 {
				adminError(w, http.StatusBadRequest, "instructions/set takes non-empty text as the body: use instructions/save for JSON or empty")
				return
			}
			body, _ = json.Marshal(map[string]string{"shared": string(body)})
		case "agents":
			var in struct {
				Agents []string `json:"agents"`
			}
			if err := json.Unmarshal(body, &in); err != nil || in.Agents == nil {
				adminError(w, http.StatusBadRequest, "name the agents given the instructions in \"agents\", [] for none")
				return
			}
			body, _ = json.Marshal(in)
		}
		toApp(w, r, "/api/library/instructions/save", body)
	})
	mux.HandleFunc("GET /library/skills", func(w http.ResponseWriter, r *http.Request) {
		v, err := adminSkills(nil)
		if err != nil {
			adminError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, v)
	})
	mux.HandleFunc("POST /library/skills/{action}", func(w http.ResponseWriter, r *http.Request) {
		action := r.PathValue("action")
		if !slices.Contains(adminLibrarySkillActions, action) {
			adminError(w, http.StatusNotFound, "this action is not in the management API")
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			adminError(w, http.StatusBadRequest, err.Error())
			return
		}
		who := access.Caller(r.Context())
		if action == "rm" {
			action = "remove"
		}
		var in struct {
			Source, Dir, Name string
			Paths, Agents     []string
			Replace, Confirm  bool
		}
		if action == "install" || action == "agents" || (who.Provision() && (action == "update" || action == "remove")) {
			if err := json.Unmarshal(body, &in); err != nil {
				adminError(w, http.StatusBadRequest, err.Error())
				return
			}
		}
		switch action {
		case "install":
			if in.Dir != "" {
				adminError(w, http.StatusBadRequest, "the management API installs skills into the Library, not into a project's folder")
				return
			}
			if err := library.RemoteSkillSource(in.Source); err != nil {
				adminError(w, http.StatusBadRequest, err.Error())
				return
			}
			if who.Provision() {
				res, err := library.InstallProvisioned(library.Anonymous(r.Context()), who.KeyID, in.Source, in.Paths, in.Agents, in.Replace)
				adminProvisioned(w, res, err)
				return
			}
		case "update", "update-all":
			if who.Provision() {
				var res *library.Result
				if action == "update" {
					res, err = library.UpdateSkillSeen(in.Name, in.Replace, "")
				} else {
					res, err = library.UpdateSkills()
				}
				adminProvisioned(w, res, err)
				return
			}
		case "agents":
			if in.Agents == nil {
				adminError(w, http.StatusBadRequest, "name the agents given the skill in \"agents\", [] for none")
				return
			}
		case "remove":
			if who.Provision() {
				by, ok, err := library.ProvisionedBy(in.Name)
				if err != nil {
					adminError(w, http.StatusServiceUnavailable, "the Library can't be read: "+err.Error())
					return
				}
				if ok && by != who.KeyID && !in.Confirm {
					adminResultError(w, http.StatusForbidden, "provision_remove_guard", "this key didn't install "+strconv.Quote(in.Name)+": send \"confirm\": true to remove it all the same", nil)
					return
				}
				body, _ = json.Marshal(map[string]string{"name": in.Name})
			}
		}
		// the page's own action, its whole view put aside for the skills
		rec := httptest.NewRecorder()
		toApp(rec, r, "/api/library/skills/"+action, body)
		if rec.Code != http.StatusOK {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(rec.Code)
			w.Write(rec.Body.Bytes())
			return
		}
		var did struct {
			Result *library.Result `json:"result"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &did)
		v, err := adminSkills(did.Result)
		if err != nil {
			adminError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, v)
	})
}

func adminProvisioned(w http.ResponseWriter, res *library.Result, err error) {
	_, isEdited := errors.AsType[*library.EditedError](err)
	warned, isWarned := errors.AsType[*library.WarnedError](err)
	if gone, ok := errors.AsType[*library.GoneError](err); ok {
		res, err = &library.Result{Changed: []string{}, Problems: []library.Problem{}, Gone: []string{gone.Name}}, nil
	}
	switch {
	case isEdited || isWarned:
		if isWarned && res == nil {
			res = &library.Result{Changed: []string{}, Problems: []library.Problem{}, Warned: []library.HeldUpdate{warned.HeldUpdate}}
		}
		adminResultError(w, http.StatusConflict, "library_update_held", err.Error(), res)
	case err != nil:
		adminResultError(w, http.StatusBadRequest, "library_install_failed", err.Error(), res)
	case res != nil && len(res.Warned) > 0:
		adminResultError(w, http.StatusConflict, "library_update_held", "the update brings new warnings, which the user looks at and accepts in the app", res)
	case res != nil && len(res.Unupdated) > 0:
		adminResultError(w, http.StatusBadRequest, "library_install_failed", "some skills couldn't be updated: see result.unupdated", res)
	default:
		if v, err := adminSkills(res); err != nil {
			adminError(w, http.StatusInternalServerError, err.Error())
		} else {
			writeJSON(w, v)
		}
	}
}
