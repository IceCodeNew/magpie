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

// InstallProvisioned is skills/install for a provision key (#9999), which a
// pipeline runs again on every push: a skill the library has from the same
// repository, or one of the user's that repository's would take the place
// of (followsHere), is updated to what input names now, another tag of it
// included. Only a skill this call adds is recorded as keyID's
// (Skill.ProvisionedBy). One the user has already stays theirs, or
// installing over it would let the key remove it.
//
// An update is held back that would go over files changed here
// (*EditedError, unless replace) or bring new warnings (*WarnedError); the
// other skills are installed all the same. The error joins what wasn't
// done, and the Result beside it says what was.
func InstallProvisioned(ctx context.Context, keyID, input string, paths, agents []string, replace bool) (*Result, error) {
	// a download of this call's own: one kept for others (keepProbe) could
	// miss a commit pushed since, and goes when another job probes the source
	tmp := ""
	defer func() { os.RemoveAll(tmp) }()
	p, err := probeSource(ctx, input, "", func(_ string, _ *Probe, dir string) { tmp = dir })
	if err != nil {
		return nil, err
	}
	picked, err := p.pick(paths)
	if err != nil {
		return nil, err
	}
	in := &installed{}
	var updated, current []string
	var undone []error
	res, err := change(func(l *Library) error {
		targets := Targets()
		// a repository or tag new to the library starts with what it has
		// now; in one the user follows, the skills added since are still
		// theirs to be told of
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
				// had: an install cut short left its files, listed now
				for _, name := range slices.Concat(in.added[added:], in.had[had:]) {
					l.skill(name).ProvisionedBy = keyID
				}
				for _, x := range in.skipped[skipped:] {
					undone = append(undone, fmt.Errorf("%s: %s", c.Name, x.Error))
				}
				continue
			}
			same, err := l.updateTo(s, p, c, targets, replace)
			if err != nil {
				undone = append(undone, err)
				continue
			}
			if same {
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

// pick is the candidates at paths, each of which must be one: a pipeline's
// mistyped path fails before anything is changed. With none named, it is
// the only one there is.
func (p *Probe) pick(paths []string) ([]Candidate, error) {
	if len(paths) == 0 && len(p.Candidates) == 1 {
		return p.Candidates, nil
	}
	var picked []Candidate
	for _, path := range paths {
		i := slices.IndexFunc(p.Candidates, func(c Candidate) bool { return c.Path == path })
		if i < 0 {
			picked = nil
			break
		}
		picked = append(picked, p.Candidates[i])
	}
	if len(picked) == 0 {
		var have []string
		for _, c := range p.Candidates {
			have = append(have, c.Path)
		}
		return nil, fmt.Errorf("name skills of %s in \"paths\", from: %s", p.Source, strings.Join(have, ", "))
	}
	return picked, nil
}

// updateTo puts the probed skill c in the place of the library's s, which
// follows p's source, its ref included, from then on. same is whether its
// files were those already.
func (l *Library) updateTo(s *Skill, p *Probe, c Candidate, targets []*Target, replace bool) (same bool, err error) {
	src := p.src
	src.Path = c.Path
	up := &skillUpdate{name: s.Name, src: &src, adopt: true, from: filepath.Join(p.root, filepath.FromSlash(c.Path))}
	if src.Kind == "git" {
		up.commit = gitHeadOf(p.root)
	}
	edited, _ := l.editState(s, targets)
	// one with no source to compare with is the user's as it is
	if !replace && (edited || !s.Source.remote() && !sameTree(skillDir(s.Name), up.from)) {
		return false, &EditedError{Name: s.Name, From: src.Repo}
	}
	if up.check(s); up.held != nil {
		if !sameSource(s.Source, &src) {
			up.held.src, up.held.at = &src, s.Source
		}
		holdUpdate(up.held)
		return false, &WarnedError{*up.held}
	}
	before, _, _, beforeOK := hashWalk(skillDir(s.Name), leaveNothing, true)
	if err := up.apply(l, targets); err != nil {
		return false, err
	}
	s.From = ""
	s.Calls = p.calls[c.Path]
	after, _, _, afterOK := hashWalk(skillDir(s.Name), leaveNothing, true)
	return beforeOK && afterOK && before == after, nil
}

// ProvisionedBy is the id of the provision key that added the skill called
// name, "" for one it didn't come from; ok is false when the library has no
// such skill.
func ProvisionedBy(name string) (keyID string, ok bool, err error) {
	mu.Lock()
	defer mu.Unlock()
	l, err := load()
	if err != nil {
		return "", false, err
	}
	s := l.skill(name)
	if s == nil {
		return "", false, nil
	}
	return s.ProvisionedBy, true, nil
}
