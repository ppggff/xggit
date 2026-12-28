package cli

import (
	"xggit/internal/automation"
	"xggit/internal/workspacesnapshot"
)

// Opening a search still observes the effective foreground filter. A branch
// filter also requires a matching discussion index.
type FindAccess struct {
	Todo, Table, ContentRead, Unavailable bool
	Branch                                func() string
	Editable, Modal, Panel                func() bool
	Index                                 func() (ready bool, installed, wanted string)
}

func (g Scope) FindAvailability(registered, foreground bool, observe func() FindAccess) string {
	if !g.CanWrite() || !registered {
		return "collaboration_access_required"
	}
	if !foreground {
		return "view_not_foreground"
	}
	a := observe()
	switch {
	case !a.Todo && !a.Table:
		return "unsupported_page"
	case a.Table && !a.ContentRead:
		return "content_read_disabled"
	case a.Unavailable || !a.Editable() || a.Modal() || a.Panel():
		return "view_not_ready"
	}
	if a.Todo && a.Branch() != "" {
		ready, current, want := a.Index()
		if !ready || current != want {
			return "view_not_ready"
		}
	}
	return "available"
}

type FindHits struct {
	Index, Count int
	Current      Object
}

// A token check does not materialize any targets. This projection runs only
// when preparing a response and reads the active list at most once.
func (v FindView[W]) WithPosition(instance, page string, find workspacesnapshot.AppListFind, todo, comparison bool, l LocateView, table func() (int, int), list func() FindHits) FindView[W] {
	if v.Availability != "available" {
		return v
	}
	v.Mode, v.Page = "filter", page
	if !find.Enabled {
		return v
	}
	v.Mode = "locate"
	if !todo {
		if !comparison {
			v.Status, v.Incomplete, v.CanRetry = l.Status, l.Incomplete, l.Action == "retry"
		}
		v.Index, v.Count = table()
		if v.Index > 0 {
			v.Target = &ViewTarget{Kind: "commit", Commit: find.Current}
		}
		return v
	}
	hits := list()
	v.Index, v.Count = hits.Index, hits.Count
	if v.Index > 0 && hits.Current.Number != 0 {
		v.Target = &ViewTarget{Kind: hits.Current.Kind, Ref: hits.Current.Ref(instance)}
	}
	return v
}

// Keep only the latest accepted history operation. Never retain the input,
// page pointer or Git data. A timeout or lost reply can only read this result.
type SearchReceipt[F comparable] struct {
	operation, action, scope string
	page, intent             uint64
	focus                    F
}

func AcceptedSearch[F comparable](local bool, r automation.UIRequest, history, comparison bool, page, intent uint64, focus func() F) SearchReceipt[F] {
	if local && r.Operation != "" && history && !comparison {
		return SearchReceipt[F]{r.Operation, r.Find.Action, r.Find.Scope, page, intent, focus()}
	}
	return SearchReceipt[F]{}
}
func (v SearchReceipt[F]) Accepts(local, write bool, id string) bool {
	return local && write && id != "" && id == v.operation
}
func (v SearchReceipt[F]) Result(page, intent uint64, focus F, history, comparison bool) (*automation.UIFindRequest, bool) {
	if v.page != page || v.intent != intent || v.focus != focus || !history || comparison {
		return nil, false
	}
	return &automation.UIFindRequest{Action: v.action, Scope: v.scope}, true
}
