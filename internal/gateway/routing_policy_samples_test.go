package gateway

import (
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

const (
	routingIntentHard        = "hard or high-risk work"
	routingIntentProgramming = "ordinary programming work"
	routingIntentEasy        = "clearly easy work"
)

// TestRoutingPolicySamples exercises the recommended priority through the
// gateway handler. The classifier answer is a typed choice index, as the
// production classifier returns it, and the assertions use the route trace
// and response-visible provider/model.
func TestRoutingPolicySamples(t *testing.T) {
	s, _, _, classifier := intented(t,
		provider.Rule{Use: "b/big", Intent: routingIntentHard},
		provider.Rule{Use: "b/big", Intent: routingIntentProgramming},
		provider.Rule{Use: "a/small", Intent: routingIntentEasy},
	)
	cases := []struct {
		name   string
		words  string
		pick   string
		use    string
		from   string
		rule   int
		intent string
	}{
		{"cross-module debugging", "Debug a race across the cache, gateway, and session modules, then explain the root cause", "1", "b/big", "kb", 1, routingIntentHard},
		{"architecture design", "Design the migration architecture and its permission model before implementation", "1", "b/big", "kb", 1, routingIntentHard},
		{"data migration permissions", "Plan a data migration that changes authorization without breaking existing tenants", "1", "b/big", "kb", 1, routingIntentHard},
		{"ordinary code change", "Update the parser error to include the token name", "2", "b/big", "kb", 2, routingIntentProgramming},
		{"write tests", "Add unit tests for the parser's empty input case", "2", "b/big", "kb", 2, routingIntentProgramming},
		{"code review", "Review this small handler change for correctness and regressions", "2", "b/big", "kb", 2, routingIntentProgramming},
		{"short high-risk request", "Fix the auth race", "1", "b/big", "kb", 1, routingIntentHard},
		{"small mechanical edit", "Rename variable x to token in this function", "3", "a/small", "ka", 3, routingIntentEasy},
		{"read-only query", "What does this exported function return?", "3", "a/small", "ka", 3, routingIntentEasy},
		{"clear low-risk question", "What is the command to list Go tests?", "3", "a/small", "ka", 3, routingIntentEasy},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			classifier.set(tc.pick, 0)
			out, route := postOK(t, s, tc.name, chat(tc.words, nil, 0, ""))
			if !strings.Contains(out, "from "+tc.from) || route.Model != "group/r" || len(route.Tries) != 1 || route.Tries[0].ID != tc.use[:1] || route.Tries[0].Model != tc.use[2:] {
				t.Fatalf("response route: %q provider=%q model=%q tries=%+v", out, route.Provider, route.Model, route.Tries)
			}
			if route.Rule == nil || route.Rule.N != tc.rule || route.Rule.Use != tc.use || route.Rule.Classified == nil || route.Rule.Classified.Intent != tc.intent || route.Rule.Classified.Error != "" {
				t.Fatalf("rule trace: %+v", route.Rule)
			}
			if route.Kind != "" || route.Status != 200 {
				t.Fatalf("route trace: %+v", route)
			}
		})
	}
}

// TestRoutingPolicySamplesKeepSystemOneSafe verifies the same intent set
// through a real System One decision seam. Low confidence and no-intent
// answers leave the route on the group's ordinary first member.
func TestRoutingPolicySamplesKeepSystemOneSafe(t *testing.T) {
	s, _, _, decision := jevved(t, "",
		provider.Rule{Use: "b/big", Intent: routingIntentHard},
		provider.Rule{Use: "b/big", Intent: routingIntentProgramming},
		provider.Rule{Use: "a/small", Intent: routingIntentEasy},
	)
	for _, tc := range []struct {
		name, choice string
		sure         float64
		wantIntent   string
		wantRule     int
		wantUse      string
	}{
		{"typed hard choice", routingIntentHard, 0.9, routingIntentHard, 1, "b/big"},
		{"low confidence is safe", routingIntentHard, 0.2, "", 0, ""},
		{"no intent is safe", noIntent, 0.9, "", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			decision.choice, decision.sure = tc.choice, tc.sure
			out, route := postOK(t, s, tc.name, chat("Fix the authentication race in "+tc.name, nil, 0, ""))
			wantProvider, wantModel := "a", "small"
			if tc.wantUse == "b/big" {
				wantProvider, wantModel = "b", "big"
			}
			if route.Model != "group/r" || len(route.Tries) != 1 || route.Tries[0].ID != wantProvider || route.Tries[0].Model != wantModel {
				t.Fatalf("response route: %q provider=%q model=%q tries=%+v", out, route.Provider, route.Model, route.Tries)
			}
			if route.Rule == nil || route.Rule.N != tc.wantRule || route.Rule.Use != tc.wantUse {
				t.Fatalf("rule trace: %+v", route.Rule)
			}
			if tc.wantIntent == "" {
				if route.Rule.Classified == nil || route.Rule.Classified.Intent != "" {
					t.Fatalf("safe classifier trace: %+v", route.Rule)
				}
			} else if route.Rule.Classified == nil || route.Rule.Classified.Intent != tc.wantIntent || route.Rule.Classified.Sure != tc.sure {
				t.Fatalf("typed classifier trace: %+v", route.Rule.Classified)
			}
		})
	}
}

// TestCompactSampleHasItsOwnRule verifies that a compact event is classified
// by Rule.Compact before intent classification, even when intent rules exist.
func TestCompactSampleHasItsOwnRule(t *testing.T) {
	s, _, _, classifier := intented(t,
		provider.Rule{Use: "a/small", Compact: true},
		provider.Rule{Use: "b/big", Intent: routingIntentHard},
		provider.Rule{Use: "b/big", Intent: routingIntentProgramming},
		provider.Rule{Use: "a/small", Intent: routingIntentEasy},
	)
	classifier.set("1", 0)
	body := `{"model":"group/r","messages":[` +
		`{"role":"system","content":"You are a helpful AI assistant tasked with summarizing conversations."},` +
		`{"role":"user","content":"debug the permission race"},` +
		`{"role":"assistant","content":"done"},` +
		`{"role":"user","content":"Your task is to create a detailed summary of the conversation so far, paying close attention to the user's explicit requests."}]}`
	out, route := postOK(t, s, "compact-sample", body)
	if !strings.Contains(out, "from ka") || route.Provider != "a" || route.Model != "group/r" || route.Kind != KindCompact {
		t.Fatalf("compact route: %q %+v", out, route)
	}
	if route.Rule == nil || !route.Rule.Compact || route.Rule.N != 1 || route.Rule.Use != "a/small" || route.Rule.Classified != nil {
		t.Fatalf("compact rule: %+v", route.Rule)
	}
	if classifier.n() != 0 {
		t.Fatalf("compact event asked the intent classifier %d time(s)", classifier.n())
	}
}
