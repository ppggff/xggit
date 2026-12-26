package app

import (
	"context"
	"fmt"
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

type collaborationIndex struct {
	key     string
	ready   bool
	err     string
	matches map[string]bool
}

func (a *App) collaborationIndexKey(s *session, p *page) string {
	if a.collaboration.store == nil {
		return ""
	}
	_, projection := a.collaborationViewState(s)
	return a.collaborationIndexKeyForProjection(s, p, projection)
}
func (a *App) collaborationIndexKeyForProjection(s *session, p *page, projection *collaborationProjection) string {
	projection.listEntries()
	executor, err := a.configuredExecutionForLocation(p.repo.Location())
	ref, _ := a.catalogLookup(p.repo.Location())
	return cmdkernel.Key([]any{p.todo.Branch, s.refs, projection.anchorKey, p.repo.Location(), p.repo.Identity(), ref.SourceID, executor, fmt.Sprint(err), p.collaborationIndexEpoch})
}

// Materializes a derived Git-read cache. It never changes saved view intent or
// history ranges; restore installs the intent and lifecycle maintenance reads it.
func (a *App) maintainCollaborationIndex(s *session, p *page) {
	if p == nil || p.kind != pagekind.Todo || p.todo.Branch == "" || a.collaboration.store == nil || p.sourceJob.Busy {
		return
	}
	_, projection := a.collaborationViewState(s)
	key := a.collaborationIndexKeyForProjection(s, p, projection)
	if p.collaborationIndex.key == key && p.collaborationIndex.ready {
		return
	}
	branch := p.todo.Branch
	entries := projection.listEntries()
	repo := p.repo
	expected, err := a.configuredExecutionForLocation(repo.Location())
	ref, _ := a.catalogLookup(repo.Location())
	if err != nil {
		return
	}
	guard := a.liveOpenPageGuard(s, p)
	if guard.PageIncarnation == 0 {
		return
	}
	p.collaborationIndex = collaborationIndex{key: key}
	a.taskRepo(&p.sourceJob, repo, "comment-branch-filter", func(ctx context.Context) (func(), error) {
		// Keep original task ownership, but never publish a captured old executor
		// under the independently computed current configuration key.
		binding := gitread.BindingFromContext(ctx)
		if binding == nil || cmdkernel.Key(binding.Executor()) != cmdkernel.Key(expected) || filecontent.SourceOf(ctx) != ref.SourceID {
			return nil, nil
		}
		matches := map[string]bool{}
		seen := map[string]bool{}
		issue := ""
		for _, e := range entries {
			oid := e.Anchor.OID
			if oid == "" || seen[oid] {
				continue
			}
			seen[oid] = true
			refs, err := repo.ContainingReferences(ctx, oid)
			if err != nil {
				issue = "部分评论的提交已不可读取，已保留其余匹配结果"
				continue
			}
			for _, ref := range refs {
				if ref == branch {
					matches[oid] = true
				}
			}
		}
		return func() {
			if !guard.Matches(a.liveOpenPageGuard(s, p)) || key != a.collaborationIndexKey(s, p) {
				return
			}
			p.collaborationIndex = collaborationIndex{key: key, ready: true, err: issue, matches: matches}
		}, nil
	})
}

type commentLocationIntent struct {
	page   *page
	repo   *gitread.Repo
	anchor collaboration.Anchor
}

func (a *App) prepareCommentLocation(s *session, p *page, target string) (*commentLocationIntent, error) {
	if a.collaboration.store == nil {
		return nil, fmt.Errorf("协作存储不可用")
	}
	state := a.collaboration.snapshot()
	var anchor collaboration.Anchor
	if strings.HasPrefix(target, "thread:") {
		th, ok := state.Threads[strings.TrimPrefix(target, "thread:")]
		if !ok || th.Space != a.collaborationSpace(s) {
			return nil, fmt.Errorf("讨论不存在")
		}
		anchor = th.Anchor
	} else {
		t, ok := state.Todos[target]
		if !ok || t.Space != a.collaborationSpace(s) {
			return nil, fmt.Errorf("事项不存在")
		}
		anchor = t.Anchor
	}
	if isWorkingComment(anchor) && anchor.Worktree != "" && anchor.Worktree != p.repo.Location() {
		for _, candidate := range s.pages.All() {
			if candidate.repo.Location() == anchor.Worktree {
				return &commentLocationIntent{candidate, candidate.repo, anchor}, nil
			}
		}
		return nil, fmt.Errorf("请先打开评论所属的工作区")
	}
	return &commentLocationIntent{p, p.repo, anchor}, nil
}

func (a *App) openCollaborationLocation(v *readLifecycleIntent) error {
	s, p, target := v.owner, v.origin, v.args.Target
	loc := v.commentLocation
	if loc == nil || loc.page.repo != loc.repo || !v.guard.Matches(a.liveOpenPageGuard(s, loc.page)) {
		return fmt.Errorf("评论所属工作区已变化，请重新选择")
	}
	anchor := loc.anchor
	if anchor.Kind == "todo" {
		return a.openTodoPage(s, p, anchor.Todo, false)
	}
	if anchor.Kind == "repo" {
		before := a.lifecycleValue(s, p, p.repo, "reading")
		after := before
		a.publishReadLifecycle(a.commands.active, "page.activated", before, after, func() {
			view := p.collaborationValue()
			view.Thread = strings.TrimPrefix(target, "thread:")
			p.installCollaborationView(view)
		})
		return nil
	}
	if isWorkingComment(anchor) {
		a.openWorkingCommentLocation(v)
		return nil
	}
	if (anchor.Kind == "comparison" || anchor.Kind == "line") && historyread.FixedRevision(anchor.New) {
		anchor.OID = anchor.New
	}
	if anchor.OID == "" {
		return fmt.Errorf("该条目没有关联提交")
	}
	if a.reuseCommentPage(v, anchor) {
		return nil
	}
	repo := p.repo
	a.taskRepo(&p.sourceJob, repo, "comment-location", func(ctx context.Context) (func(), error) {
		commit, err := repo.Commit(ctx, anchor.OID)
		if err != nil {
			return nil, err
		}
		return func() {
			q := newPage(repo, "评论位置 · "+a.short(anchor.OID), pagekind.History)
			restorePageSidebar(q, capturePageSidebar(p))
			if !a.addPage(s, q) {
				return
			}
			fileLine := anchor.Kind == "line" && anchor.Old == anchor.New
			if anchor.Kind == "line" && !fileLine {
				q.fileBody = q.fileBody.WithFull(true)
			}
			saved := capturePage(q)
			saved.Commit, saved.TopCommit = anchor.OID, anchor.OID
			saved.Selected = []string{anchor.OID}
			saved.Comparison.New = anchor.OID
			saved.Comparison.Old = repo.EmptyTree
			if len(commit.Parents) > 0 {
				saved.Comparison.Old = commit.Parents[0]
			}
			if anchor.Kind == "commit" && anchor.New == anchor.OID {
				for i, parent := range commit.Parents {
					if anchor.Old == parent {
						q.info, saved.Parent, saved.Comparison.Old = q.info.WithParent(i), i, parent
						break
					}
				}
			}
			if anchor.Kind == "comparison" || anchor.Kind == "line" {
				saved.Comparison.Old = anchor.Old
				saved.Comparison.New = anchor.New
			}
			saved.CurrentPath = anchor.Path
			if anchor.Kind == "comparison" || anchor.Kind == "line" && !fileLine {
				saved.Selected = []string{anchor.Old, anchor.New}
			}
			if fileLine {
				q.pageState, saved.Mode, q.pendingLine = q.withMode(1), 1, anchor.Line
			} else if anchor.Kind == "line" {
				frozen := anchor
				q.pendingComment = &frozen
			}

			saved.Query.Tips = s.tips(q)
			view := q.collaborationValue()
			view.Open = anchor.Kind != "line"
			view.Expanded = map[string]bool{anchorEditor(anchor): true}
			view.Thread = strings.TrimPrefix(target, "thread:")
			q.installCollaborationView(view)
			saved.Collaboration = q.savedCollaborationView()
			q.awaitList(&saved)
			a.history(s, q, false)
		}, nil
	})
	return nil
}

// Match the installed document, including the side and text of a line comment.
// The verified worktree location may have moved since the thread was created.
func (a *App) reuseCommentPage(v *readLifecycleIntent, location collaboration.Anchor) bool {
	s, loc := v.owner, v.commentLocation
	dest := a.findReadingPage(s, loc.repo, func(q *page) bool {
		if q.info.Hidden() || q.todo != nil || q.compare.Visiting() {
			return false
		}
		if !readingPending(q) {
			return matchesCommentContent(q, location)
		}
		// The saved target is only a hint. Recheck the actual anchor and
		// line context after loading, before exposing the discussion.
		saved := pendingPageTarget(q)
		if saved == nil {
			saved = q.detail.next.reading
		}
		if saved == nil || location.Worktree != "" {
			return false
		}
		switch location.Kind {
		case "commit":
			return hasHistory(q) && saved.Commit == location.OID && len(saved.Selected) <= 1
		case "comparison":
			return (q.kind == pagekind.Compare || len(saved.Selected) == 2) && saved.Comparison.Old == location.Old && saved.Comparison.New == location.New
		case "line":
			if location.Old == location.New {
				return saved.Mode == 1 && saved.CurrentPath == location.Path && saved.SourceRev == location.New
			}
			return saved.CurrentPath == location.Path && saved.Comparison.Old == location.Old && saved.Comparison.New == location.New && saved.Preview == 0
		}
		return false
	})
	if dest == nil {
		return false
	}
	a.whenReadingReady(v, dest, func() {
		if !matchesCommentContent(dest, location) {
			a.commands.active.Fail("source_changed", a.tr("原代码版本已变化"))
			return
		}
		side, line := "", 0
		if location.Kind == "line" {
			side, line = location.Side, location.Line
			if location.Old == location.New && location.Worktree == "" {
				side = "source"
			}
		}
		a.activateReadingTarget(v, dest, side, line)
	})
	return true
}

func matchesCommentContent(q *page, location collaboration.Anchor) bool {
	if location.Kind != "line" {
		return sameCollaborationAnchor(collaborationAnchor(q), location)
	}
	if location.Worktree == "" && location.Old == location.New && historyread.FixedRevision(location.New) {
		return q.preview == 1 && q.hasSource() && q.sourceRev == location.New && q.sourcePath == location.Path && location.Context != "" &&
			cliSourceLineHash(q.bodyDocumentValue().Values().Source, location.Line, location.EndLine) == location.Context
	}
	if q.preview != 0 || !q.hasDiff() || q.currentPath != location.Path {
		return false
	}
	fresh, err := collaborationLineAnchor(q, location.Side, location.Line, location.EndLine)
	if err != nil {
		return false
	}
	if location.Worktree != "" {
		return fresh.Worktree == location.Worktree && fresh.Source == location.Source && fresh.Context == location.Context
	}
	return sameCollaborationAnchor(fresh, location)
}

// Install discussion state inside the same page.activated receipt as the cursor.
func installReadingComment(v *readLifecycleIntent, dest *page) {
	anchor := v.commentLocation.anchor
	view := dest.collaborationValue()
	view.Thread = strings.TrimPrefix(v.args.Target, "thread:")
	if anchor.Kind == "line" {
		if view.Expanded == nil {
			view.Expanded = make(map[string]bool)
		}
		view.Expanded[anchorEditor(anchor)] = true
	} else {
		view.Open = true
	}
	dest.installCollaborationView(view)
}
