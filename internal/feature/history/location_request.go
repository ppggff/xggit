package history

import (
	"fmt"
	"slices"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/searchterm"
)

type LocateRoute struct {
	Request      Plan
	Main, Latest bool
}

func (v Plan) LocateRoute(id, source string) (LocateRoute, error) {
	if id != "history.latest" && id != "history.locate" {
		return LocateRoute{}, fmt.Errorf("missing location contract: %s", id)
	}
	latest := id == "history.latest"
	if latest {
		v.Target = "HEAD"
	}
	return LocateRoute{Request: v, Main: latest || source == "automation", Latest: latest}, nil
}

type MainLocation struct {
	Active, Present, SameRepository, Busy bool
	Kind                                  pagekind.Kind
	Dormant, Inputs, MatchingSnapshot     bool
}

func (v MainLocation) Check() error {
	if !v.Active || !v.Present || v.Kind != pagekind.History || !v.SameRepository || v.Busy || v.Dormant && (!v.Inputs || !v.MatchingSnapshot) {
		return fmt.Errorf("主历史尚未就绪")
	}
	return nil
}

func (r LocateRoute) MainTarget(target, reference, oid string) (string, string, string) {
	if r.Latest {
		return "latest", "", ""
	}
	if r.Request.Target == "HEAD" {
		oid = ""
	}
	return target, reference, oid
}

func LocationAvailable(closing, panel bool) error {
	if closing {
		return fmt.Errorf("应用正在关闭")
	}
	if panel {
		return fmt.Errorf("请先关闭当前面板")
	}
	return nil
}
func (v Plan) Destination(path, head string, refs []gitread.Ref) (Destination, error) {
	return (LocateRequest{Target: v.Target, Worktree: v.Worktree, Revision: v.Revision}).Resolve(path, head, refs)
}
func (v Plan) SearchLocation(d historyread.Draft) (Plan, bool) {
	text, locate := v.SearchDestination(d)
	if !locate {
		return Plan{}, false
	}
	return Plan{Target: text}, true
}

func (s State) WithLocationDraft(args Plan) State {
	d := s.Draft()
	if args.Query != nil {
		d = d.WithText(*args.Query)
	}
	if args.Kind != "" {
		d = d.WithKind(searchterm.Kind(args.Kind))
	}
	if args.Regexp != nil {
		d = d.WithRegexp(*args.Regexp)
	}
	return s.WithDraft(d)
}

func LocationInput(target cmdkernel.Target, side, original string) cmdkernel.Effect {
	before, after := target.Clone(), target.Clone()
	before.Reference = original
	kind := "history.location.requested"
	if side != "" {
		kind = "sidebar.cursor.applied"
		after.Reference = side
	}
	return cmdkernel.Effect{Kind: kind, Before: before, After: after}
}

type LocationInputState struct {
	Target, OID                string
	Kind                       pagekind.Kind
	Busy, Latest, Refresh, All bool
	PageSize, AutoLimit        int
}

func (v LocationInputState) StopPrimary() bool {
	return v.Kind.Traits().List == pagekind.Commits && !v.Refresh
}

// PrepareLocation resolves names from the applied scope only. An explicit
// refresh must pass through a repository read even for an already listed OID.
func (s State) PrepareLocation(v LocationInputState, repo *gitread.Repo, refs []gitread.Ref, trees []gitread.Worktree, index *gitread.HistoryIndex) (Location, *Located) {
	scope := s.AppliedRange(v.Kind == pagekind.File)
	q := scope.Query()
	list := v.Kind.Traits().List == pagekind.Commits
	if !v.Refresh {
		q = scope.Resolve(repo, refs, trees)
		if list && !v.Busy && slices.Equal(s.Tips(), q.Tips) {
			for _, co := range s.All() {
				if co.OID == v.OID {
					return Location{}, &Located{KeepWindow: true, Commit: co}
				}
			}
		}
	}
	target := v.OID
	if target == "" {
		target = v.Target
	}
	return Location{Scope: scope.Starting(q, v.PageSize), Index: index, Folds: s.Folds(), Target: target, All: v.All, Latest: v.Latest, Refresh: v.Refresh, FromHistory: list, AutoLimit: v.AutoLimit}, nil
}

type LocationState struct {
	RequestID         string `json:"requestId"`
	Reference         string `json:"reference,omitempty"`
	Commit            string `json:"commit,omitempty"`
	SourcePageID      string `json:"sourcePageId"`
	DestinationPageID string `json:"destinationPageId"`
	Phase             string `json:"phase"`
}

func (v LocationState) Observed(selected []gitread.Commit, destination string, pending bool) *LocationState {
	v.Phase = "locating"
	if len(selected) > 0 {
		v.Commit, v.DestinationPageID = selected[0].OID, destination
		v.Phase = "reading"
		if !pending {
			v.Phase = "ready"
		}
	}
	return &v
}
