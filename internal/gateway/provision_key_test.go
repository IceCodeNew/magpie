package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/access"
)

func TestProvisionKeyEveryRouteAndScopes(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "")
	var seen []string
	SetAdminHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = append(seen, r.URL.Path) }))
	t.Cleanup(func() { adminHandler.Store(nil) })
	mk := func(name, level string, scopes ...string) string {
		s, err := access.Update("add-key", access.Change{Name: name, Library: level, LibraryScopes: scopes})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	codeOf := func(w *httptest.ResponseRecorder) string {
		var body struct{ Error struct{ Code string } }
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		return body.Error.Code
	}
	on, instr := mk("ci", access.AdminAny, access.LibraryScopeInstructions, access.LibraryScopeSkills), mk("instructions", access.AdminLocal, access.LibraryScopeInstructions)
	skills, off := mk("skills", access.AdminAny, access.LibraryScopeSkills), mk("off", "off", access.LibraryScopeSkills)
	_, plain := newCaller(t, "plain")
	h, page, fill, asked := lanGuard(New().Handler()), map[string]string{"Origin": "null"}, strings.NewReplacer("{$}", "", "{path...}", "x", "{id...}", "x", "{call...}", "x"), 0
	for _, p := range New().routes().patterns {
		method, path, ok := strings.Cut(p, " ")
		if !ok {
			method, path = "POST", p
		}
		if path == AdminPath || path == "/" || path == GoroutinesPath {
			continue
		}
		for path = fill.Replace(path); strings.Contains(path, "{"); {
			i, j := strings.Index(path, "{"), strings.Index(path, "}")
			path = path[:i] + "x" + path[j+1:]
		}
		asked++
		for _, secret := range []string{on, off} {
			if w := adminCall(h, method, path, "127.0.0.1:50000", "", secret, nil); w.Code != http.StatusForbidden || codeOf(w) != ProvisionKeyScopeCode {
				t.Errorf("%s: %d %.120s", p, w.Code, w.Body)
			}
		}
	}
	if asked < 50 {
		t.Fatalf("only %d routes checked", asked)
	}
	const loop, lan = "127.0.0.1:50000", "192.0.2.7:50000"
	for _, c := range []struct {
		key, from, path string
		hdr             map[string]string
		want            int
		code            string
	}{
		{instr, loop, "library/instructions", nil, 200, ""}, {skills, loop, "library/skills/install", nil, 200, ""}, {instr, loop, "library/agents", nil, 200, ""},
		{instr, loop, "library/skills", nil, 403, ProvisionKeyScopeCode}, {skills, loop, "library/instructions/set", nil, 403, ProvisionKeyScopeCode},
		{skills, loop, "library/skills/%2e%2e/instructions", nil, 403, ProvisionKeyScopeCode}, {skills, loop, "providers", nil, 403, AdminCode},
		{skills, loop, "library/%2e%2e/providers", nil, 403, AdminCode}, {skills, loop, "gateway-keys/add-key", nil, 403, AdminCode},
		{instr, lan, "library/instructions", nil, 403, AdminCode}, {skills, lan, "library/skills", nil, 200, ""},
		{skills, loop, "library/skills", page, 403, "admin_browser_refused"}, {off, loop, "library/skills", nil, 403, AdminCode}, {plain[0], loop, "library/skills", nil, 403, AdminCode},
	} {
		seen = nil
		if w := adminCall(h, "POST", AdminPath+c.path, c.from, "", c.key, c.hdr); w.Code != c.want || codeOf(w) != c.code || (len(seen) > 0) != (c.want == 200) {
			t.Errorf("%s (%s): %d %q seen=%v, want %d %q", c.path, c.from, w.Code, codeOf(w), seen, c.want, c.code)
		}
	}
}
