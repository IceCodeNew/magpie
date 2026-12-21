package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// An explicit Decisions base overrides Chat, while clearing it restores the legacy fallback.
func TestDecisionsExplicitBase(t *testing.T) {
	openai, _ := decidingProviders(t)
	var hits int
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path != "/separate/v1/decisions" || r.Header.Get("Authorization") != "Bearer sk-openai" {
			t.Errorf("unexpected request: %s, authorization present %v", r.URL.Path, r.Header.Get("Authorization") != "")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, decisionAnswer)
	}))
	defer up.Close()
	p, err := provider.Find("openai")
	if err != nil {
		t.Fatal(err)
	}
	p.Decisions = up.URL + "/separate/v1/decisions/"
	if err := provider.Save(*p); err != nil {
		t.Fatal(err)
	}
	code, raw := postJSON(t, New(), "/v1/decisions", decisionAsked("openai/gpt-6-luna"))
	if code != 200 || hits != 1 || len(openai.all()) != 0 || !strings.Contains(raw, "visible_damage") {
		t.Fatalf("explicit base: status %d, hits %d, shared hits %d, response %s", code, hits, len(openai.all()), raw)
	}
	p.Decisions = ""
	if err := provider.Save(*p); err != nil {
		t.Fatal(err)
	}
	code, raw = postJSON(t, New(), "/v1/decisions", decisionAsked("openai/gpt-6-luna"))
	if code != 200 || len(openai.all()) != 1 || hits != 1 {
		t.Fatalf("cleared base: status %d, shared hits %d, response %s", code, len(openai.all()), raw)
	}
}
