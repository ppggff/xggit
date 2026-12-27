package app

// Cross-feature coordination. Read the foreground view, permissions and current selection
// together.

import (
	"xggit/internal/feature/cli"

	"slices"

	"xggit/internal/automation"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/filebodyview"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/sourceread"

	"github.com/egoist/mygo/ui/editor"
)

type cliUIView = cli.View[UIHistoryWindow]
type cliViewFrame struct {
	a          *App
	owner      *session
	page       *page
	req        automation.Request
	view       automation.UIRequest
	scope      cliScope
	registered bool
	out        *cliUIView
}

func (a *App) cliViewToken(s *session, p *page) string {
	if !a.foregroundPage(s, p) {
		return ""
	}
	// Guard relative navigation against reusing a token after only the table
	// changed (a fold, comparison filter, gap read or inspection).
	rows := ""
	if p.hasComparisonTable() {
		rows = cmdkernel.Key([]any{p.historyListProjection().key, p.compare.Find(), p.compare.Visiting()})
	} else if hasHistory(p) {
		rows = historyReadingRowsToken(p)
	}
	// The active diff side belongs to the reader, independent of file.side.
	// A newly loaded directory can change file.next without changing the
	// selected file, sort or filter. Scrolling and folding keep this order.
	return cmdkernel.Key([]any{a.fileBodyScene(s, p), a.fileBodyDocumentIdentity(p), p.preview, p.displayedReading().side, p.commit.OID, p.timeline.Selected().Revision(), rows, p.timeline.Row(),
		p.fileJob.Seq, p.fileJob.Busy, p.detailJob.Seq, p.detailJob.Busy, p.primaryJob.Seq, p.primaryJob.Busy, p.detail.next.selected,
		p.files.Generation(), p.files.Options(), p.todoListValue().Selected, a.automation.ui.steering, p.info.Hidden(), p.files.Hidden(), a.workspaceModalOpen()})
}

func (a *App) cliUIPage(g cliScope, id string) (*session, *page, string) {
	if id == "" {
		s := a.current()
		if s != nil && s.current() != nil && a.cliUIRepository(g, a.collaborationSpace(s)) {
			return s, s.current(), "ready"
		}
		if s != nil {
			return nil, nil, "inaccessible"
		}
		return nil, nil, "unavailable"
	}
	for _, s := range a.sessions.All() {
		if !a.cliUIRepository(g, a.collaborationSpace(s)) {
			continue
		}
		for _, p := range s.pages.All() {
			if p.id == id {
				return s, p, "ready"
			}
		}
	}
	return nil, nil, "inaccessible"
}

func (a *App) cliUIRepository(g cliScope, repo string) bool {
	if a.catalog.Store() == nil || !g.Allows(repo) {
		return false
	}
	entry, ok := a.catalog.Store().Snapshot().Entries[repo]
	return ok && !entry.Archived
}

func (a *App) cliUIState(req automation.Request, r automation.UIRequest, g cliScope, registered bool) automation.Response {
	s, p, status := a.cliUIPage(g, r.Page)
	v := cliUIView{SchemaVersion: 1, Instance: req.Instance, Run: req.Run, Readiness: status, Selection: []cli.ViewTarget{}}
	if p == nil {
		return cli.Response(v, true)
	}
	frame := cliViewFrame{a: a, owner: s, page: p, req: req, view: r, scope: g, registered: registered, out: &v}
	cliViewSummaries.Fill(&frame)
	return v.Response()
}

func cliDisplayedTarget(p *page) cli.ViewTarget {
	return p.displayedReading().cliTarget()
}

func (d displayedTarget) cliTarget() cli.ViewTarget {
	return cli.ViewTarget{Kind: d.kind, Commit: d.commit, Old: d.old, New: d.new, Scope: d.scope, Path: d.path, Version: d.version, Side: d.side}
}

func (a *App) cliUIFocus(s *session, p *page) string {
	if a.workspaceModalOpen() {
		return "panel"
	}
	if native, ok := p.fileBodyComponentPose(); ok && native.Focused {
		return native.Kind
	}
	return ""
}

