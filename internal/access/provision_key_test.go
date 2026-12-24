package access

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestProvisionKeyLifecycleAndLocality(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	chk := func(cond bool, msg string) {
		if !cond {
			t.Error(msg)
		}
	}
	add := func(name, level string, scopes ...string) (string, string) {
		s, err := Update("add-key", Change{Name: name, Library: level, LibraryScopes: scopes})
		chk(err == nil, name+" add failed")
		keys, _ := List()
		return keys[len(keys)-1].ID, s
	}
	_, s1 := add("ci", "", " Library.Skills ", LibraryScopeInstructions, LibraryScopeSkills)
	w1, ok1 := Authenticate(s1)
	chk(ok1 && w1.Provision() && w1.Library == AdminLocal && slices.Equal(w1.LibraryScopes, []string{LibraryScopeInstructions, LibraryScopeSkills}) && w1.ModelsOff() && w1.MCPOff(), "made key mismatch")
	id, s2 := add("skills", AdminAny, LibraryScopeSkills)
	w2, _ := Authenticate(s2)
	chk(w2.Library == AdminAny && !w2.LibraryAllows(LibraryScopeInstructions) && w2.LibraryAllows(LibraryScopeSkills), "skills-only mismatch")
	for _, c := range []Change{{Name: "none", LibraryScopes: []string{}}, {Name: "unknown", LibraryScopes: []string{"library.mcp"}}, {Name: "level", Library: "sometimes", LibraryScopes: []string{LibraryScopeSkills}}, {Name: "reader", ReadOnly: true, LibraryScopes: []string{LibraryScopeSkills}}, {Name: "grouped", Group: "team", LibraryScopes: []string{LibraryScopeSkills}}} {
		_, err := Update("add-key", c)
		chk(err != nil, c.Name+" accepted")
	}
	for _, c := range []struct {
		action string
		in     Change
	}{{"access-key", Change{ReadOnly: true}}, {"models-key", Change{Models: []string{"plan/m1"}}}, {"mcp-key", Change{}}, {"admin-key", Change{Admin: AdminAny}}, {"memory-key", Change{Memory: true}}, {"issuer-key", Change{Issues: true}}, {"group-key", Change{Group: "team"}}, {"library-key", Change{Library: AdminAny, LibraryScopes: []string{}}}} {
		c.in.Key = id
		_, err := Update(c.action, c.in)
		chk(err != nil, c.action+" accepted")
	}
	for _, level := range []string{"off", AdminLocal} {
		_, err := Update("library-key", Change{Key: id, Library: level})
		w, ok := Authenticate(s2)
		chk(err == nil && ok && w.Provision() && w.ModelsOff() && w.MCPOff() && w.LibraryAllows(LibraryScopeSkills) == (level == AdminLocal), "level "+level)
	}
	plainID, plain := addKey(t, "plain")
	_, err := Update("library-key", Change{Key: plainID, Library: AdminLocal, LibraryScopes: []string{LibraryScopeSkills}})
	chk(SetProviderKeys("plan", []string{id}, nil, []string{"plan"}, nil) != nil && err != nil, "mutation guard failed")
	out, err := Export()
	chk(err == nil && len(out) == 1 && out[0].ID == plainID, "export mismatch")
	bundle := append(slices.Clone(out), Key{ID: "elsewhere", Name: "Elsewhere", Secret: "other-key", Library: AdminAny, LibraryScopes: []string{LibraryScopeSkills}}, Key{ID: id, Name: "same id", Secret: "same-id-other"}, Key{ID: "same-secret", Name: "same secret", Secret: s2})
	chk(Restore(bundle) == nil, "restore failed")
	_, okA := Authenticate("other-key")
	_, okB := Authenticate("same-id-other")
	wLocal, okC := Authenticate(s2)
	_, okP := Authenticate(plain)
	chk(!okA && !okB && okC && wLocal.KeyID == id && wLocal.Provision() && okP, "restore locality violated")
	b, _ := os.ReadFile(Path())
	_ = os.WriteFile(Path(), []byte(strings.ReplaceAll(string(b), LibraryScopeSkills, "library.hooks")), 0o600)
	wU, okU := Authenticate(s2)
	chk(okU && wU.Provision() && !wU.LibraryAllows(LibraryScopeSkills) && !wU.LibraryAllows(LibraryScopeInstructions), "unknown scope allowed")
}
