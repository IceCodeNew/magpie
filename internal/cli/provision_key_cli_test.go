package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/access"
)

func TestProvisionKeyCLI(t *testing.T) {
	helpHome(t)
	chk := func(cond bool, msg string) {
		if !cond {
			t.Error(msg)
		}
	}
	run := func(args ...string) (string, error) {
		out, err := runOut(t, append([]string{"provision-key"}, args...)...)
		return strings.TrimSpace(out), err
	}
	must := func(args ...string) string {
		out, err := run(args...)
		chk(err == nil, strings.Join(args, " "))
		return out
	}
	plain, _ := access.Update("add-key", access.Change{Name: "Laptop"})
	laptop, _ := access.Authenticate(plain)
	secret := must("add", "ci-library", "--scope", "library.instructions,library.skills")
	who, ok := access.Authenticate(secret)
	r, _ := access.Authenticate(must("add", "--any", "--scope", "library.skills", "remote"))
	list := must("list")
	chk(ok && who.Provision() && who.Library == access.AdminLocal && len(who.LibraryScopes) == 2 && r.Library == access.AdminAny, "add failed")
	chk(strings.Contains(list, "ci-library") && strings.Contains(list, "library.instructions,library.skills") && !strings.Contains(list, "Laptop") && !strings.Contains(list, secret), "list mismatch")
	must("scope", who.KeyID, "library.skills")
	must("reach", who.KeyID, "any")
	now, _ := access.Authenticate(secret)
	chk(now.Library == access.AdminAny && slices.Equal(now.LibraryScopes, []string{access.LibraryScopeSkills}), "scope/reach failed")
	rotated := must("rotate", who.KeyID)
	_, oldOK := access.Authenticate(secret)
	rotWho, rotOK := access.Authenticate(rotated)
	must("revoke", who.KeyID)
	_, revOK := access.Authenticate(rotated)
	chk(!oldOK && rotOK && rotWho.Provision() && !revOK, "rotate/revoke failed")
	must("remove", who.KeyID)
	keys, _ := access.List()
	remoteID := keys[len(keys)-1].ID
	for _, args := range [][]string{{"add", "x"}, {"add", "--scope", "library.skills"}, {"add", "x", "--scope"}, {"add", "x", "--scope", ""}, {"add", "x", "--scope", "library.mcp"}, {"add", "x", "--scop", "library.skills"}, {"add", "x", "y", "--scope", "library.skills"}, {"reach", remoteID, "off"}, {"scope", remoteID, ""}, {"rotate"}, {"mint", "x"}, {"rotate", laptop.KeyID}, {"revoke", laptop.KeyID}, {"remove", laptop.KeyID}, {"remove", "Laptop"}} {
		_, err := run(args...)
		chk(err != nil, strings.Join(args, " ")+" accepted")
	}
}