func (a *App) cliUIRegions(instance, repo, view string, p *page) []cli.ViewTarget {
	targets := make([]cli.ViewTarget, 0, 2)
	if p.kind == pagekind.Todo {
		targets = append(targets, cli.ViewTarget{Kind: "todo-panel", Ref: cli.RegionRef(instance, repo, view, "todo-panel")})
	} else if !p.info.Hidden() && (p.hasSource() || p.hasDiff()) {
		targets = append(targets, cli.ViewTarget{Kind: "file-body", Ref: cli.RegionRef(instance, repo, view, "file-body")})
	}
	return targets
}

type cliSelectionSpan struct {
	side       string
	start, end int
}

func cliUISelections(p *page, native filebodyview.Reading) []cliSelectionSpan {
	var spans []cliSelectionSpan
	if p.preview == 1 && p.hasSource() {
		if len(native.Code.Selections) == 0 {
			return nil
		}
		buf := contextBuffer(p, "file")
		if buf == nil {
			return nil
		}
		text := buf.Snapshot()
		for _, v := range native.Code.Selections {
			from, to := min(v.Anchor, v.Head), max(v.Anchor, v.Head)
			if from < to {
				spans = append(spans, cliSelectionSpan{"source", text.LineOf(from) + 1, text.LineOf(to-1) + 1})
			}
			if len(spans) == 16 {
				break
			}
		}
		return spans
	}
	if !p.hasDiff() {
		return nil
	}
	if v := native.Diff; v.HasSelection {
		old := v.Selected.Side == editor.DiffOld
		if span, ok := cliDiffSpan(p, old, v.Selected.Start, v.Selected.End); ok {
			return []cliSelectionSpan{span}
		}
	}
	for i, v := range native.Diff.Sides {
		if len(v.Selections) == 0 {
			continue
		}
		kind := "diff-new"
		if i == 0 {
			kind = "diff-old"
		}
		buf := contextBuffer(p, kind)
		if buf == nil {
			continue
		}
		text := buf.Snapshot()
		for _, selected := range v.Selections {
			from, to := min(selected.Anchor, selected.Head), max(selected.Anchor, selected.Head)
			if from < to {
				if span, ok := cliDiffSpan(p, i == 0, text.LineOf(from), text.LineOf(to-1)); ok {
					spans = append(spans, span)
				}
			}
			if len(spans) == 16 {
				return spans
			}
		}
	}
	return spans
}

func cliDiffSpan(p *page, old bool, from, to int) (cliSelectionSpan, bool) {
	lines := filebodyview.CommentLines(p.bodyDocumentValue(), old)
	if from < 0 || to < from || to >= len(lines) {
		return cliSelectionSpan{}, false
	}
	for i := from + 1; i <= to; i++ {
		if lines[i] != lines[i-1]+1 {
			return cliSelectionSpan{}, false
		}
	}
	side := "new"
	if old {
		side = "old"
	}
	return cliSelectionSpan{side, lines[from], lines[to]}, true
}

func (a *App) cliUISelection(instance, repo string, p *page) []cli.ViewTarget {
	out := []cli.ViewTarget{}
	native, ok := p.fileBodyComponentPose()
	if !ok {
		return out
	}
	binding, err := a.cliSourceBinding(repo)
	if err != nil || binding.Identity != p.repo.Identity() {
		return out
	}
	remaining := 16
	for _, span := range cliUISelections(p, native.Reading) {
		for start := span.start; start <= span.end && remaining > 0; start += automation.CLISourceLines {
			remaining--
			span := cliSelectionSpan{span.side, start, min(span.end, start+automation.CLISourceLines-1)}
			ref, target, ok := cliSelectionReference(p, span)
			if !ok {
				continue
			}
			key := cmdkernel.Key([]any{repo, a.fileBodyDocumentIdentity(p), span})
			old := a.automation.selectionRefs[key]
			if cached, ok := a.automation.sourceRefs[old]; ok && cached.Binding == binding {
				target.Ref = old
			} else {
				target.Ref = a.rememberCLISource(instance, cliSourcePlan{repository: repo, binding: binding}, &ref)
				stored := a.automation.sourceRefs[target.Ref]
				stored.SelectionDocument, stored.SelectionPose, stored.SelectionTarget = a.fileBodyDocumentIdentity(p), p.preview, target
				a.automation.sourceRefs[target.Ref] = stored
				if len(a.automation.selectionRefs) >= 1024 || a.automation.selectionRefs == nil {
					a.automation.selectionRefs = map[string]string{}
				}
				a.automation.selectionRefs[key] = target.Ref
			}
			out = append(out, target)
		}
	}
	return out
}

