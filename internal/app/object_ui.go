package app

// Cross-feature coordination. Answer object reads from current views and submit guarded UI
// commands.

import (
	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/compare"
	"xggit/internal/filebodyview"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func (a *App) selectionToken(s *session, p *page) string {
	pose, ok := p.fileBodyComponentPose()
	if !ok {
		return ""
	}
	return cli.SelectionToken(a.fileBodyScene(s, p), a.fileBodyDocumentIdentity(p), pose.Reading)
}

func (a *App) checkObjectView(r automation.ObjectRequest) *automation.Response {
	s := a.current()
	return cli.CheckObjectView(r, a.workspacePanelOpen(), s != nil && s.current() != nil, func() string { return a.cliViewToken(s, s.current()) }, func() string { return a.selectionToken(s, s.current()) })
}

func (a *App) submitObject(id string, args cli.ObjectInput, uri string) automation.Response {
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Source: "automation", Arguments: cmdexec.EncodeArgs(args)})
	next, failure := a.automation.objectOps.Record(result, uri, func(id string) bool { _, ok := a.UICommandResult(id); return ok })
	if failure.Error != nil {
		return failure
	}
	a.automation.objectOps = next
	return a.objectResult(automation.Request{}, result.RequestID)
}

func (a *App) objectResult(req automation.Request, id string) automation.Response {
	return a.automation.objectOps.Result(req, id, a.automation.ui.Operations(), a.executeCLIUI, a.UICommandResult, a.objectCurrent, func(page, commit string) bool {
		s := a.current()
		return s != nil && s.current() != nil && s.current().ID() == page && s.current().CommitID() == commit
	})
}
func (a *App) openObjectRef(req automation.Request, ref string) automation.Response {
	s := a.current()
	return cli.OpenReference(req, ref, a.cliViewToken(s, s.current()), a.executeCLIUI)
}

func (a *App) objectUI(req automation.Request, r automation.ObjectRequest, t address.Address, repo objectRepo) automation.Response {
	s := a.objectWindow(repo)
	p := s.current()
	tabs := cli.ObjectTabs{Count: s.pages.Len(), Selected: s.pages.Index(),
		ID:      func(i int) string { return s.pages.At(i).ID() },
		Caption: func(i int) (string, string) { q := s.pages.At(i); return string(q.Kind()), a.pageTitle(q) },
	}
	nav := cli.ObjectNavigation{Page: p.ID(), Table: p.hasCommitTable(),
		Commit: func(prev bool) (string, bool) {
			table := p.displayedHistory()
			return table.AdjacentCommit(prev), table.Mode != ""
		},
		File:    func(prev bool) (string, string) { return a.displayedFiles(s, p).Adjacent(prev) },
		Pending: func() bool { return detailTargetPending(p) },
	}
	return tabs.Route(r, t, repo, nav, func(id string, args cli.ObjectInput, uri string) automation.Response {
		return a.submitObject(id, args, uri)
	}, func(i int, region string) automation.Response {
		return a.readObjectPage(s, s.pages.At(i), req, r, t, repo, region)
	})
}

