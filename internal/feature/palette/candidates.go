package palette

import (
	"slices"
	"xggit/internal/bookmark"
	"xggit/internal/gitread"
)

// Offer selects a registered provider by field. It never receives the
// live host. A provider may intentionally suppress the generic menu by
// returning no candidates.
type Offer[T any] func(field string) (T, bool)

// Candidates keeps submitted IDs and optional presentation labels from
// the same field observation. Ordinary fields only supply IDs.
type Candidates struct {
	IDs    []string
	Labels map[string]string
}

func (previous Offer[T]) For(field string, provider T) Offer[T] {
	return func(name string) (T, bool) {
		if field == name {
			return provider, true
		}
		if previous != nil {
			return previous(name)
		}
		var zero T
		return zero, false
	}
}

// RankedValues uses the same sorting and deduplication for a ready list.
// The temporary buffer stays local, and only the visible results escape.
func RankedValues(needle string, values []string) []string {
	out := NewSuggestions(needle)
	out.Add(values...)
	return out.Values()
}

func Ranked(needle string, fill func(*Suggestions)) []string {
	out := NewSuggestions(needle)
	fill(out)
	return out.Values()
}
func SuggestionLabel(value string, custom bool, label func(string) string) string {
	if !custom {
		return value
	}
	return label(value)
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

func (source Offer[T]) Candidates(name string, resolve func(T) Candidates, current func(string) string, defaults Sources) Candidates {
	if source != nil {
		if provider, ok := source(name); ok {
			return resolve(provider)
		}
	}
	needle := current(name)
	if name == "path" {
		return Candidates{IDs: pathSuggestions(needle, defaults.Paths)}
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
		return Candidates{IDs: RankedValues(needle, defaults.Requests())}
	}
	return Candidates{IDs: out.Values()}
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
