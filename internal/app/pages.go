package app

import (
	"bytes"
	"context"
	"path/filepath"

	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

func (a *App) refreshPage(e *uiCommandExecution, s *session, p *page) {
	if p.kind == "todo" {
		p.collaborationIndexEpoch++
		p.collaborationIndex = collaborationIndex{}
		a.maintainCollaborationIndex(s, p)
		return
	}

	if p.historyJob.busy {
		before := a.lifecycleValue(s, p, p.repo, "reading")
		after := before
		after.Phase = "refresh-deferred"
		a.publishReadLifecycle(e, "page.refresh.deferred", before, after, func() { p.refreshPending = true })
		return
	}
	a.fileCache.clear()
	s.mergeChanges = nil
	if a.current() == s && s.current() == p {
		cancelResultOpen(s)
	}
	if s.unavailable != nil {
		a.openConfigured(e, s.repo.Location(), nil)
		return
	}
	if p.restore != nil || p.restoreIdentity != nil {
		if !a.allowCommentPublication(s, p) {
			return
		}
		if p.restore == nil {
			p.restore = p.restoreIdentity
		}
		a.restoreCommandPage(e, a.commands.activeTask, s, p)
		return
	}
	r := p.repo
	a.taskNamed(&p.sourceJob, r.Location(), "refresh-repository", func(ctx context.Context) (func(), error) {
		prepared, err := historyread.Discover(ctx, r.Location(), r.Identity())
		if err != nil {
			return nil, err
		}
		fresh, refs, ws, st := prepared.Repo, prepared.Refs, prepared.Worktrees, prepared.Stashes
		return func() {
			if !a.allowCommentPublication(s, p) {
				return
			}
			a.syncCatalog(fresh)
			before := a.lifecycleValue(s, p, p.repo, "open")
			after := a.lifecycleValue(s, p, fresh, "refreshed")
			after.References, after.Worktrees, after.Stashes = len(refs), len(ws), len(st)
			if !a.publishReadLifecycle(a.commands.active, "repository.refreshed", before, after, func() {
				if s.repo.Path == fresh.Path {
					s.repo = fresh
				}
				s.refs, s.worktrees, s.stashes = refs, ws, st
				for _, page := range s.pages.All() {
					page.referenceKey = ""
				}
				p.repo = fresh
			}) {
				return
			}
			if s.repo.Path == fresh.Path {
				a.loadModules(s)
			}
			switch p.kind {
			case "history", "file", "revision":
				prepareHistoryRefresh(s, p)
				a.history(s, p, false)
			case "tag":
				a.loadTag(p)
			case "blame":
				a.loadBlame(p)
			case "artifact":
				a.loadArtifact(p)
			case "search":
				a.search(p, false)
			default:
				if refreshesSingleFile(p) {
					a.loadFile(p, p.file)
				} else {
					p.restoreFile = p.currentPath
					a.readCommandDetail(a.commands.active, p)
				}
			}
		}, nil
	})
}

// Only fixed reading targets opt in. Editable searches and explicit new
// tabs keep independent drafts even when their labels happen to match.
func (a *App) matchingReadingPage(s *session, candidate *page, content *fileContent) *page {
	v := a.commands.active.lifecycle
	if v == nil || v.owner != s || !a.canActivateDestination(v) || !v.originGuard.matches(a.liveOpenPageGuard(s, v.origin)) {
		return nil
	}
	want := pageIdentityFor(candidate)
	if want.key == "" {
		return nil
	}
	var match *page
	for _, tab := range s.pages.All() {
		if tab.kind != candidate.kind || tab.repo.Location() != candidate.repo.Location() ||
			tab.repo.Identity() != candidate.repo.Identity() || tab.restoreIdentity != nil {
			continue
		}
		if content != nil {
			if matchesReadingContent(tab, candidate, content) {
				if tab == s.current() {
					return tab
				}
				if match == nil {
					match = tab
				}
			}
			continue
		}
		if tab.kind == "file" {
			q := tab.query
			if q.Text != "" || q.Since != "" || q.Until != "" || len(q.Filters) != 0 || len(q.Exact) != 0 || len(q.Tips) != 1 {
				continue
			}
		}
		if tab.kind == "compare" {
			if candidate.comparison.Old != "" {
				// A validated comparison list must not land on a single-file subset.
				if candidate.files != nil && (tab.restore != nil || tab.detailJob.busy || len(tab.files) != len(candidate.files)) {
					continue
				}
				pair, _, paired := tab.comparisonListPair()
				if paired && pair == candidate.comparison && tab.scope == candidate.scope && tab.mode == 0 {
					return tab
				}
				continue
			}
			if tab.mode != candidate.mode || (tab.file.Mode == "160000") != (len(candidate.files) == 1 && candidate.files[0].Mode == "160000") {
				continue
			}
		}
		got := pageIdentityFor(tab)
		if got.key == want.key && got.path == want.path {
			return tab
		}
	}
	return match
}

// A prepared file has a narrower identity than a pinned comparison. Search
// uses {New: oid} and file open uses {Old: oid, New: oid} for the same blob.
// A mutable diff cannot be validated by comparing just one side's bytes.
func matchesReadingContent(tab, candidate *page, content *fileContent) bool {
	if tab.restore != nil || tab.restoreDetail != nil || tab.fileJob.busy || tab.detailJob.busy ||
		tab.comparisonInspection != nil || tab.mode != candidate.mode || tab.scope != candidate.scope ||
		tab.currentPath != candidate.currentPath || tab.sourceRev != content.revision || tab.sourcePath != content.path ||
		tab.detailsHidden || tab.largeFile || tab.body == nil {
		return false
	}
	if candidate.mode == 1 {
		single := func(c gitread.Comparison) bool { return c.New == content.revision && (c.Old == "" || c.Old == c.New) }
		if !single(tab.comparison) || !single(candidate.comparison) || !tab.hasSource() || tab.preview != 1 {
			return false
		}
	} else if !candidate.comparison.Fixed() || tab.comparison != candidate.comparison ||
		tab.file.OldPath != candidate.file.OldPath || tab.side != candidate.side || !tab.hasDiff() || tab.preview != 0 {
		return false
	}
	return bytes.Equal(tab.raw, content.raw)
}

// Return true only when the caller needs to start a new page's initial read.
func (a *App) addReadingPage(s *session, candidate *page) bool {
	if existing := a.matchingReadingPage(s, candidate, nil); existing != nil {
		a.activateLifecyclePage(s, existing)
		return false
	}
	return a.addPage(s, candidate)
}

func (a *App) filePage(s *session, source *page, rev, path, kind string) {

	if len(rev) < 40 {
		return
	}
	r := source.repo
	p := newPage(r, kind+" · "+filepath.Base(path), kind)
	p.queryPath = path
	p.query.Tips = []string{rev}
	p.sourceRev = rev
	p.currentPath = path
	p.recordReadingVisit = true
	if !a.addReadingPage(s, p) {
		return
	}
	a.recent(s, Bookmark{Kind: kind, Target: rev, Path: path, Label: kind + " · " + path})
	if kind == "file" {
		a.history(s, p, false)
	} else {
		a.loadBlame(p)
	}
}
func codeSearchRevision(s *session, source *page) string {
	rev := source.comparison.New
	if rev == "" {
		rev = source.sourceRev
	}
	if rev == "" {
		if source.repo != nil {
			rev = source.repo.Head
		} else {
			rev = s.repo.Head
		}
	}
	if source.kind == "working" {
		rev = "WORKTREE"
	}
	return rev
}
func (a *App) codeSearch(s *session, source *page) {
	rev := codeSearchRevision(s, source)
	p := newPage(source.repo, "搜索 · "+source.queryText, "search")
	p.queryText = source.queryText
	p.searchRegexp = source.searchRegexp
	p.sourceRev = rev
	if !a.addPage(s, p) {
		return
	}
	a.search(p)
}

func (a *App) stashPage(s *session, source *page, target string) {

	r := source.repo
	a.taskRepo(&source.sourceJob, r, "load-commit", func(ctx context.Context) (func(), error) {
		commit, parts, err := r.StashComparisons(ctx, target)
		if err != nil {
			return nil, err
		}
		return func() {
			p := newPage(r, "Stash · "+a.short(commit.OID), "stash")
			p.commit = commit
			p.stashParts = parts
			p.comparison = parts[0]
			if !a.addReadingPage(s, p) {
				return
			}
			a.readCommandDetail(a.commands.active, p)
		}, nil
	})
}

func (a *App) loadModules(s *session) {
	r := s.repo
	s.modules = nil
	a.taskRepo(&s.moduleJob, r, "load-submodules", func(ctx context.Context) (func(), error) {
		if r.Head == "" {
			return nil, nil
		}
		files, err := r.Tree(ctx, r.Head)
		if err != nil {
			return nil, err
		}
		var modules []gitread.File
		for _, f := range files {
			if f.Mode == "160000" {
				modules = append(modules, f)
			}
		}
		return func() { s.modules = modules }, nil
	})
}
func (s *session) releaseBranchWindows() {
	if s.branchWindows != nil {
		s.branchWindows.Close()
		s.branchWindows = nil
	}
}

func (s *session) stop() {
	s.releaseBranchWindows()
	if s.external != nil {
		s.external.job.stop()
	}
	s.versionFilesJob.stop()
	s.recentJob.stop()
	s.locateJob.stop()
	s.workJob.stop()
	s.moduleJob.stop()
	seen := map[*page]bool{}
	stop := func(p *page) {
		if p == nil || seen[p] {
			return
		}
		seen[p] = true
		p.sourceJob.stop()
		p.locationJob.stop()
		p.metadataJob.stop()
		p.stopHistoryWorkers()
		p.referenceJob.stop()
		stopPreviewResources(p)
		p.historyJob.stop()
		p.detailJob.stop()
		p.statsJob.stop()
		p.fileJob.stop()
		p.treeJob.stop()
		p.searchReading.job.stop()
	}
	for _, p := range s.pages.All() {
		stop(p)
	}
	for _, p := range s.workPages {
		stop(p)
	}
}

func (a *App) retireRepository(target *session) {
	active := a.current()
	a.fileCache.clear()
	a.rememberCatalogSession(target)
	if active == target {
		a.openQueue = nil
		a.openJob.stop()
	} else if target.unavailable != nil && a.openJob.location == target.repo.Location() {
		// A retry is application-scoped, but closing its retained placeholder
		// still owns cancellation even after the user has switched tabs.
		a.openJob.stop()
	}
	target.stop()
}

func refreshesSingleFile(p *page) bool {
	return p.module != nil || p.kind == "compare" && p.comparison.New == "WORKTREE"
}

// Refresh keeps the reading intent while reindexing against fresh refs.
func prepareHistoryRefresh(s *session, p *page) {
	saved := capturePage(p)
	if p.dynamicReferences() {
		saved.Query.Tips = s.tips(p)
	}
	p.restoreDetail = &saved
}
