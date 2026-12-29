package presentation

import (
	"fmt"
	"iter"
	"strconv"
	"strings"
	"xggit/internal/logview"
	"xggit/internal/operationsview"
)

// FieldPage describes live incarnations only. Two sessions may contain
// the same saved tab ID; the mounted session takes precedence.
type FieldPage struct{ Repository, Page, Records, Outline uint64 }

type FieldSources struct {
	Page                                                    func(id string) (FieldPage, bool)
	Repository                                              func(identity string) (uint64, bool)
	Theme                                                   func(run, key string) string
	Catalog, Versions, Settings                             func(run string) string
	Form                                                    func() (uint64, string)
	Library, Operations, Diagnostic, Navigator, Connections func() uint64
}

// Lifetime scopes native undo and pending edits without changing the
// semantic key persisted for the caret.
func (f FieldSources) Lifetime(run, key string) string {
	if tail, ok := strings.CutPrefix(key, "page/"); ok {
		id, _, _ := strings.Cut(tail, "/")
		p, ok := f.Page(id)
		if !ok {
			return run + ":unmounted-page"
		}
		var scene uint64
		if strings.HasSuffix(key, "/search-records") {
			scene = p.Records
		}
		if strings.HasSuffix(key, "/toc") {
			scene = p.Outline
		}
		return p.lifetime(run, scene)
	}
	if tail, ok := strings.CutPrefix(key, "repo/"); ok {
		if id, sidebar := strings.CutSuffix(tail, "/sidebar"); sidebar {
			if epoch, ok := f.Repository(id); ok {
				return fmt.Sprintf("%s:%d", run, epoch)
			}
		}
	}
	if strings.HasPrefix(key, "theme/") {
		return f.Theme(run, key)
	}
	if strings.HasPrefix(key, "catalog/") || strings.HasPrefix(key, "profile/") {
		return f.Catalog(run)
	}
	if strings.HasPrefix(key, "version-files/") {
		return f.Versions(run)
	}
	if strings.HasPrefix(key, "commands/argument/") {
		session, id := f.Form()
		return fmt.Sprintf("%s:form:%d:%s", run, session, id)
	}
	if key == "command-library/query" {
		return fmt.Sprintf("%s:command-library:%d", run, f.Library())
	}
	if key == operationsview.FilterKey {
		return fmt.Sprintf("%s:operations:%d", run, f.Operations())
	}
	if key == logview.QueryKey {
		return fmt.Sprintf("%s:diagnostic:%d", run, f.Diagnostic())
	}
	if key == "navigator" {
		return fmt.Sprintf("%s:navigator:%d", run, f.Navigator())
	}
	if strings.HasPrefix(key, "settings/") {
		return f.Settings(run)
	}
	if strings.HasPrefix(key, "ssh/") {
		return fmt.Sprintf("%s:%d", run, f.Connections())
	}
	return run
}

// FieldOwner gives the foreground repository priority when a saved
// field exists in more than one worktree. A miss falls back to tab order.
func FieldOwner[S comparable, V any](front S, count int, at func(int) S, resolve func(S) (V, bool)) (S, V, bool) {
	var none S
	if front != none {
		if value, ok := resolve(front); ok {
			return front, value, true
		}
	}
	for i := range count {
		s := at(i)
		if s == none || s == front {
			continue
		}
		if value, ok := resolve(s); ok {
			return s, value, true
		}
	}
	var zero V
	return none, zero, false
}

// FieldTarget checks open pages before parked ones in the same repository.
// The common active-tab lookup never needs to enumerate the worktree map.
func FieldTarget[P comparable](id string, count int, at func(int) P, parked func() iter.Seq2[string, P], key func(P) string) (P, bool) {
	var none P
	for i := range count {
		if p := at(i); p != none && key(p) == id {
			return p, true
		}
	}
	return parkedField(id, parked(), key)
}

// A range over a function can allocate the result variables even when
// the loop is never entered. Keep it out of the ordinary open-tab path.
func parkedField[P comparable](id string, entries iter.Seq2[string, P], key func(P) string) (P, bool) {
	var none P
	for _, p := range entries {
		if p != none && key(p) == id {
			return p, true
		}
	}
	return none, false
}

// Three decimal uint64 values and their separators fit in 63 bytes.
// Build just the suffix here and preserve an arbitrary run identifier.
func (p FieldPage) lifetime(run string, scene uint64) string {
	var suffix [63]byte
	b := suffix[:0]
	for _, value := range [...]uint64{p.Repository, p.Page, scene} {
		b = strconv.AppendUint(append(b, ':'), value, 10)
	}
	return run + string(b)
}
