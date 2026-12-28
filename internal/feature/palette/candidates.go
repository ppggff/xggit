package palette

import (
	"slices"
	"xggit/internal/bookmark"
	"xggit/internal/gitread"
)

// Offer is registered once per field. A matching provider that has no
// candidates suppresses the generic menu just as a non-empty one would.
type Offer[H any] func(H, string, string) ([]string, bool)

func (previous Offer[H]) For(field string, source func(H, string) []string) Offer[H] {
	return func(h H, id, name string) ([]string, bool) {
		if name == field {
			return source(h, id), true
		}
		if previous != nil {
			return previous(h, id, name)
		}
		return nil, false
	}
}
func Ranked[H any](needle func(H) string, fill func(H, *Suggestions)) func(H, string) []string {
	return func(h H, _ string) []string {
		out := NewSuggestions(needle(h))
		fill(h, out)
		return out.Values()
	}
}
func SuggestionLabel[H any](h H, value string, label func(H, string) string) string {
	if label == nil {
		return value
	}
	return label(h, value)
}

type TargetChoices struct {
	Refs               []gitread.Ref
	Count              int
	Commit             func(int) string
	Selected, Old, New string
	HasPage            bool
}

// The common menu borrows only the selected source on demand. Path and
// commit candidates read names and IDs, never full file or commit copies.
type Sources struct {
	Repositories int
	Repository   func(int) string
	Pages        func(int) int
	Page         func(i, j int) string
	Target       func() TargetChoices
	Paths        func(add func(string))
	Requests     func() []string
}

func (source Offer[H]) Candidates(h H, id, name string, current func(string) string, defaults Sources) []string {
	if source != nil {
		if values, ok := source(h, id, name); ok {
			return values
		}
	}
	needle := current(name)
	if name == "path" {
		return pathSuggestions(needle, defaults.Paths)
	}
	out := NewSuggestions(needle)
	switch name {
	case "adapter":
		out.Add("ssh-native", "ssh-helper", "local")
	case "repository":
		for i := range defaults.Repositories {
			out.Add(defaults.Repository(i))
		}
	case "page":
		for i := range defaults.Repositories {
			for j := range defaults.Pages(i) {
				out.Add(defaults.Page(i, j))
			}
		}
	case "target":
		v := defaults.Target()
		for _, r := range v.Refs {
			out.Add(r.Name)
		}
		v.commits(out)
	case "revision":
		v := defaults.Target()
		for _, r := range v.Refs {
			out.Add(r.OID)
		}
		if v.HasPage {
			out.Add(v.Selected, v.Old, v.New)
		}
	case "requestId":
		out.Add(defaults.Requests()...)
	}
	return out.Values()
}

// Only file paths use a callback. Keep the bounded buffer for the other
// fields local to Candidates.
func pathSuggestions(needle string, fill func(func(string))) []string {
	out := NewSuggestions(needle)
	fill(out.One)
	return out.Values()
}
func (s *Suggestions) One(value string) { s.Add(value) }
func (v TargetChoices) commits(out *Suggestions) {
	for i := range min(v.Count, 100) {
		out.Add(v.Commit(i))
	}
}
func (v TargetChoices) Favorites(out *Suggestions, stars []bookmark.Bookmark, kind string, available bool) {
	for _, item := range stars {
		if item.Kind == kind {
			out.Add(item.Target)
		}
	}
	if !available {
		return
	}
	for _, r := range v.Refs {
		if r.Kind == kind {
			out.Add(r.Name)
		}
	}
	if kind == "commit" {
		v.commits(out)
	}
}

func (s *Suggestions) FavoritePaths(stars []bookmark.Bookmark, kind, target string) {
	for _, item := range stars {
		if item.Kind == kind && item.Target == target {
			s.Add(item.Path)
		}
	}
}
func (s *Suggestions) Tags(refs []gitread.Ref, revision bool) {
	for _, ref := range refs {
		if ref.Kind != "tag" {
			continue
		}
		if revision {
			s.Add(ref.ObjectOID)
		} else {
			s.Add(ref.Name)
		}
	}
}
func (s *Suggestions) Stashes(refs []gitread.Ref) {
	for _, r := range refs {
		s.Add(r.Name, r.OID)
	}
}
func (s *Suggestions) Worktrees(trees []gitread.Worktree) {
	for _, w := range trees {
		s.Add(w.Path)
	}
}
func (s *Suggestions) Folders(tree string, sidebar, files func(add func(string))) {
	if tree == "sidebar" {
		sidebar(s.One)
	} else {
		files(s.One)
	}
}
func CandidateIDs(count int, id func(int) string) []string {
	out := make([]string, count)
	for i := range out {
		out[i] = id(i)
	}
	return out
}
func BusyJobNames(count int, job func(int) (string, bool)) []string {
	out := []string{}
	seen := map[string]bool{}
	for i := range count {
		name, busy := job(i)
		if busy && !seen[name] {
			out = append(out, name)
			seen[name] = true
		}
	}
	slices.Sort(out)
	return out
}
func EnabledTargets(count int, row func(int) (string, string)) []string {
	out := []string{}
	for i := range count {
		if id, disabled := row(i); disabled == "" {
			out = append(out, id)
		}
	}
	return out
}
