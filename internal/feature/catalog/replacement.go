package catalog

import (
	"fmt"
	"iter"
	"slices"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/repocatalog"
)

// Worktrees is a detached reading. Only the main page moves between the
// visible and parked sets. Secondary tabs retain their raw inputs and IDs.
type Worktrees[P any] struct {
	Location      string
	Active        int
	Pages, Parked []P
}

// Switch reports when the host also needs to take the new main page's
// input and fold state. A brand-new session retains its default inputs.
func (v *Worktrees[P]) Switch(location string, fresh func() P, path func(*P) string) bool {
	if len(v.Pages) == 0 {
		v.Pages = []P{fresh()}
		v.Location, v.Active = location, 0
		return false
	}
	if v.Location == location {
		return false
	}
	old := v.Pages[0]
	main := fresh()
	var kept []P
	captured := false
	oldPath := path(&old)
	for i := range v.Parked {
		p := &v.Parked[i]
		switch path(p) {
		case location:
			main = *p
		case oldPath:
			if !captured {
				kept = append(kept, old)
				captured = true
			}
		default:
			kept = append(kept, *p)
		}
	}
	if !captured {
		kept = append(kept, old)
	}
	v.Pages[0], v.Parked = main, kept
	v.Location, v.Active = location, 0
	return true
}

type Replacement[S comparable] struct {
	Kept, Retired []S
	Selected, At  int
}

// Replace occupies the first affected tab position. A newer unrelated
// foreground choice remains selected.
func (owners SourceOwners[S, P, W]) Replace(all iter.Seq2[int, S], target, current S) (Replacement[S], error) {
	retiring := map[S]bool{}
	next := Replacement[S]{At: -1}
	for _, o := range owners {
		if o.session != target {
			retiring[o.session] = true
			next.Retired = append(next.Retired, o.session)
		}
	}
	for _, s := range all {
		if s == target || retiring[s] {
			if next.At < 0 {
				next.At = len(next.Kept)
			}
			continue
		}
		next.Kept = append(next.Kept, s)
	}
	if next.At < 0 {
		return Replacement[S]{}, fmt.Errorf("原来源运行集合已变化")
	}
	next.Kept = slices.Insert(next.Kept, next.At, target)
	next.Selected = slices.Index(next.Kept, current)
	if next.Selected < 0 {
		next.Selected = next.At
	}
	return next, nil
}

// ReplaceReadings mirrors the tab plan in the detached checkpoint. Even if
// two sources coalesced during discovery, use the entry known at admission
// to identify old readings. Only the selected source leaves the parked map.
func ReplaceReadings[S SavedSource[S]](change *Rebinding, ref repocatalog.Reference, reused bool, at int, saved S, sessions []S, parked map[string]S) ([]S, map[string]S) {
	if parked == nil {
		parked = map[string]S{}
	}
	before, base := change.Before(), change.Base()
	var kept []S
	for _, reading := range sessions {
		current, found := before.Resolve(reading.Source())
		if !found {
			current, found = before.Resolve(reading.Location())
		}
		if !found || current.EntryID != base.EntryID {
			kept = append(kept, reading)
			continue
		}
		if current != ref || !reused {
			parked[SessionKey(current)] = reading.WithCatalogSource(current)
		}
	}
	delete(parked, SessionKey(ref))
	return slices.Insert(kept, min(at, len(kept)), saved), parked
}

// StagePanel always settles the live editor after a write. Only an open
// replacement also needs the pending catalog window in its checkpoint.
func (v *Rebinding) StagePanel(h Host, open bool, window *SavedWindow) (Settled, []Rename, bool) {
	next := v.Settled(h)
	if !open {
		return next, nil, false
	}
	return next, next.Save(window), true
}

// Transition describes the source that actually changes. A same-page
// reload must not be observed as a navigation.
type Transition[S any] struct {
	Prior S
	Kind  string
}

func (owners SourceOwners[S, P, W]) Transition(front, target S, reused bool, location func(S) string, proposed string) Transition[S] {
	if reused {
		kind := "repository.reloaded"
		if location(target) != proposed {
			kind = "repository.worktree.applied"
		}
		return Transition[S]{Prior: target, Kind: kind}
	}
	prior := owners[0].session
	for _, o := range owners {
		if o.session == front {
			prior = front
			break
		}
	}
	return Transition[S]{Prior: prior, Kind: "repository.reconfigured"}
}
func (t Transition[S]) Navigates() bool { return t.Kind != "repository.reloaded" }
func (t Transition[S]) Effect(before, after feature.LifecycleSummary, source string, refs, trees, stashes int) cmdkernel.Effect {
	after.SourceID = source
	after.References, after.Worktrees, after.Stashes = refs, trees, stashes
	return cmdkernel.Effect{Kind: t.Kind, Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&after)}}}
}

// Retiring a replaced session preserves its last page identity in the fact.
func Retired(before feature.LifecycleSummary) cmdkernel.Effect {
	after := before
	after.Phase = "closed"
	return cmdkernel.Effect{Kind: "repository.closed", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&after)}}}
}
func (r SourceResult) WithInstallation(reused bool, retired int) SourceResult {
	r.Installed, r.ReusedSession, r.Retired = true, reused, retired
	return r
}
