package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/access"
)

// provisionSecret makes a provision key and gives its secret.
func provisionSecret(t *testing.T, name, level string, scopes ...string) string {
	t.Helper()
	secret, err := access.Update("add-key", access.Change{Name: name, Library: level, LibraryScopes: scopes})
	if err != nil {
		t.Fatal(err)
	}
	return secret
}

func refusalCode(w *httptest.ResponseRecorder) string {
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return body.Error.Code
}

// #9999: a provision key is refused every route of the gateway but the
// management API's, one added later included, with its Library on or off.
func TestProvisionKeyEveryRoute(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "")
	on := provisionSecret(t, "ci", access.AdminAny, access.LibraryScopeInstructions, access.LibraryScopeSkills)
	off := provisionSecret(t, "off", "off", access.LibraryScopeSkills)
	h := lanGuard(New().Handler())
	fill := strings.NewReplacer("{$}", "", "{path...}", "x", "{id...}", "x", "{call...}", "x")
	asked := 0
	for _, p := range New().routes().patterns {
		method, path, ok := strings.Cut(p, " ")
		if !ok {
			method, path = "POST", p
		}
		// dumpFirst answers GoroutinesPath to this computer before any key
		// is looked at, for a gateway stuck on a lock
		if path == AdminPath || path == "/" || path == GoroutinesPath {
			continue
		}
		path = fill.Replace(path)
		for strings.Contains(path, "{") {
			i, j := strings.Index(path, "{"), strings.Index(path, "}")
			path = path[:i] + "x" + path[j+1:]
		}
		asked++
		for name, secret := range map[string]string{"on": on, "off": off} {
			w := adminCall(h, method, path, "127.0.0.1:50000", "", secret, nil)
			if w.Code != http.StatusForbidden || refusalCode(w) != ProvisionKeyScopeCode {
				t.Errorf("%s (%s key): %d %.120s, want 403 %s", p, name, w.Code, w.Body, ProvisionKeyScopeCode)
			}
		}
	}
	if asked < 50 {
		t.Fatalf("only %d routes were asked", asked)
	}
}

// Inside the management API a provision key has its scopes' routes, at its
// level, and no page may use it. Every other key is refused as before.
func TestProvisionKeyScopes(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "")
	var seen []string
	SetAdminHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = append(seen, r.URL.Path) }))
	t.Cleanup(func() { adminHandler.Store(nil) })
	instr := provisionSecret(t, "instructions", access.AdminLocal, access.LibraryScopeInstructions)
	skills := provisionSecret(t, "skills", access.AdminAny, access.LibraryScopeSkills)
	off := provisionSecret(t, "off", "off", access.LibraryScopeSkills)
	_, plain := newCaller(t, "plain")
	h := lanGuard(New().Handler())
	const loop, lan = "127.0.0.1:50000", "192.0.2.7:50000"
	page := map[string]string{"Origin": "null"}
	for _, c := range []struct {
		what, key, from, path string
		hdr                   map[string]string
		want                  int
		code                  string
	}{
		{"its scope", instr, loop, "library/instructions", nil, 200, ""},
		{"its scope's action", skills, loop, "library/skills/install", nil, 200, ""},
		{"the agents' ids", instr, loop, "library/agents", nil, 200, ""},
		{"the other scope", instr, loop, "library/skills", nil, 403, ProvisionKeyScopeCode},
		{"the other scope's action", skills, loop, "library/instructions/set", nil, 403, ProvisionKeyScopeCode},
		{"the other scope by dot segments", skills, loop, "library/skills/%2e%2e/instructions", nil, 403, ProvisionKeyScopeCode},
		{"providers", skills, loop, "providers", nil, 403, AdminCode},
		{"providers by dot segments", skills, loop, "library/%2e%2e/providers", nil, 403, AdminCode},
		{"gateway keys", skills, loop, "gateway-keys/add-key", nil, 403, AdminCode},
		{"a local key from elsewhere", instr, lan, "library/instructions", nil, 403, AdminCode},
		{"an any key from elsewhere", skills, lan, "library/skills", nil, 200, ""},
		{"a web page", skills, loop, "library/skills", page, 403, "admin_browser_refused"},
		{"a key turned off for the Library", off, loop, "library/skills", nil, 403, AdminCode},
		{"an ordinary key", plain[0], loop, "library/skills", nil, 403, AdminCode},
	} {
		seen = nil
		w := adminCall(h, "POST", AdminPath+c.path, c.from, "", c.key, c.hdr)
		if w.Code != c.want || refusalCode(w) != c.code {
			t.Errorf("%s: %d %q, want %d %q", c.what, w.Code, refusalCode(w), c.want, c.code)
		}
		if (len(seen) > 0) != (c.want == 200) {
			t.Errorf("%s: the handler saw %v", c.what, seen)
		}
	}
}
