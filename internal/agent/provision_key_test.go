package agent

import (
	"testing"

	"github.com/yetone/magpie/internal/access"
)

func TestProvisionKeyIsNoAgentsKey(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	plain, _ := access.Update("add-key", access.Change{Name: "laptop"})
	ci, _ := access.Update("add-key", access.Change{Name: "ci", LibraryScopes: []string{access.LibraryScopeSkills}})
	if !gatewayTakes(plain) || gatewayTakes(ci) {
		t.Errorf("plain=%v ci=%v", gatewayTakes(plain), gatewayTakes(ci))
	}
}
