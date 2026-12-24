package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/access"
)

// #9999: a provision key's whole life from the command line, and nothing of
// an ordinary key's.
func TestProvisionKeyCLI(t *testing.T) {
	helpHome(t)
	// from the command line's own entry, which refuses a flag it doesn't know
	run := func(args ...string) (string, error) {
		out, err := runOut(t, append([]string{"provision-key"}, args...)...)
		return strings.TrimSpace(out), err
	}
	must := func(args ...string) string {
		t.Helper()
		out, err := run(args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return out
	}
	plain, err := access.Update("add-key", access.Change{Name: "Laptop"})
	if err != nil {
		t.Fatal(err)
	}
	laptop, _ := access.Authenticate(plain)

	secret := must("add", "ci-library", "--scope", "library.instructions,library.skills")
	who, ok := access.Authenticate(secret)
	if !ok || !who.Provision() || who.Library != access.AdminLocal || len(who.LibraryScopes) != 2 {
		t.Fatalf("made: %+v %v", who, ok)
	}
	remote, _ := access.Authenticate(must("add", "--any", "--scope", "library.skills", "remote"))
	if remote.Library != access.AdminAny {
		t.Errorf("--any: %q", remote.Library)
	}

	list := must("list")
	if !strings.Contains(list, "ci-library") || !strings.Contains(list, "library.instructions,library.skills") || strings.Contains(list, "Laptop") || strings.Contains(list, secret) {
		t.Errorf("list:\n%s", list)
	}
	must("scope", who.KeyID, "library.skills")
	must("reach", who.KeyID, "any")
	if now, _ := access.Authenticate(secret); now.Library != access.AdminAny || !slices.Equal(now.LibraryScopes, []string{access.LibraryScopeSkills}) {
		t.Errorf("after scope and reach: %+v", now)
	}
	rotated := must("rotate", who.KeyID)
	if _, ok := access.Authenticate(secret); ok {
		t.Error("the secret before rotate still opens")
	}
	if now, ok := access.Authenticate(rotated); !ok || !now.Provision() {
		t.Errorf("rotated: %+v %v", now, ok)
	}
	must("revoke", who.KeyID)
	if _, ok := access.Authenticate(rotated); ok {
		t.Error("a revoked key still opens")
	}
	must("remove", who.KeyID)

	keys, _ := access.List()
	for _, args := range [][]string{
		{"add", "x"}, {"add", "--scope", "library.skills"}, {"add", "x", "--scope"}, {"add", "x", "--scope", ""},
		{"add", "x", "--scope", "library.mcp"}, {"add", "x", "--scop", "library.skills"}, {"add", "x", "y", "--scope", "library.skills"},
		{"reach", remote.KeyID, "off"}, {"scope", remote.KeyID, ""}, {"rotate"}, {"mint", "x"},
		{"rotate", laptop.KeyID}, {"revoke", laptop.KeyID}, {"remove", laptop.KeyID}, {"remove", "Laptop"},
	} {
		if out, err := run(args...); err == nil {
			t.Errorf("%v was taken: %s", args, out)
		}
	}
	if after, _ := access.List(); len(after) != len(keys) {
		t.Errorf("%d keys, want %d", len(after), len(keys))
	}
	if _, ok := access.Authenticate(plain); !ok {
		t.Error("the ordinary key was changed")
	}
}
