package app

// Cross-feature coordination. Choose between matching tabs and wait for their owning tasks
// without taking over the read.

import (
	"context"

	"xggit/internal/cmdexec"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

// Identity is independent of whether the reader has been materialized. Prefer
// the foreground page and then already loaded tabs over dormant duplicates.
func (a *App) findReadingPage(s *session, repo *gitread.Repo, matches func(*page) bool) *page {
	v := lifecycleOf(a.commands.active)
	if v == nil || v.owner != s || !a.canActivateDestination(v) || !v.originGuard.Matches(a.liveOpenPageGuard(s, v.origin)) {
		return nil
	}
	return chooseReadingPage(s, repo, matches)
}
func chooseReadingPage(s *session, repo *gitread.Repo, matches func(*page) bool) *page {
	var best *page
	for _, tab := range s.pages.All() {
		if tab.repo == nil || tab.repo.Location() != repo.Location() || tab.repo.Identity() != repo.Identity() {
			continue
		}
		if saved := pendingPageTarget(tab); saved != nil && saved.Path != "" && saved.Path != repo.Location() {
			continue
		}
		if !matches(tab) {
			continue
		}
		if tab == s.current() {
			return tab
		}
		if preferReader(s, best, tab) {
			best = tab
		}
	}
	return best
}

func (a *App) matchingReadingPage(s *session, candidate *page, content *filecontent.Content) *page {
	return a.findReadingPage(s, candidate.repo, func(tab *page) bool {
		if !sameReadingTarget(tab, candidate, content) {
			return false
		}
		return content == nil || historyread.FixedRevision(content.Revision) || !readingPending(tab) && matchesReadingContent(tab, candidate, content)
	})
}

func sameReadingTarget(tab, candidate *page, content *filecontent.Content) bool {
	// An explicit open additionally requires the live reader to satisfy
	// the requested presentation. Recents may activate an inspected tab.
	if !candidate.readingKey().matches(tab) || tab.compare.Visiting() {
		return false
	}
	if tab.kind == pagekind.File {
		return tab.timeline.ReusableFile()
	}
	if tab.kind != pagekind.Compare {
		return true
	}
	if tab.mode != candidate.mode {
		return false
	}
	if content != nil {
		if tab.currentPath != candidate.currentPath {
			return false
		}
		if candidate.mode == 1 {
			return tab.Comparison.New == content.Revision
		}
		return candidate.Comparison.Fixed()
	}
	if candidate.Comparison.Old != "" {
		return tab.comparison().Explicit()
	}
	return (tab.file.Mode == "160000") == (candidate.files.Len() == 1 && candidate.files.First().Mode == "160000")
}

func matchesReadingContent(tab, candidate *page, content *filecontent.Content) bool {
	return tab.sourceRev == content.Revision && tab.sourcePath == content.Path &&
		tab.fileBody.SameDocument(content, tab.file.OldPath == candidate.file.OldPath)
}

func readingJob(p *page) *cmdexec.Slot {
	for _, j := range []*cmdexec.Slot{&p.primaryJob, p.detailReadSlot(), p.fileReadSlot()} {
		if j.Busy {
			return j
		}
	}
	return nil
}

func readingPending(p *page) bool {
	return p.restorePending() || p.listWaiting() || p.placePending() || readingJob(p) != nil || p.detail.next.selected || p.loadingSnapshot
}

// A snapshot read can serve multiple consumers. Only the original command
// owns activation. Its child waits for each stage without taking ownership
// of the reader, canceling it, or replaying a command on completion.
func (a *App) whenReadingReady(v *readLifecycleIntent, dest *page, ready func()) {
	e := a.commands.active
	if dest.restoreParked() && readingJob(dest) == nil {
		if a.win == nil && a.uiPost == nil {
			e.Fail("target_unavailable", a.tr("此命令需要应用窗口"))
			return
		}
		a.readRestoredPage(v.owner, dest)
	}
	j := readingJob(dest)
	if j == nil {
		if readingPending(dest) || !contextPageReady(dest) {
			e.Fail("target_unavailable", a.tr("页面目标已变化，请重新选择"))
			return
		}
		ready()
		return
	}
	guard := a.historyOwnerGuard(v.owner, dest)
	// Completion callbacks run on the UI thread before the next stage is
	// installed. The waiting worker only signals the UI queue, never reads a page.
	done := make(chan error, 1)
	j.AlsoObserve(func(err error) { done <- err })
	a.taskRepo(&v.origin.sourceJob, v.origin.repo, "wait-reading-page", func(ctx context.Context) (func(), error) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case err := <-done:
			if err != nil {
				return nil, err
			}
		}
		return func() {
			if !a.readingStillCurrent(v) || !guard.Matches(a.liveOpenPageGuard(v.owner, dest)) {
				e.Fail("view_changed", a.tr("前台现场已变化"))
				return
			}
			a.whenReadingReady(v, dest, ready)
		}, nil
	})
}
