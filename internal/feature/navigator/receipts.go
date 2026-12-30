package navigator

import (
	"encoding/json"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// Receipts is private to one admitted execution, not part of a saved trail.
// A command may publish several times. Each sequence and each recent target
// may affect the user's reading history only once.
type Receipts struct {
	through uint64
	started bool
	recent  map[string]bool
}

func (r *Receipts) Accept(request string, receipt cmdkernel.Receipt) bool {
	if receipt.ExecutionID != request || receipt.Sequence == 0 || receipt.Sequence <= r.through {
		return false
	}
	r.through = receipt.Sequence
	return true
}
func (r Receipts) Through() uint64 { return r.through }
func (r *Receipts) FirstDestination() bool {
	if r.started {
		return false
	}
	r.started = true
	return true
}
func (r *Receipts) first(key string) bool {
	if r.recent[key] {
		return false
	}
	if r.recent == nil {
		r.recent = map[string]bool{}
	}
	r.recent[key] = true
	return true
}
func (r *Receipts) FirstVisit(v Record) bool {
	raw, _ := json.Marshal(v)
	return r.first("navigator:" + string(raw))
}
func (r *Receipts) FirstRepository(path string) bool { return r.first("repository:" + path) }
func RebuildOnly(id string, registered func(string) bool) bool {
	switch id {
	case "catalog.edit", "page.refresh", "page.query.retry", "navigation.back", "navigation.forward", "history.load", "file.history.configure", "file.load":
		return true
	}
	return registered(id)
}

// Visibility is sampled on delivery. Only navigation reads are sensitive
// to a focus change. Background work may still update its own page.
type Visibility[F comparable] struct {
	Locate, Activate, Scope, Catalog, Canceled bool
	Command                                    string
	Start, CatalogStart                        F
}

func (v Visibility[F]) Visible(current func() F) bool {
	if v.Locate {
		return v.Activate && v.Start == current()
	}
	switch v.Command {
	case "repo.open", "repo.ssh.open", "worktree.activate":
		return v.Start == current() && (v.Command != "worktree.activate" || v.Activate)
	}
	if v.Catalog {
		return !v.Canceled && v.CatalogStart == current()
	}
	if v.Scope || v.Command == "page.refresh" {
		return v.Activate && v.Start == current()
	}
	return true
}

// EffectPage reads a stable tab order during receipt delivery. Unavailable
// sessions offer zero pages. Nothing retains a live tab list or its iterator.
func EffectPage[O, P comparable](key cmdkernel.Owner, count int, session func(int) (O, int),
	page func(O, int) (P, string, *gitread.Repo), source func(string) (string, bool)) (O, P) {
	var noOwner O
	var noPage P
	if key.RepoIdentity == "" || key.PageID == "" {
		return noOwner, noPage
	}
	var matchedOwner O
	var matchedPage P
	found := false
	for i := range count {
		owner, pages := session(i)
		for j := range pages {
			p, id, repo := page(owner, j)
			if id != key.PageID || repo == nil || repo.Identity() != key.RepoIdentity || key.Worktree != "" && repo.Path != key.Worktree {
				continue
			}
			if key.SourceID != "" {
				ref, ok := source(repo.Location())
				if !ok || ref != key.SourceID {
					continue
				}
			}
			if found {
				return noOwner, noPage
			}
			matchedOwner, matchedPage, found = owner, p, true
		}
	}
	return matchedOwner, matchedPage
}
