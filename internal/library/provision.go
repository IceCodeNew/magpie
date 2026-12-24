package library

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// InstallProvisioned handles repeatable skills/install for a provision key (#9999).
func InstallProvisioned(ctx context.Context, keyID, input string, paths, agents []string, replace bool) (*Result, error) {
	tmp := ""
	defer func() { os.RemoveAll(tmp) }()
	p, err := probeSource(ctx, input, "", func(_ string, _ *Probe, dir string) { tmp = dir })
	if err != nil {
		return nil, err
	}
	var picked []Candidate
	if len(paths) == 0 && len(p.Candidates) == 1 {
		picked = p.Candidates
	} else {
		for _, path := range paths {
			if i := slices.IndexFunc(p.Candidates, func(c Candidate) bool { return c.Path == path }); i >= 0 {
				picked = append(picked, p.Candidates[i])
			} else {
				picked = nil
				break
			}
		}
	}
	if len(picked) == 0 {
		var have []string
		for _, c := range p.Candidates {
			have = append(have, c.Path)
		}
		return nil, fmt.Errorf("name skills of %s in \"paths\", from: %s", p.Source, strings.Join(have, ", "))
	}
	in := &installed{}
	var updated, current []string
	var undone []error
	res, err := change(func(l *Library) error {
		targets := Targets()
		if k, kind, repo, ref, ok := probePlace(p); ok && l.SeenSkills[k] == nil && len(l.fromPlace(kind, repo, ref)) == 0 {
			l.offered(p, picked[0].Path, true)
		}
		for _, c := range picked {
			from := filepath.Join(p.root, filepath.FromSlash(c.Path))
			s := l.hadSkill(p.src, c, from)
			if had := l.skill(c.Name); s == nil && had != nil && followsHere(had, p.src, from) {
				s = had
			}
			if s == nil {
				added, had, skipped := len(in.added), len(in.had), len(in.skipped)
				if err := installFrom(l, p, []string{c.Path}, agents, false, in); err != nil {
					undone = append(undone, err)
				}
				for _, name := range slices.Concat(in.added[added:], in.had[had:]) {
					l.skill(name).ProvisionedBy = keyID
				}
				for _, x := range in.skipped[skipped:] {
					undone = append(undone, fmt.Errorf("%s: %s", c.Name, x.Error))
				}
				continue
			}
			src := p.src
			src.Path = c.Path
			up := &skillUpdate{name: s.Name, src: &src, adopt: true, from: from}
			if src.Kind == "git" {
				up.commit = gitHeadOf(p.root)
			}
			if edited, _ := l.editState(s, targets); !replace && (edited || !s.Source.remote() && !sameTree(skillDir(s.Name), up.from)) {
				undone = append(undone, &EditedError{Name: s.Name, From: src.Repo})
				continue
			}
			if up.check(s); up.held != nil {
				if !sameSource(s.Source, &src) {
					up.held.src, up.held.at = &src, s.Source
				}
				holdUpdate(up.held)
				undone = append(undone, &WarnedError{*up.held})
				continue
			}
			before, _, _, bOK := hashWalk(skillDir(s.Name), leaveNothing, true)
			if err := up.apply(l, targets); err != nil {
				undone = append(undone, err)
				continue
			}
			s.From, s.Calls = "", p.calls[c.Path]
			if after, _, _, aOK := hashWalk(skillDir(s.Name), leaveNothing, true); bOK && aOK && before == after {
				current = append(current, s.Name)
			} else {
				updated = append(updated, s.Name)
			}
			l.offered(p, c.Path, false)
			if agents != nil {
				s.Agents = slices.Sorted(slices.Values(agents))
			}
		}
		return nil
	})
	if res != nil {
		res.Installed, res.Updated, res.Current = slices.Concat(in.added, in.had), updated, current
	}
	return res, errors.Join(append(undone, err)...)
}

func ProvisionedBy(name string) (string, bool, error) {
	mu.Lock()
	defer mu.Unlock()
	l, err := load()
	if err != nil {
		return "", false, err
	}
	if s := l.skill(name); s != nil {
		return s.ProvisionedBy, true, nil
	}
	return "", false, nil
}
