package app

// Cross-feature coordination. Bind a requested page to the active repository, saved queries
// and displayed results.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/detail"
	"xggit/internal/feature/export"
	"xggit/internal/feature/pages"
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
	searchPage := p.kind == pagekind.Search
	historyPage := hasHistory(p)
	marked := false
	if searchPage {
		marked = p.search.Marked().Len() > 0
	} else if historyPage {
		marked = hasSelectedHistory(p)
	}
	return pages.Conditions{
		RestoreUnfinished: p.restoreUnfinished(), RestorePending: p.restorePending(), Reading: p.primaryJob.Busy, Covered: h.a.workspaceModalOpen(),
		DetailPending: detailTargetPending(p), Module: p.file.Mode == "160000" || p.fileBody.Module() != nil,
		CurrentPath: p.currentPath, EmptyTree: p.repo.EmptyTree,
		Search: searchPage, History: historyPage, HistoryRow: p.timeline.Row() >= 0 && p.timeline.Row() < p.timeline.Visible(),
		Marked: marked, Pair: p.timeline.Selected().Len() == 2 && p.Comparison.New != "" && p.Comparison.Old != "",
		Regexp: p.timeline.Draft().Regexp(),
	}
}

func (h openingSource) WorkingTree() gitread.Capability {
	return h.owner.repo.Capability(gitread.CapWorkingTree)
}
func (h openingSource) RetryBlocked() string { return retryQueryDisabled(h.origin) }
func (h openingSource) RetryGuard() error {
	if p := h.origin; hasHistory(p) && p.historyFilter().reading {
		return historyReadNotReady()
	}
	return nil
}
func (h openingSource) Locations() pages.Locations { return openingLocations{h.owner, h.origin} }
func (h openingSource) CaptureArtifact(target string) error {
	value, err := export.NewArtifact(artifactOrigin(h.origin, target), target)
	if err != nil {
		return err
	}
	if h.v != nil {
		h.v.artifact = value
	}
	return nil
}
func (h openingSource) CaptureMessage() error {
	p := h.origin
	message, err := h.a.resolveMessageOpen(detail.MessageRequest{Address: detail.Address{Repository: h.a.repositoryCommandKey(h.owner), Page: p.id}, Target: p.timeline.VisibleID(p.timeline.Row())})
	if err != nil {
		return err
	}
	h.v.message = message
	return nil
}
func (h openingSource) CaptureRecord(id string) error {
	for _, v := range h.a.prefs.Searches[recordKey(h.origin.repo)] {
		if v.ID == id {
			v.Query = v.Query.Whole()
			h.v.record = &v
			return nil
		}
	}
	return fmt.Errorf("页面目标已变化，请重新选择")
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
		if v.route != "search.open" || v.origin == nil || v.origin.kind == pagekind.Search {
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

func fileLocation(p *page, file gitread.File, side int) pages.FileLocation {
	return pages.FileLocation{Repo: p.repo, Comparison: p.Comparison, File: file, Scope: p.Scope, Side: side, Current: p.currentPath, Source: p.sourceRev}
}

func fileNavigationSide(p *page) int {
	return fileLocation(p, p.file, p.Side).NavigationSide(p.preview, p.hasDiff())
}

func (l openingLocations) File(history bool, revision, path string) (string, string) {
	p := l.page
	return fileLocation(p, p.file, fileNavigationSide(p)).Open(history, revision, path)
}
