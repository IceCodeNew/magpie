package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

func TestProviderDecisionsURL(t *testing.T) {
	mux := http.NewServeMux()
	providerRoutes(mux, nil)
	post := func(body string) {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/provider/save", strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatalf("save: %d %s", w.Code, w.Body)
		}
	}
	check := func(want string) {
		t.Helper()
		p, err := provider.Find("openai")
		if err != nil {
			t.Fatal(err)
		}
		if p.Decisions != want {
			t.Fatalf("saved Decisions URL %q, want %q", p.Decisions, want)
		}
		b, err := json.Marshal(providerInfo(*p, nil))
		if err != nil {
			t.Fatal(err)
		}
		var row map[string]any
		if err := json.Unmarshal(b, &row); err != nil {
			t.Fatal(err)
		}
		got, ok := row["decisions"].(string)
		if !ok {
			t.Fatalf("editor Decisions URL is missing from JSON: %s", b)
		}
		if got != want {
			t.Fatalf("editor Decisions URL %q, want %q", got, want)
		}
	}
	post(`{"id":"openai","preset":"openai","key":"test-key","new":true}`)
	check("https://api.openai.com/v1")
	post(`{"id":"openai","preset":"openai","chat":"https://api.openai.com/v1","decisions":" https://api.openai.com/separate/v1/ "}`)
	check("https://api.openai.com/separate/v1")
	post(`{"id":"openai","preset":"openai","name":"Renamed"}`)
	check("https://api.openai.com/separate/v1")
	post(`{"id":"openai","preset":"openai","decisions":""}`)
	check("")
}
