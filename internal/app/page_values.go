package app

import (
	"strings"
	"xggit/internal/detailread"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/searchterm"
)

func fileNavigationTarget(r *gitread.Repo, revision, path string) bool {
	return historyread.FixedRevision(revision) && revision != r.EmptyTree && path != ""
}

func fileSource(r *gitread.Repo, c gitread.Comparison, f gitread.File, scope string, side int) (string, string) {
	return detailread.FileSource(r, c, f, scope, side)
}

func (a *App) parentShort(id string, parents []string) string {
	n := len(a.short(id))
	for _, other := range parents {
		if other == id {
			continue
		}
		for n < len(id) && strings.HasPrefix(other, id[:n]) {
			n++
		}
	}
	return id[:n]
}

func comparisonLabel(a *App, p *page) string {
	if p.Comparison.Old == "" {
		return a.short(p.Comparison.New)
	}
	if p.selected.Len() == 2 || p.kind == pagekind.Compare && p.comparisonInspection == nil || p.Comparison.New != p.commit.OID || p.parent > 0 || len(p.commit.Parents) > 1 || p.kind == pagekind.Stash {
		return a.short(p.Comparison.Old) + " → " + a.short(p.Comparison.New)
	}
	return a.short(p.commit.OID)
}

func identityQuery(name, email string) string {
	if email != "" {
		return "<" + email + ">"
	}
	return name
}

func codeSearchRevision(s *session, source *page) string {
	rev := source.Comparison.New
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
	if source.kind == pagekind.Working {
		rev = "WORKTREE"
	}
	return rev
}

func (p *page) draftIsExpression() bool {
	d := p.draft
	return searchterm.IsExpression(searchterm.KindID(d.Kind()), d.Text(), d.Regexp())
}

// Dynamic references retain names, rather than the OIDs they resolved to during
// the last read. Fixed revisions/exact sets keep their own domain query.
func (p *page) dynamicReferences() bool {
	return p != nil && p.kind != pagekind.File && (p.referenceMode == "all" || p.referenceMode == "selected")
}

// A manual refresh discovers repository metadata before it starts the list
// job. The same source slot can also serve unrelated file or comment reads.
func (p *page) sourceRefreshing() bool {
	return p.loadingSnapshot || p.sourceJob.Busy && p.sourceJob.Operation == "refresh-repository"
}

func (p *page) historySourcePending() bool { return p.restoreUnfinished() || p.sourceRefreshing() }

func cancelResultOpen(s *session) {
	if s != nil {
		s.versionFilesJob.Stop()
		s.recentJob.Stop()
		s.recentJob.Err = ""
	}
	if s != nil && s.current() != nil && s.current().kind == pagekind.Search && s.current().fileJob.Busy {
		s.current().fileJob.Stop()
	}
}

// A single large history can stay parked while a non-history tab is visible.
// Its graph edges are shared with that same live page. Bound the incremental
// row metadata, ancestry lists and badges independently of the graph width.
const parkedHistoryCommits = 80_000

func (s *session) releaseBranchWindows() {
	if s.branchWindows != nil {
		s.branchWindows.Close()
		s.branchWindows = nil
	}
}

// Called inside the original refresh or location commit. The page owns its
// repository descriptor. Reference and worktree names belong to the session.
func (s *session) installPageMetadata(p *page, fresh historyread.Repository) {
	if s.repo.Path == fresh.Repo.Path {
		s.repo = fresh.Repo
	}
	s.refs, s.worktrees, s.stashes = fresh.Refs, fresh.Worktrees, fresh.Stashes
	for _, page := range s.pages.All() {
		page.referenceKey = ""
	}
	p.pageState = p.withRepo(fresh.Repo)
}
