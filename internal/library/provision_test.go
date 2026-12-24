package library

import "testing"

func TestProvisionedByStaysOnThisComputer(t *testing.T) {
	sandbox(t)
	addr, _ := gitRepo(t, map[string]string{"house/SKILL.md": "---\nname: house\ndescription: House style\n---\nOne.\n"})
	if _, err := InstallProvisioned(t.Context(), "k-ci", addr, []string{"house"}, nil, false); err != nil {
		t.Fatal(err)
	}
	b, _ := Collect()
	_, _ = Put(b)
	by1, ok1, err1 := ProvisionedBy("house")
	sandbox(t)
	_, _ = Put(b)
	by2, ok2, err2 := ProvisionedBy("house")
	if by1 != "k-ci" || !ok1 || err1 != nil || by2 != "" || !ok2 || err2 != nil {
		t.Errorf("here=(%q,%v,%v) elsewhere=(%q,%v,%v)", by1, ok1, err1, by2, ok2, err2)
	}
}
