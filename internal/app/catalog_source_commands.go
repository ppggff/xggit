package app

// Cross-feature coordination. Resolve a source change against the catalog, page guards and
// open sessions.

import (
	"fmt"
	"iter"
	"maps"

	"xggit/internal/feature/catalog"
	"xggit/internal/gitread"
)

// catalogSourceIntent is a command that makes an entry open another source. The
// catalog knows how; the open sessions of the entry are replaced here.
type catalogSourceIntent struct {
	change                *catalog.Rebinding
	binding               *gitread.Binding
	firstGeneration       uint64
	owners                catalog.SourceOwners[*session, *page, unavailableSession]
	foreground            *session
	focusCanceled         bool
	installed, navigation bool
	owner                 *session
	page                  *page
	result                catalogSourceResult
}

type catalogSourceResult = catalog.SourceResult

func catalogSourcePageKey(p *page) string {
	return (catalog.PageIdentity{
		Kind: string(p.Kind()), Revision: p.SourceRevision(), Path: p.CurrentPath(), Comparison: p.Comparison(),
		Mode: p.Mode(), Side: p.Side(), Parent: p.info.Parent(),
		Selection: p.timeline.Selected().Revision(), Query: p.timeline.Query(),
	}).Key()
}

func (a *App) catalogSourceView() catalog.SourceView[*session, *page, unavailableSession] {
	return catalog.SourceView[*session, *page, unavailableSession]{
		LiveSessions: a.catalogSessions(), Active: (*session).current,
		PageCount:     func(s *session) int { return s.pages.Len() },
		PageAt:        func(s *session, i int) *page { return s.pages.At(i) },
		WorkPages:     func(s *session) iter.Seq2[string, *page] { return maps.All(s.workPages) },
		OfflineRecord: func(s *session) unavailableSession { return s.unavailable },
		Guard:         a.historyOwnerGuard, Key: catalogSourcePageKey,
	}
}

func (h catalogHost) CanRebind() error {
	if reason := h.a.catalogChangeDisabled(); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	if h.a.win == nil && h.a.uiPost == nil {
		return fmt.Errorf("此命令需要应用窗口")
	}
	return nil
}

func (a *App) resolveCatalogSource(change *catalog.Rebinding) (*catalogSourceIntent, error) {
	v := &catalogSourceIntent{change: change, firstGeneration: a.catalog.Slot().Seq + 1, foreground: a.current()}
	if change.Command() == catalog.SelectSourceCommand {
		if saved, ok := a.catalogReading(change.Reference()); ok {
			change.Reopen(gitread.Placeholder(saved.Path).Path)
		}
	}
	var err error
	if err := v.change.Reach(a.gitExecutor()); err != nil {
		return nil, err
	}
	base := v.change.Base()
	v.owners, err = a.catalogSourceView().Capture(base.EntryID)
	if err != nil {
		return nil, err
	}
	v.binding, err = a.bindingForTask(v.change.Executor())
	if err != nil {
		return nil, err
	}
	v.result = catalogSourceResult{EntryID: base.EntryID, SourceID: v.change.Reference().SourceID}
	return v, nil
}

func (a *App) catalogSourceOwnersValid(v *catalogSourceIntent) bool {
	return a.catalogSourceView().Current(v.change.Base().EntryID, v.owners)
}

func (a *App) catalogSourceValid(v *catalogSourceIntent) error {
	if err := v.change.Valid(a.catalogHost()); err != nil {
		return err
	}
	return v.owners.Validate(v.installed, v.focusCanceled,
		func() bool { return a.catalogSourceOwnersValid(v) }, a.current,
		func() bool {
			return v.owner != nil && v.page != nil && !v.owner.unavailable.Present() && a.liveOpenPageGuard(v.owner, v.page).SourceEpoch != 0
		})
}
