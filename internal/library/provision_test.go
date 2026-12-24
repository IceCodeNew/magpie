package library

import "testing"

// A sync puts this computer's own library back over itself: the provision
// key that added a skill is still the one that may remove it. Another
// computer, which has no such key, isn't told of it.
func TestProvisionedByStaysOnThisComputer(t *testing.T) {
	sandbox(t)
	addr, _ := gitRepo(t, map[string]string{"house/SKILL.md": "---\nname: house\ndescription: House style\n---\nOne.\n"})
	if _, err := InstallProvisioned(t.Context(), "k-ci", addr, []string{"house"}, nil, false); err != nil {
		t.Fatal(err)
	}
	b, err := Collect()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Put(b); err != nil {
		t.Fatal(err)
	}
	if by, ok, err := ProvisionedBy("house"); by != "k-ci" || !ok || err != nil {
		t.Errorf("after a restore here: %q %v %v", by, ok, err)
	}
	sandbox(t)
	if _, err := Put(b); err != nil {
		t.Fatal(err)
	}
	if by, ok, err := ProvisionedBy("house"); by != "" || !ok || err != nil {
		t.Errorf("on another computer: %q %v %v", by, ok, err)
	}
}
