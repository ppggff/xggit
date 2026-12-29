package catalog

import (
	"fmt"
	"slices"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/repocatalog"
)

type ClosureResult struct {
	EntryID      string `json:"entryId"`
	SourceID     string `json:"sourceId"`
	CatalogSaved bool   `json:"catalogSaved"`
	Archived     bool   `json:"archived"`
	Closed       int    `json:"closed"`
}

func ClosureCommand(id string) bool {
	switch id {
	case CloseCommand, RemoveCommand, RestoreCommand:
		return true
	}
	return false
}
func (s LiveSessions[S]) ClosureTargets(change *Archiving) []S {
	var out []S
	for _, owner := range s.All {
		if ref, ok := s.Reference(owner); ok && change.Closes(ref) {
			out = append(out, owner)
		}
	}
	return out
}

func (s LiveSessions[S]) ValidateClosure(h Host, change *Archiving, targets []S) error {
	if err := change.Valid(h); err != nil {
		return err
	}
	if !slices.Equal(s.ClosureTargets(change), targets) {
		return fmt.Errorf("仓库会话已变化，请重新查询")
	}
	return nil
}

// ClosingSources is valid only for the detached workspace being prepared.
// Closing part of the sessions sharing a source would lose a reading.
type ClosingSources struct {
	sources map[string]repocatalog.Reference
	paths   map[string]bool
}

func (s LiveSessions[S]) Closing(targets []S, location func(S) string) ([]S, ClosingSources, error) {
	wanted := map[S]bool{}
	for _, o := range targets {
		wanted[o] = true
	}
	var closed []S
	removed := map[S]bool{}
	set := ClosingSources{sources: map[string]repocatalog.Reference{}, paths: map[string]bool{}}
	for _, owner := range s.All {
		if !wanted[owner] {
			continue
		}
		closed = append(closed, owner)
		removed[owner] = true
		set.paths[location(owner)] = true
		ref, ok := s.Reference(owner)
		if !ok {
			return nil, ClosingSources{}, fmt.Errorf("仓库来源未登记，请重新查询")
		}
		set.sources[ref.SourceID] = ref
		delete(wanted, owner)
	}
	if len(wanted) != 0 {
		return nil, ClosingSources{}, fmt.Errorf("仓库会话已变化，请重新查询")
	}
	for _, owner := range s.All {
		if removed[owner] {
			continue
		}
		if ref, ok := s.Reference(owner); ok {
			if _, closing := set.sources[ref.SourceID]; closing {
				return nil, ClosingSources{}, fmt.Errorf("关闭来源的会话集合不完整，请重新查询")
			}
		}
	}
	return closed, set, nil
}

// CloseReadings transfers only the affected sessions from an independent
// checkpoint. The path fallback is exclusively for records with no source ID.
func CloseReadings[S SavedSource[S]](set ClosingSources, store *repocatalog.Store, open []S, records map[string]S) ([]S, map[string]S) {
	if records == nil {
		records = map[string]S{}
	}
	kept := make([]S, 0, len(open))
	for _, saved := range open {
		ref, closed := set.sources[saved.Source()]
		if !closed && (saved.Source() != "" || !set.paths[saved.Location()]) {
			kept = append(kept, saved)
			continue
		}
		if !closed && store != nil {
			if candidate, ok := store.ResolveFirst(saved.Location()); ok {
				ref = candidate
			}
		}
		if ref.SourceID != "" {
			records[SessionKey(ref)] = saved.WithCatalogSource(ref)
		}
	}
	return kept, records
}

func (v *Archiving) Result() ClosureResult {
	ref := v.Reference()
	return ClosureResult{EntryID: ref.EntryID, SourceID: ref.SourceID, Archived: v.Archived()}
}
func (v *Archiving) Closed(ref repocatalog.Reference, b feature.LifecycleSummary, before, after cmdkernel.FactValue) cmdkernel.Effect {
	b.Operation, b.SourceID = v.Command(), ref.SourceID
	z := b
	z.Phase, z.PageID, z.PageKind = "closed", "", ""
	return cmdkernel.Effect{Kind: "repository.closed",
		Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&b), before}},
		After:  cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&z), after}}}
}

func (v *Archiving) Activated(b, z feature.LifecycleSummary) cmdkernel.Effect {
	b.Operation, z.Operation = v.Command(), v.Command()
	return cmdkernel.Effect{Kind: "repository.activated", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&b)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&z)}}}
}

// ClosingEffects resolves each source in the post-save catalog. The
// successor is activated only if closing actually changed the foreground.
// Workspace facts are captured by the host and remain opaque here.
func (s LiveSessions[S]) ClosingEffects(change *Archiving, closed []S, previous, next S, describe func(S, string) feature.LifecycleSummary, workspace func(S) (cmdkernel.FactValue, cmdkernel.FactValue)) ([]cmdkernel.Effect, error) {
	var none S
	activate := previous != next && next != none
	capacity := len(closed)
	if activate {
		capacity++
	}
	effects := make([]cmdkernel.Effect, 0, capacity)
	for _, owner := range closed {
		ref, ok := s.Reference(owner)
		if !ok {
			return nil, fmt.Errorf("仓库来源已变化")
		}
		before := describe(owner, "open")
		old, current := workspace(owner)
		effects = append(effects, change.Closed(ref, before, old, current))
	}
	if activate {
		before := feature.LifecycleSummary{Phase: "open"}
		if previous != none {
			before = describe(previous, "open")
		}
		effects = append(effects, change.Activated(before, describe(next, "activated")))
	}
	return effects, nil
}
func (r ClosureResult) AfterSave(archived bool) ClosureResult {
	r.CatalogSaved, r.Archived = true, archived
	return r
}
func (r ClosureResult) AfterClosing(count int) ClosureResult { r.Closed = count; return r }
