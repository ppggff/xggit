package app

// Cross-feature coordination. Choose between matching tabs and wait for their owning tasks
// without taking over the read.

import (
	"context"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/pages"

	"xggit/internal/cmdexec"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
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
	return navigator.ChooseReader(s.pages.All(), s.showsReader, repo, func(p *page) *gitread.Repo { return p.repo }, (*page).savedReaderLocation, matches, readingPending)
}

func (a *App) matchingReadingPage(s *session, candidate *page, content *filecontent.Content) *page {
	return a.findReadingPage(s, candidate.repo, func(tab *page) bool {
		return pages.MayWaitForReader(sameReadingTarget(tab, candidate, content), content, func() bool { return readingPending(tab) }, func() bool { return matchesReadingContent(tab, candidate, content) })
	})
}

func sameReadingTarget(tab, candidate *page, content *filecontent.Content) bool {
	return tab.SameReader(candidate.State, content, pages.ReaderMatch{
		SameKey: tab.matchesReading(candidate.readingKey()), Visiting: tab.compare.Visiting(),
		ReusableFile: func() bool { return tab.timeline.ReusableFile() }, Explicit: func() bool { return tab.comparison().Explicit() },
		FileCount: candidate.files.Len(), FileMode: func() string { return candidate.files.First().Mode },
	})
}

func matchesReadingContent(tab, candidate *page, content *filecontent.Content) bool {
	return tab.MatchesContent(candidate.State, content, func(v *filecontent.Content, sameOldPath bool) bool { return tab.fileBody.SameDocument(v, sameOldPath) })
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
	return p.detail.ReadingPending(p.restorePending(), p.listWaiting(), readingJob(p) != nil, p.loadingSnapshot)
}

// The channel may outlive the consumer on cancellation. Buffer the one
// notification so an abandoned wait can never block the owner thread.
func readingCompletion(j *cmdexec.Slot) <-chan error {
	done := make(chan error, 1)
	j.AlsoObserve(func(err error) { done <- err })
	return done
}

// A snapshot read can serve multiple consumers. Only the original command
// owns activation. Its child waits for each stage without taking ownership
// of the reader, canceling it, or replaying a command on completion.
func (a *App) whenReadingReady(v *readLifecycleIntent, dest *page, ready func()) {
	e := a.commands.active
	window := pages.ReadWindow{Mounted: a.win != nil, Posted: a.uiPost != nil}
	var j *cmdexec.Slot
	decision := window.InspectReader(dest.restoreParked(), func() bool { j = readingJob(dest); return j != nil },
		func() { a.readRestoredPage(v.owner, dest) }, func() bool { return readingPending(dest) }, func() bool { return contextPageReady(dest) })
	if decision.Blocked != "" {
		e.Fail("target_unavailable", a.tr(decision.Blocked))
		return
	}
	if !decision.Wait {
		ready()
		return
	}
	guard := a.historyOwnerGuard(v.owner, dest)
	// Completion callbacks run on the UI thread before the next stage is
	// installed. The waiting worker only signals the UI queue, never reads a page.
	done := readingCompletion(j)
	a.taskRepo(&v.origin.sourceJob, v.origin.repo, "wait-reading-page", func(ctx context.Context) (func(), error) {
		if err := pages.WaitForReader(ctx, done); err != nil {
			return nil, err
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