func cliSelectionReference(p *page, span cliSelectionSpan) (sourceread.Reference, cli.ViewTarget, bool) {
	view := p.readingOnSide(span.side).cliTarget()
	view.Start, view.End, view.Side = span.start, span.end, span.side
	if span.side != "source" {
		anchor, err := collaborationLineAnchor(p, span.side, span.start, span.end)
		if err != nil {
			return sourceread.Reference{}, view, false
		}
		target := cli.AnchorTarget(anchor)
		target.PinLine = true
		ref := sourceread.Reference{Target: target}
		if cli.FixedSource(anchor) {
			ref.Anchor = anchor
		}
		return ref, view, true
	}
	if !automation.CLISourcePath(p.sourcePath) {
		return sourceread.Reference{}, view, false
	}
	target := sourceread.Target{GitRequest: automation.GitRequest{Path: p.sourcePath, Start: span.start, End: span.end}}
	switch p.sourceRev {
	case "WORKTREE", "INDEX":
		target.Version, target.Worktree = "index", p.repo.Location()
		if p.sourceRev == "WORKTREE" {
			target.Version = "worktree"
		}
		target.SourceDigest, _ = p.bodyDocumentValue().ReadingDigests()
		return sourceread.Reference{Target: target}, view, target.SourceDigest != ""
	default:
		if !historyread.FixedRevision(p.sourceRev) {
			return sourceread.Reference{}, view, false
		}
		text := p.bodyDocumentValue().Values().Source
		hash := cli.LineHash(text, span.start, span.end)
		anchor := collaboration.Anchor{Kind: "line", Old: p.sourceRev, New: p.sourceRev, OID: p.sourceRev, Path: p.sourcePath,
			Side: "new", Line: span.start, EndLine: span.end, Context: hash}
		return sourceread.Reference{Target: cli.AnchorTarget(anchor), Anchor: anchor}, view, hash != ""
	}
}

func cliViewIdentity(f *cliViewFrame) {
	a := f.a
	s := f.owner
	p := f.page
	v := f.out
	v.Repository, v.Page, v.Kind = a.collaborationSpace(s), p.id, string(p.kind)
	v.View = a.cliViewToken(s, p)
}

func cliViewReading(f *cliViewFrame) {
	a := f.a
	s := f.owner
	p := f.page
	v := f.out
	display := renderedDetailPage(p)
	if (!detailTargetPending(p) || display.loadingSnapshot) && (display.hasSource() || display.hasDiff() || display.currentPath != "" || display.commit.OID != "") && !p.info.Hidden() {
		target := cliDisplayedTarget(display)
		v.Displayed = &target
	}
	if p.kind != pagekind.Todo {
		file := a.displayedFiles(s, p).HighlightedPath
		v.Selected = &cli.ViewTarget{Kind: "file", Path: file, Commit: p.commit.OID, Old: p.Comparison.Old, New: p.Comparison.New, Scope: p.Scope}
	}
}

func cliViewDiscussion(f *cliViewFrame) {
	a := f.a
	p := f.page
	req := f.req
	v := f.out
	if p.kind == pagekind.Todo && a.collaboration.store != nil {
		selected := p.todoListValue().Selected
		kind, id := "todo", selected
		if thread := cli.ThreadIDFromEntry(selected); thread != "" {
			kind, id = "thread", thread
		}
		if number := a.collaboration.store.PublicNumber(v.Repository, kind, id); number != 0 {
			v.Selected = &cli.ViewTarget{Kind: kind, Ref: (cli.Object{Kind: kind, Space: v.Repository, ID: id, Number: number}).Ref(req.Instance)}
		}
		v.Displayed = v.Selected
	}
}

