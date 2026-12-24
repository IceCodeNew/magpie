package access

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// addProvision makes a provision key and gives its id and secret.
func addProvision(t *testing.T, name, level string, scopes ...string) (id, secret string) {
	t.Helper()
	secret, err := Update("add-key", Change{Name: name, Library: level, LibraryScopes: scopes})
	if err != nil {
		t.Fatal(err)
	}
	keys, err := List()
	if err != nil {
		t.Fatal(err)
	}
	return keys[len(keys)-1].ID, secret
}

func accessHome(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
}

// #9999: a provision key is made with its scopes, from this computer only
// unless asked otherwise, and holds no model or MCP server.
func TestProvisionKeyIsMadeWithItsScopes(t *testing.T) {
	accessHome(t)
	_, secret := addProvision(t, "ci", "", " Library.Skills ", LibraryScopeInstructions, LibraryScopeSkills)
	who, ok := Authenticate(secret)
	if !ok || !who.Provision() || who.Library != AdminLocal || !slices.Equal(who.LibraryScopes, []string{LibraryScopeInstructions, LibraryScopeSkills}) {
		t.Fatalf("made: %+v %v", who, ok)
	}
	if !who.ModelsOff() || !who.MCPOff() {
		t.Error("a magpie that doesn't know scopes would give the key models or MCP servers")
	}
	_, secret = addProvision(t, "skills", AdminAny, LibraryScopeSkills)
	if who, _ := Authenticate(secret); who.Library != AdminAny || who.LibraryAllows(LibraryScopeInstructions) || !who.LibraryAllows(LibraryScopeSkills) {
		t.Errorf("skills alone: %+v", who)
	}
	for _, c := range []Change{
		{Name: "none", LibraryScopes: []string{}},
		{Name: "unknown", LibraryScopes: []string{"library.mcp"}},
		{Name: "level", Library: "sometimes", LibraryScopes: []string{LibraryScopeSkills}},
		{Name: "reader", ReadOnly: true, LibraryScopes: []string{LibraryScopeSkills}},
		{Name: "grouped", Group: "team", LibraryScopes: []string{LibraryScopeSkills}},
	} {
		if _, err := Update("add-key", c); err == nil {
			t.Errorf("%s was made", c.Name)
		}
	}
	if keys, _ := List(); len(keys) != 2 {
		t.Errorf("%d keys, want the 2 made: a refused one was left", len(keys))
	}
}

// A provision key's secret is in a pipeline's store, so nothing turns the
// key into one that could spend an account.
func TestProvisionKeyStaysOne(t *testing.T) {
	accessHome(t)
	id, secret := addProvision(t, "ci", AdminAny, LibraryScopeSkills)
	for _, c := range []struct {
		action string
		in     Change
	}{
		{"access-key", Change{ReadOnly: true}},
		{"access-key", Change{}},
		{"models-key", Change{Models: []string{"plan/m1"}}},
		{"models-key", Change{}},
		{"mcp-key", Change{}},
		{"admin-key", Change{Admin: AdminAny}},
		{"memory-key", Change{Memory: true}},
		{"issuer-key", Change{Issues: true}},
		{"group-key", Change{Group: "team"}},
		{"library-key", Change{Library: AdminAny, LibraryScopes: []string{}}},
	} {
		c.in.Key = id
		if _, err := Update(c.action, c.in); err == nil {
			t.Errorf("%s %+v was taken", c.action, c.in)
		}
	}
	// off, it is a provision key with nothing to reach, and on again the same
	for _, level := range []string{"off", AdminLocal} {
		if _, err := Update("library-key", Change{Key: id, Library: level}); err != nil {
			t.Fatal(err)
		}
		who, ok := Authenticate(secret)
		if !ok || !who.Provision() || !who.ModelsOff() || !who.MCPOff() || who.Admin != "" || who.Memory {
			t.Errorf("after library %s: %+v %v", level, who, ok)
		}
		if got := who.LibraryAllows(LibraryScopeSkills); got != (level == AdminLocal) {
			t.Errorf("after library %s it writes skills: %v", level, got)
		}
	}
	if err := SetProviderKeys("plan", []string{id}, nil, []string{"plan"}, nil); err == nil {
		t.Error("a provider's editor gave the key its models")
	}
	// nor is a key already in use made one
	plain, _ := addKey(t, "plain")
	if _, err := Update("library-key", Change{Key: plain, Library: AdminLocal, LibraryScopes: []string{LibraryScopeSkills}}); err == nil {
		t.Error("an ordinary key was given scopes")
	}
}

// A provision key goes into no backup, and a restore neither brings one,
// drops the one here, nor lets its secret open another key.
func TestProvisionKeyStaysOnItsComputer(t *testing.T) {
	accessHome(t)
	plainID, plain := addKey(t, "plain")
	id, secret := addProvision(t, "ci", AdminLocal, LibraryScopeSkills)
	out, err := Export()
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != plainID {
		t.Fatalf("exported %+v, want the ordinary key alone", out)
	}
	bundle := append(slices.Clone(out),
		Key{ID: "elsewhere", Name: "Elsewhere", Secret: "another-computers-key", Library: AdminAny, LibraryScopes: []string{LibraryScopeSkills}},
		Key{ID: id, Name: "same id", Secret: "same-id-other-secret"},
		Key{ID: "same-secret", Name: "same secret", Secret: secret})
	if err := Restore(bundle); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"another-computers-key", "same-id-other-secret"} {
		if who, ok := Authenticate(s); ok {
			t.Errorf("the bundle's %s opens %+v", s, who)
		}
	}
	if who, ok := Authenticate(secret); !ok || who.KeyID != id || !who.Provision() {
		t.Errorf("the provision key here opens %+v %v", who, ok)
	}
	if _, ok := Authenticate(plain); !ok {
		t.Error("the bundle's ordinary key wasn't restored")
	}
}

// Scopes this magpie doesn't know, written by a later one or by hand, give
// nothing rather than everything.
func TestProvisionKeyUnknownScopeReachesNothing(t *testing.T) {
	accessHome(t)
	_, secret := addProvision(t, "ci", AdminAny, LibraryScopeSkills)
	b, err := os.ReadFile(Path())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(), []byte(strings.ReplaceAll(string(b), LibraryScopeSkills, "library.hooks")), 0o600); err != nil {
		t.Fatal(err)
	}
	if who, ok := Authenticate(secret); !ok || !who.Provision() || who.LibraryAllows(LibraryScopeSkills) || who.LibraryAllows(LibraryScopeInstructions) {
		t.Errorf("%+v %v", who, ok)
	}
}
