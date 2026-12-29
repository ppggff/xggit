package navigator

import (
	"encoding/json"
	"iter"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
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

// An active workspace fact wins over lifecycle and ordinary targets. It
// deliberately has no worktree field.
type EffectAddress struct{ Repository, Source, Worktree, PageID string }

func AddressOf(t cmdkernel.Target, active *EffectAddress) EffectAddress {
	if active != nil {
		return *active
	}
	if v := feature.LifecycleFact.In(t); v != nil {
		return EffectAddress{v.Repository, v.SourceID, v.Worktree, v.PageID}
	}
	id := t.Owner.PageID
	if t.DestinationPageID != "" {
		id = t.DestinationPageID
	}
	return EffectAddress{t.Owner.RepoIdentity, t.Owner.SourceID, t.Owner.Worktree, id}
}

func EffectPage[O, P comparable](key EffectAddress, sessions iter.Seq2[int, O], available func(O) bool, pages func(O) iter.Seq2[int, P], identity func(P) (string, *gitread.Repo), source func(string) (string, bool)) (O, P) {
	var noOwner O
	var noPage P
	if key.Repository == "" || key.PageID == "" {
		return noOwner, noPage
	}
	for _, owner := range sessions {
		if !available(owner) {
			continue
		}
		for _, p := range pages(owner) {
			id, repo := identity(p)
			if id != key.PageID || repo.Identity() != key.Repository || key.Worktree != "" && repo.Path != key.Worktree {
				continue
			}
			if key.Source != "" {
				ref, ok := source(repo.Location())
				if !ok || ref != key.Source {
					continue
				}
			}
			return owner, p
		}
	}
	return noOwner, noPage
}
