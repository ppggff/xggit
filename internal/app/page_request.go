package app

// Cross-feature coordination. Bind a requested page to the active repository, saved queries
// and displayed results.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/detail"
	"xggit/internal/feature/export"
	"xggit/internal/feature/history"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

type openingHost struct {
	featureHost
	owner *session
	page  *page
}

func (h openingHost) Current() pages.Source {
	return openingSource{a: h.a, owner: h.owner, origin: h.page}
}
func (h openingHost) Read(r pages.Request) (feature.Intent[pages.Host], error) {
	v, err := h.a.preparePageRequest(r)
	if err != nil {
		return nil, err
	}
	return coordinateRead[pages.Host](h.a, v), nil
}

func (a *App) preparePageRequest(r pages.Request) (*readLifecycleIntent, error) {
	v, err := a.readingOrigin(r.Command, r.Owner)
	if err != nil {
		return nil, err
	}
	step, err := r.Prepare(openingSource{a: a, owner: v.owner, origin: v.origin, v: v})
	if err != nil {
		return nil, err
	}
	v.pageAction = step
	v.operation = (*App).applyPageRequest
	a.guardPageRead(v, step.SwitchesTree)
	return a.finishReadPreparation(v)
}

type openingSource struct {
	owner  *session
	origin *page
	a      *App
	v      *readLifecycleIntent
}

func (h openingSource) Conditions() pages.Conditions {
	p := h.origin
	return p.OpeningConditions(pages.OpeningFacts{
		RestoreUnfinished: p.restoreUnfinished(), RestorePending: p.restorePending(), Reading: p.primaryJob.Busy, Covered: h.a.workspaceModalOpen(),
		DetailPending: detailTargetPending(p), ModuleBody: p.fileBody.Module() != nil, EmptyTree: p.repo.EmptyTree,
		SearchMarks: p.search.Marked().Len(), Row: p.timeline.Row(), Visible: p.timeline.Visible(), Selected: p.timeline.Selected().Len(), Regexp: p.timeline.Draft().Regexp(),
	}, func() bool { return hasSelectedHistory(p) })
}

func (h openingSource) WorkingTree() gitread.Capability {
	return h.owner.repo.Capability(gitread.CapWorkingTree)
}
func (h openingSource) RetryBlocked() string { return retryQueryDisabled(h.origin) }
func (h openingSource) RetryGuard() error {
	if p := h.origin; hasHistory(p) && p.historyFilter().Reading {
		return history.ReadNotReady()
	}
	return nil
}
func (h openingSource) Locations() pages.Locations { return openingLocations{h.owner, h.origin} }
func (h openingSource) CaptureArtifact(target string) error {
	return pages.Capture(h.v != nil, func() (*export.Artifact, error) {
		return export.NewArtifact(artifactOrigin(h.origin, target), target)
	}, func(v *export.Artifact) { h.v.artifact = v })
}
func (h openingSource) CaptureMessage() error {
	p := h.origin
	return pages.Capture(h.v != nil, func() (*auxiliaryIntent, error) {
		return h.a.resolveMessageOpen(detail.HistoryMessage(h.a.pageCommandArguments(h.owner, p), p.timeline.Row(), p.timeline.VisibleID))
	}, func(v *auxiliaryIntent) { h.v.message = v })
}
func (h openingSource) CaptureRecord(id string) error {
	return pages.Capture(h.v != nil, func() (*search.Record, error) {
		return search.ReplayRecord(h.a.prefs.Searches[recordKey(h.origin.repo)], id)
	}, func(v *search.Record) { h.v.record = v })
}

type openingLocations struct {
	owner *session
	page  *page
}

func (l openingLocations) Worktree(path string) bool {
	for _, w := range l.owner.worktrees {
		if w.Path == path {
			return true
		}
	}
	return false
}
func (l openingLocations) Stash(name string) string {
	for _, r := range l.owner.stashes {
		if r.Name == name {
			return r.OID
		}
	}
	return name
}
func (l openingLocations) CurrentRevision() string { return codeSearchRevision(l.owner, l.page) }
func (l openingLocations) Match(path, line string) error {
	_, err := l.page.search.Named(path, line)
	return err
}

func (a *App) applyPageRequest(e *cmdexec.Execution) error {
	v := lifecycleOf(e)
	if v.message != nil {
		if v.route != "search.open" || v.origin == nil || v.origin.Kind() == pagekind.Search {
			return fmt.Errorf("消息准备目标无效")
		}
		if v.message.messageRead != nil {
			return a.loadMessageIntent(e, v.message)
		}
		if err := a.publishAuxiliary(e, v.message); err != nil {
			return err
		}
		return a.coordinatePanelClose(e, "commands")
	}

	return v.pageAction.Apply(pageDestination{a, e, v})
}

func (l openingLocations) File(history bool, revision, path string) (string, string) {
	p := l.page
	return p.NavigationFile(p.repo, p.hasDiff()).Open(history, revision, path)
}