func cliViewStatus(f *cliViewFrame) {
	s := f.owner
	p := f.page
	v := f.out
	flags := cli.Readiness{
		Unavailable: s.unavailable.Present(),
		Pending:     p.primaryJob.Busy || p.detailJob.Busy || p.fileJob.Busy || p.detail.next.selected || p.sourceRefreshing(),
		Failed:      p.primaryJob.Err != "" || p.detailJob.Err != "" || p.fileJob.Err != "",
		Restoring:   p.restoreUnfinished() || p.placePending(),
	}
	v.Readiness, v.Reason = flags.Status(v.Readiness)
}

func cliViewSelection(f *cliViewFrame) {
	a := f.a
	p := f.page
	req := f.req
	r := f.view
	v := f.out
	if v.CanReadSelection(a.prefs.AutomationContentRead, p.info.Hidden()) {
		v.Selection = a.cliUISelection(req.Instance, v.Repository, p)
	}
	if v.CanReadTargets(r.Include) {
		v.Targets = append(a.cliUIRegions(req.Instance, v.Repository, v.View, p), v.Selection...)
	}
}

func cliViewPanels(f *cliViewFrame) {
	p := f.page
	r := f.view
	v := f.out
	if slices.Contains(r.Include, "panels") {
		v.Panels = map[string]bool{"fileList": !p.files.Hidden() && !p.info.Hidden() && p.kind != pagekind.Todo, "details": !p.info.Hidden(), "todo": p.kind == pagekind.Todo, "discussion": p.notes.Open()}
	}
}

func cliViewFocus(f *cliViewFrame) {
	a := f.a
	s := f.owner
	p := f.page
	r := f.view
	v := f.out
	if slices.Contains(r.Include, "focus") && v.View != "" {
		v.Focus = a.cliUIFocus(s, p)
	}
}

func cliViewJobs(f *cliViewFrame) {
	s := f.owner
	p := f.page
	r := f.view
	v := f.out
	if slices.Contains(r.Include, "jobs") {
		if p.hasComparisonTable() {
			v.HistoryWindow = p.displayedHistory().window(p)
		} else if hasHistory(p) {
			v.HistoryWindow = historyWindow(p)
			v.HistoryResult = p.primaryJob.Result
		}
		// Only these four jobs may cross the CLI grant boundary.
		slots := p.jobRefs(s)
		for _, i := range [...]int{pageHistorySlot, pageDetailSlot, pageMetadataSlot, pageFileSlot} {
			if slots[i].job.Busy {
				v.Jobs = append(v.Jobs, slots[i].name)
			}
		}
	}
}

func cliViewActions(f *cliViewFrame) {
	a := f.a
	s := f.owner
	p := f.page
	req := f.req
	r := f.view
	g := f.scope
	registered := f.registered
	v := f.out
	if slices.Contains(r.Include, "actions") && v.View != "" {
		v.Actions = map[string]string{
			"ui.show":     a.cliShowAvailability(g, registered),
			"ui.mark.set": a.cliMarkSetAvailability(s, p, registered),
		}
		availability := a.cliUIFindAvailability(s, p, g, registered)
		v.Actions["ui.find"] = availability
		if req.Local && hasHistory(p) && !p.hasComparisonTable() {
			v.Actions["ui.filter"], v.Actions["ui.background"] = availability, availability
			if availability == "available" && p.historyFilter().reading {
				v.Actions["ui.background"] = "view_not_ready"
			}
		}
	}
}

func cliViewSearch(f *cliViewFrame) {
	a := f.a
	s := f.owner
	p := f.page
	req := f.req
	r := f.view
	g := f.scope
	registered := f.registered
	v := f.out
	search := req.Local && slices.Contains(r.Include, "search") && g.write && registered && a.prefs.AutomationContentRead && hasHistory(p) && !p.hasComparisonTable()
	find := slices.Contains(r.Include, "find")
	if search || find {
		view := a.cliUIFindView(req.Instance, s, p, g, registered)
		if search {
			v.Search = cliHistorySearch(s, p, view)
		}
		if find {
			v.Find = &view
		}
	}
}

func cliViewMarks(f *cliViewFrame) {
	a := f.a
	s := f.owner
	p := f.page
	v := f.out
	v.MarkCount = cli.MarkItemCount(a.activeCLIMarks(s, p))
}
