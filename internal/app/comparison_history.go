package app

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/pagekind"
)

type comparisonHistoryQuery struct {
	old, next, path, oldPath string
	configuration            string
}

type comparisonHistoryResult struct {
	query             comparisonHistoryQuery
	history           gitread.ComparisonHistory
	exclusive, common graph.Layout
	shared            map[string]bool
	err               string
}

type comparisonHistoryRun struct {
	page  *page
	query comparisonHistoryQuery
	job   cmdexec.Slot
}

func (a *App) comparisonHistoryQuery(p *page) comparisonHistoryQuery {
	executor, err := a.configuredExecutionForLocation(p.repo.Location())
	pair, _, _ := p.comparisonListPair()
	query := comparisonHistoryQuery{old: pair.Old, next: pair.New,
		configuration: cmdkernel.Key([]any{p.repo.Location(), executor, fmt.Sprint(err)})}
	if p.comparisonFileHistory {
		query.path, query.oldPath = p.comparisonListFile()
	}
	return query
}

func comparisonHistoryVisible(p *page) bool {
	return p != nil && p.kind == pagekind.Compare && p.comparisonHistoryOpen && (p.comparisonInspection != nil || p.explicitCommitComparison() && !detailTargetPending(p)) && !p.restoreUnfinished()
}

// The timeline is read-only data derived from a visible, applied panel choice.
func (a *App) maintainComparisonHistoryRead() {
	active := &a.comparisonHistoryRead
	owner := a.current()
	var p *page
	if owner != nil {
		p = owner.current()
	}
	var query comparisonHistoryQuery
	if !a.closing && comparisonHistoryVisible(p) {
		query = a.comparisonHistoryQuery(p)
		if p.comparisonFileHistory && query.path == "" {
			p = nil
		}
	} else {
		p = nil
	}
	if active.page != p || active.query != query {
		active.job.Stop()
		active.page, active.query = p, query
	}
	if p == nil || active.job.Busy || p.comparisonHistory != nil && p.comparisonHistory.query == query || a.win == nil && a.uiPost == nil {
		return
	}
	paths := []string{}
	if query.path != "" {
		paths = append(paths, query.path)
		if query.oldPath != "" && query.oldPath != query.path {
			paths = append(paths, query.oldPath)
		}
	}
	repo := p.repo
	focus := a.navigationFocus()
	resources := a.snapshotReadResources(repo.Location())
	resourceErr := resources.err
	resources.err = nil
	a.runTask(nil, nil, &active.job, repo.Location(), "comparison-history", resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		result := &comparisonHistoryResult{query: query}
		err := resourceErr
		if err == nil {
			result.history, err = repo.ReadComparisonHistory(ctx, query.old, query.next, paths)
		}
		if err != nil {
			result.err = err.Error()
		} else {
			result.buildGraph()
		}
		return func() {
			if !a.closing && a.navigationFocus() == focus && a.foregroundPage(owner, p) && p.repo == repo && comparisonHistoryVisible(p) && a.comparisonHistoryQuery(p) == query {
				p.comparisonHistory = result
			}
		}, err
	})
}

func (v *comparisonHistoryResult) buildGraph() {
	commits := make([]gitread.Commit, 0, len(v.history.Rows))
	exclusive := make([]gitread.Commit, 0, len(v.history.Rows))
	v.shared = make(map[string]bool, len(v.history.Rows))
	for _, row := range v.history.Rows {
		commits = append(commits, row.Commit)
		if row.Side != "common" || row.Commit.OID == v.query.old || row.Commit.OID == v.query.next {
			exclusive = append(exclusive, row.Commit)
		} else {
			v.shared[row.Commit.OID] = true
		}
	}
	v.exclusive = graph.Build(exclusive, nil)
	v.common = v.exclusive
	if len(commits) != len(exclusive) {
		v.common = graph.Build(commits, nil)
	}
}

type UIComparisonHistory struct {
	Compact    bool   `json:"compact"`
	Open       bool   `json:"open"`
	ShowCommon bool   `json:"showCommon"`
	FilterFile bool   `json:"filterFile"`
	Path       string `json:"path,omitempty"`
	Status     string `json:"status"`
	OldCount   int    `json:"oldCount"`
	NewCount   int    `json:"newCount"`
	Limited    bool   `json:"limited"`
	Shallow    bool   `json:"shallow"`
	Error      string `json:"error,omitempty"`
}

func (p *page) comparisonHistoryObservation() *UIComparisonHistory {
	pair, _, paired := p.comparisonListPair()
	if p.kind != pagekind.Compare || !paired {
		return nil
	}
	v := &UIComparisonHistory{Compact: p.comparisonCompact, Open: p.comparisonHistoryOpen, ShowCommon: p.comparisonCommon, FilterFile: p.comparisonFileHistory, Status: "closed"}
	if !v.Open {
		return v
	}
	if v.FilterFile {
		v.Path, _ = p.comparisonListFile()
		if v.Path == "" {
			v.Status = "no-file"
			return v
		}
	}
	v.Status = "loading"
	if result := p.comparisonHistory; result != nil && result.query.old == pair.Old && result.query.next == pair.New && result.query.path == v.Path {
		v.Status = "ready"
		v.OldCount, v.NewCount, v.Shallow = result.history.OldCount, result.history.NewCount, result.history.Shallow
		v.Limited = v.OldCount+v.NewCount > gitread.ComparisonHistoryLimit
		if result.err != "" {
			v.Status, v.Error = "failed", result.err
		}
	}
	return v
}