func (a *App) readObjectPage(s *session, p *page, req automation.Request, r automation.ObjectRequest, t address.Address, repo objectRepo, region string) automation.Response {
	if p == nil {
		return cli.Error("not_found")
	}
	g, _, err := a.cliAccess(req)
	if err != nil {
		return cli.Error("access_disabled")
	}
	u := (cliViewPort{window: a}).cliUIState(req, automation.UIRequest{Page: p.ID(), Include: r.Include}, g, true)
	if u.Error != nil {
		return u
	}
	page := cli.ObjectPage{
		ID: p.ID(), Worktree: p.repo.Location(), EmptyTree: p.repo.EmptyTree, Instance: p.commandInstance,
		Table: p.hasCommitTable(), Source: p.hasSource(), Diff: p.hasDiff(), HasFiles: p.files.Len() > 0, Todo: p.Kind() == pagekind.Todo, Discussion: p.notes.Open(),
		Pending: detailTargetPending(p) || p.fileJob.Busy, Foreground: a.foregroundPage(s, p), Hidden: p.info.Hidden(),
	}
	reads := cli.PageReads[*compare.Options]{
		Displayed: func() cli.ReadingAddress { return p.displayedReading() },
		Selection: func() string { return a.selectionToken(s, p) },
		Focus:     func() string { return a.cliUIFocus(s, p) },
		History: func() cli.ObjectHistoryRows {
			table := p.displayedHistory()
			return cli.ObjectHistoryRows{Summary: objectHistory(p, table), List: func(out cli.Data, region string, limit int) { objectHistoryList(out, table, repo, region, limit) }}
		},
		Files:      func() cli.ObjectFiles { return a.objectFiles(s, p, repo) },
		Comparison: func() *compare.Options { return comparisonOptions(p) },
		Groups:     func() []cli.MarkGroup { return a.activeCLIMarks(s, p) },
		Mark:       func(group cli.MarkGroup) automation.Response { return a.cliMarkProjection(group, s, p) },
		Panel:      a.workspacePanelOpen,
		Viewport:   func(out cli.Data, t address.Address) automation.Response { return a.objectViewport(out, p, t) },
		Body: func(out cli.Data, t address.Address, region string, around int) error {
			return objectBody(out, p, repo, t, region, around)
		},
	}
	return reads.DescribePage(req, r, t, repo, region, page, u)
}

func (a *App) objectFiles(s *session, p *page, repo objectRepo) cli.ObjectFiles {
	list := a.displayedFiles(s, p)
	return cli.ObjectFiles{
		Mode: p.Mode(), Side: p.Side(), Scope: p.Scope(), HighlightedPath: list.HighlightedPath, Comparison: p.Comparison(),
		Generation: p.files.Generation(), Options: list.Options(), Count: list.Count(),
		InOrder: p.files.InOrder, Highlighted: list.Highlighted, Row: list.Row,
		Address: func(file gitread.File) (address.Address, bool) {
			return cli.ListedAddress(p.repo, p.ReadingTarget(), p.Mode(), p.files.Directory() != nil, p.SinglePath() != "", file).FixedAddress(repo.Repository, p.repo.EmptyTree)
		},
	}
}

func objectBody(out cli.Data, p *page, repo objectRepo, t address.Address, region string, around int) error {
	return p.cliReading().Body(out, repo.Repository, p.repo.EmptyTree, t, region, around, func() (filebodyview.Reading, bool) {
		report, ok := p.fileBodyComponentPose()
		return report.Reading, ok
	}, func(side string) cli.ReadingAddress {
		return p.readingOnSide(side)
	})
}

func (a *App) objectCurrent() cli.Data {
	s := a.current()
	if s == nil || s.current() == nil {
		return nil
	}
	p := s.current()
	repo := a.collaborationSpace(s)
	instance, _ := a.cliInstance()
	return cli.CurrentObject(instance, repo, p.ID(), string(p.Kind()), p.CommitID(), (cliViewPort{window: a}).cliUIState, func() string { return a.displayedFiles(s, p).HighlightedPath })
}

func (p *page) mountedViewportRows(side string) []int {
	if _, ok := p.fileBodyComponentPose(); !ok {
		return nil
	}
	return p.bodySource.native.ViewportRows(side, automation.CLISourceLines+1)
}

func objectViewportRows(p *page, side string) []int {
	rows := p.mountedViewportRows(side)
	if len(rows) == 0 {
		return nil
	}
	return cli.ViewportRows(p.bodyDocumentValue(), side, rows)
}

func (a *App) objectViewport(out cli.Data, p *page, t address.Address) automation.Response {
	side := t.Get("side")
	return p.cliReading().Viewport(out, p.readingOnSide(side).ViewTarget, side, p.mountedViewportRows)
}
