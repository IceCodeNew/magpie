package agent

import (
	"testing"

	"github.com/yetone/magpie/internal/access"
)

// A provision key (#9999) reaches no model: an agent left holding one isn't
// shown as going through magpie, where each of its turns would be refused.
func TestProvisionKeyIsNoAgentsKey(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	plain, err := access.Update("add-key", access.Change{Name: "laptop"})
	if err != nil {
		t.Fatal(err)
	}
	ci, err := access.Update("add-key", access.Change{Name: "ci", LibraryScopes: []string{access.LibraryScopeSkills}})
	if err != nil {
		t.Fatal(err)
	}
	if !gatewayTakes(plain) || gatewayTakes(ci) {
		t.Errorf("an ordinary key %v, a provision key %v; want true, false", gatewayTakes(plain), gatewayTakes(ci))
	}
}
