package app

import (
	"bytes"
	"context"

	"xggit/internal/gitread"
)

// Identity is independent of whether the reader has been materialized. Prefer
// the foreground page and then already loaded tabs over dormant duplicates.
func (a *App) findReadingPage(s *session, repo *gitread.Repo, matches func(*page) bool) *page {
	v := a.commands.active.lifecycle
	if v == nil || v.owner != s || !a.canActivateDestination(v) || !v.originGuard.matches(a.liveOpenPageGuard(s, v.origin)) {
		return nil
	}
	var best *page
	for _, tab := range s.pages.All() {
		if tab.repo.Location() != repo.Location() || tab.repo.Identity() != repo.Identity() {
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
		if best == nil || readingPending(best) && !readingPending(tab) {
			best = tab
		}
	}
	return best
}

func (a *App) matchingReadingPage(s *session, candidate *page, content *fileContent) *page {
	return a.findReadingPage(s, candidate.repo, func(tab *page) bool {
		if !sameReadingTarget(tab, candidate, content) {
			return false
		}
		return content == nil || fixedFileRevision(content.revision) || !readingPending(tab) && matchesReadingContent(tab, candidate, content)
	})
}

func sameReadingTarget(tab, candidate *page, content *fileContent) bool {
	if tab.kind != candidate.kind {
		return false
	}
	if content != nil {
		if tab.comparisonInspection != nil || tab.mode != candidate.mode || tab.scope != candidate.scope || tab.singlePath != candidate.singlePath || tab.currentPath != candidate.currentPath {
			return false
		}
		if candidate.mode == 1 {
			// Search uses {New: oid}; a file address uses {Old: oid, New: oid}.
			single := func(c gitread.Comparison) bool { return c.New == content.revision && (c.Old == "" || c.Old == c.New) }
			return single(tab.comparison) && single(candidate.comparison)
		}
		// One side's bytes cannot establish the identity of a mutable diff.
		return candidate.comparison.Fixed() && tab.comparison == candidate.comparison && tab.side == candidate.side
	}
	if tab.kind == "file" {
		q := tab.query
		if q.Text != "" || q.Since != "" || q.Until != "" || len(q.Filters) != 0 || len(q.Exact) != 0 || len(q.Tips) != 1 {
			return false
		}
	}
	if tab.kind == "compare" {
		if candidate.comparison.Old != "" {
			// An inspected row keeps the original list but displays a different diff.
			return tab.singlePath == "" && tab.explicitCommitComparison() && tab.comparison == candidate.comparison && tab.scope == candidate.scope && tab.mode == 0
		}
		if tab.mode != candidate.mode || (tab.file.Mode == "160000") != (len(candidate.files) == 1 && candidate.files[0].Mode == "160000") {
			return false
		}
	}
	got, want := pageIdentityFor(tab), pageIdentityFor(candidate)
	return want.key != "" && got.key == want.key && got.path == want.path
}

func matchesReadingContent(tab, candidate *page, content *fileContent) bool {
	if tab.sourceRev != content.revision || tab.sourcePath != content.path || tab.largeFile || tab.body == nil {
		return false
	}
	if content.model.HasPatch() && content.mode == 0 {
		if !tab.hasDiff() || tab.file.OldPath != candidate.file.OldPath {
			return false
		}
	} else if !tab.hasSource() {
		return false
	}
	return bytes.Equal(tab.raw, content.raw)
}

func readingJob(p *page) *job {
	for _, j := range []*job{&p.historyJob, &p.detailJob, &p.fileJob} {
		if j.busy {
			return j
		}
	}
	return nil
}

func readingPending(p *page) bool {
	return pendingPageTarget(p) != nil || p.restoreReading != nil || readingJob(p) != nil || p.selectionPending || p.loadingSnapshot
}

// A snapshot read can serve multiple consumers. Only the original command
// owns activation. Its child waits for each stage without taking ownership
// of the reader, canceling it, or replaying a command on completion.
func (a *App) whenReadingReady(v *readLifecycleIntent, dest *page, ready func()) {
	e := a.commands.active
	if dest.restore != nil && readingJob(dest) == nil {
		if a.win == nil && a.uiPost == nil {
			e.fail("target_unavailable", a.tr("此命令需要应用窗口"))
			return
		}
		a.readRestoredPage(v.owner, dest)
	}
	j := readingJob(dest)
	if j == nil {
		if readingPending(dest) || !contextPageReady(dest) {
			e.fail("target_unavailable", a.tr("页面目标已变化，请重新选择"))
			return
		}
		ready()
		return
	}
	guard := a.historyOwnerGuard(v.owner, dest)
	focus := a.navigationFocus()
	var selection string
	if v.origin.kind == "search" {
		selection = resultSelectionToken(v.origin)
	}
	// Completion callbacks run on the UI thread before the next stage is
	// installed. The waiting worker only signals the UI queue, never reads a page.
	previous := j.onResult
	done := make(chan error, 1)
	j.onResult = func(err error) {
		if previous != nil {
			previous(err)
		}
		done <- err
	}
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
			if (selection != "" && selection != resultSelectionToken(v.origin)) ||
				a.navigationFocus() != focus || !a.foregroundPage(v.owner, v.origin) ||
				!guard.matches(a.liveOpenPageGuard(v.owner, dest)) || !v.originGuard.matches(a.liveOpenPageGuard(v.owner, v.origin)) ||
				(v.fixedFile == nil && a.workspaceModalOpen()) || (v.cliShow != nil && !a.cliShowCurrent(v)) {
				e.fail("view_changed", a.tr("前台现场已变化"))
				return
			}
			a.whenReadingReady(v, dest, ready)
		}, nil
	})
}
