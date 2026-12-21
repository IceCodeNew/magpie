package provider

import "testing"

func TestDecisionsURLNormalizationAndOpenAIPreset(t *testing.T) {
	p, err := FromPreset("openai")
	if err != nil {
		t.Fatal(err)
	}
	if p.Decisions != "https://api.openai.com/v1" {
		t.Fatalf("OpenAI preset Decisions URL = %q", p.Decisions)
	}
	for _, tc := range []struct {
		in, want string
	}{
		{" api.example.com/v1/ ", "https://api.example.com/v1"},
		{"HTTP://api.example.com/v1///", "http://api.example.com/v1"},
		{"https://api.example.com/v1/decisions/", "https://api.example.com/v1"},
		{"https://api.example.com/decisions", "https://api.example.com"},
		{"", ""},
	} {
		got := normalize(Provider{ID: "test", Decisions: tc.in}).Decisions
		if got != tc.want {
			t.Errorf("normalize(%q).Decisions = %q, want %q", tc.in, got, tc.want)
		}
	}
}
