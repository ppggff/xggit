package app

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/filebodyview"
	"xggit/internal/sourceread"
)

type cliUIViewTarget struct {
	Kind    string `json:"kind"`
	Ref     string `json:"ref,omitempty"`
	Path    string `json:"path,omitempty"`
	Commit  string `json:"commit,omitempty"`
	Version string `json:"version,omitempty"`
	Old     string `json:"old,omitempty"`
	New     string `json:"new,omitempty"`
	Side    string `json:"side,omitempty"`
	Scope   string `json:"scope,omitempty"`
	Start   int    `json:"start,omitempty"`
	End     int    `json:"end,omitempty"`
}

type cliUIView struct {
	Search        objectData        `json:"search,omitempty"`
	HistoryWindow *UIHistoryWindow  `json:"historyWindow,omitempty"`
	HistoryResult string            `json:"historyResult,omitempty"`
	SchemaVersion int               `json:"schemaVersion"`
	Instance      string            `json:"instanceId"`
	Run           string            `json:"runId"`
	Repository    string            `json:"repository,omitempty"`
	Page          string            `json:"page,omitempty"`
	Kind          string            `json:"kind,omitempty"`
	Readiness     string            `json:"readiness"`
	Reason        string            `json:"reason,omitempty"`
	View          string            `json:"viewToken,omitempty"`
	Selected      *cliUIViewTarget  `json:"selectedTarget,omitempty"`
	Displayed     *cliUIViewTarget  `json:"displayedTarget,omitempty"`
	Selection     []cliUIViewTarget `json:"selection"`
	Targets       []cliUIViewTarget `json:"targets,omitempty"`
	Panels        map[string]bool   `json:"panels,omitempty"`
	Focus         string            `json:"focus,omitempty"`
	Jobs          []string          `json:"jobs,omitempty"`
	Actions       map[string]string `json:"actions,omitempty"`
	MarkCount     int               `json:"markCount"`
	Find          *cliUIFindView    `json:"find,omitempty"`
}

func (a *App) cliViewToken(s *session, p *page) string {
	if !a.foregroundPage(s, p) {
		return ""
	}
	// Guard relative navigation against reusing a token after only the table
	// changed (a fold, comparison filter, gap read or inspection).
	rows := ""
	if p.hasComparisonTable() {
		rows = preferenceKey([]any{p.historyListProjection().key, p.comparisonFind, p.comparisonInspection != nil})
	} else if hasHistory(p) {
		rows = historyReadingRowsToken(p)
	}
	// The active diff side belongs to the reader, independent of file.side.
	// A newly loaded directory can change file.next without changing the
	// selected file, sort or filter. Scrolling and folding keep this order.
	return preferenceKey([]any{a.fileBodyScene(s, p), a.fileBodyDocumentIdentity(p), p.preview, p.displayedReading().side, p.commit.OID, p.selected.revision, rows, p.row,
		p.fileJob.seq, p.fileJob.busy, p.detailJob.seq, p.detailJob.busy, p.historyJob.seq, p.historyJob.busy, p.selectionPending,
		p.treeProjection, p.wholeTree, p.fileSort, p.filesFoldersFirst, p.fileFilter, p.flatFiles, p.todoListValue().Selected, a.automation.ui.steering, p.detailsHidden, p.filesHidden, a.workspaceModalOpen()})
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
	if a.catalog.store == nil || !g.Allows(repo) {
		return false
	}
	entry, ok := a.catalog.store.Snapshot().Entries[repo]
	return ok && !entry.Archived
}

func (a *App) cliUIState(req automation.Request, r automation.UIRequest, g cliScope, registered bool) automation.Response {
	s, p, status := a.cliUIPage(g, r.Page)
	v := cliUIView{SchemaVersion: 1, Instance: req.Instance, Run: req.Run, Readiness: status, Selection: []cliUIViewTarget{}}
	if p == nil {
		return automationResponse(v, true)
	}
	v.Repository, v.Page, v.Kind = a.collaborationSpace(s), p.id, p.kind
	v.View = a.cliViewToken(s, p)
	display := renderedDetailPage(p)
	if (!detailTargetPending(p) || display.loadingSnapshot) && (display.hasSource() || display.hasDiff() || display.currentPath != "" || display.commit.OID != "") && !p.detailsHidden {
		target := cliDisplayedTarget(display)
		v.Displayed = &target
	}
	if p.kind != "todo" {
		file := p.currentPath
		if detailTargetPending(p) {
			file = ""
		} else if p.fileJob.busy {
			file = a.cliPendingFile(p)
		}
		v.Selected = &cliUIViewTarget{Kind: "file", Path: file, Commit: p.commit.OID, Old: p.comparison.Old, New: p.comparison.New, Scope: p.scope}
	}
	if p.kind == "todo" && a.collaboration.store != nil {
		selected := p.todoListValue().Selected
		kind, id := "todo", selected
		if thread := threadIDFromEntry(selected); thread != "" {
			kind, id = "thread", thread
		}
		if number := a.collaboration.store.PublicNumber(v.Repository, kind, id); number != 0 {
			v.Selected = &cliUIViewTarget{Kind: kind, Ref: (cliObject{kind, v.Repository, id, number}).ref(req.Instance)}
		}
		v.Displayed = v.Selected
	}
	switch {
	case s.unavailable != nil:
		v.Readiness, v.Reason = "unavailable", "repository_unavailable"
	case p.historyJob.busy || p.detailJob.busy || p.fileJob.busy || p.selectionPending || p.loadingSnapshot ||
		p.restore != nil || p.restoreIdentity != nil || p.restoreDetail != nil || p.restoreReading != nil:
		v.Readiness, v.Reason = "loading", "reading_pending"
	case p.historyJob.err != "" || p.detailJob.err != "" || p.fileJob.err != "":
		v.Readiness, v.Reason = "failed", "reading_failed"
	}
	if a.prefs.AutomationContentRead && v.View != "" && v.Readiness == "ready" && !p.detailsHidden {
		v.Selection = a.cliUISelection(req.Instance, v.Repository, p)
	}
	if slices.Contains(r.Include, "targets") && v.View != "" && v.Readiness == "ready" {
		v.Targets = append(a.cliUIRegions(req.Instance, v.Repository, v.View, p), v.Selection...)
	}
	if slices.Contains(r.Include, "panels") {
		v.Panels = map[string]bool{"fileList": !p.filesHidden && !p.detailsHidden && p.kind != "todo", "details": !p.detailsHidden, "todo": p.kind == "todo", "discussion": p.collaboration.Open}
	}
	if slices.Contains(r.Include, "focus") && v.View != "" {
		v.Focus = a.cliUIFocus(s, p)
	}
	if slices.Contains(r.Include, "jobs") {
		if p.hasComparisonTable() {
			v.HistoryWindow = p.displayedHistory().window(p)
		} else if hasHistory(p) {
			v.HistoryWindow = historyWindow(p)
			v.HistoryResult = p.historyJob.result
		}
		// Only these four jobs may cross the CLI grant boundary.
		slots := p.jobRefs(s)
		for _, i := range [...]int{pageHistorySlot, pageDetailSlot, pageMetadataSlot, pageFileSlot} {
			if slots[i].job.busy {
				v.Jobs = append(v.Jobs, slots[i].name)
			}
		}
	}
	if slices.Contains(r.Include, "actions") && v.View != "" {
		v.Actions = map[string]string{
			"ui.show":     a.cliShowAvailability(g, registered),
			"ui.mark.set": a.cliMarkSetAvailability(s, p, registered),
		}
		availability := a.cliUIFindAvailability(s, p, g, registered)
		v.Actions["ui.find"] = availability
		if req.Local && hasHistory(p) && !p.hasComparisonTable() {
			v.Actions["ui.filter"], v.Actions["ui.background"] = availability, availability
			if availability == "available" && p.filterRunning && p.historyJob.busy {
				v.Actions["ui.find"], v.Actions["ui.filter"], v.Actions["ui.background"] = "view_not_ready", "cancel_only", "view_not_ready"
			}
		}
	}
	if req.Local && slices.Contains(r.Include, "search") && g.write && registered && a.prefs.AutomationContentRead && hasHistory(p) && !p.hasComparisonTable() {
		v.Search = cliHistorySearch(s, p, a.cliUIFindView(req.Instance, s, p, g, registered))
	}
	if slices.Contains(r.Include, "find") {
		find := a.cliUIFindView(req.Instance, s, p, g, registered)
		v.Find = &find
	}
	v.MarkCount = cliMarkItemCount(a.activeCLIMarks(s, p))
	return automationResponse(v, v.Readiness != "loading")
}

func cliDisplayedTarget(p *page) cliUIViewTarget {
	return p.displayedReading().cliTarget()
}

func (d displayedTarget) cliTarget() cliUIViewTarget {
	return cliUIViewTarget{Kind: d.kind, Commit: d.commit, Old: d.old, New: d.new, Scope: d.scope, Path: d.path, Version: d.version, Side: d.side}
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

func threadIDFromEntry(key string) string {
	const prefix = "thread:"
	if len(key) > len(prefix) && key[:len(prefix)] == prefix {
		return key[len(prefix):]
	}
	return ""
}

func (a *App) cliUIRegions(instance, repo, view string, p *page) []cliUIViewTarget {
	targets := make([]cliUIViewTarget, 0, 2)
	if p.kind == "todo" {
		targets = append(targets, cliUIViewTarget{Kind: "todo-panel", Ref: cliUIRegionRef(instance, repo, view, "todo-panel")})
	} else if !p.detailsHidden && (p.hasSource() || p.hasDiff()) {
		targets = append(targets, cliUIViewTarget{Kind: "file-body", Ref: cliUIRegionRef(instance, repo, view, "file-body")})
	}
	return targets
}

func cliUIRegionRef(instance, repo, view, region string) string {
	return fmt.Sprintf("xggit:%s:%s:view:%s:%s", instance, repo, view, region)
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

func (a *App) cliUISelection(instance, repo string, p *page) []cliUIViewTarget {
	out := []cliUIViewTarget{}
	native, ok := p.fileBodyComponentPose()
	if !ok {
		return out
	}
	binding, err := a.cliSourceBinding(repo)
	if err != nil || binding.identity != p.repo.Identity() {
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
			key := preferenceKey([]any{repo, a.fileBodyDocumentIdentity(p), span})
			old := a.automation.selectionRefs[key]
			if cached, ok := a.automation.sourceRefs[old]; ok && cached.binding == binding {
				target.Ref = old
			} else {
				target.Ref = a.rememberCLISource(instance, cliSourcePlan{repository: repo, binding: binding}, &ref)
				stored := a.automation.sourceRefs[target.Ref]
				stored.selectionDocument, stored.selectionPose, stored.selectionTarget = a.fileBodyDocumentIdentity(p), p.preview, target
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

func cliSelectionReference(p *page, span cliSelectionSpan) (sourceread.Reference, cliUIViewTarget, bool) {
	view := p.readingOnSide(span.side).cliTarget()
	view.Start, view.End, view.Side = span.start, span.end, span.side
	if span.side != "source" {
		anchor, err := collaborationLineAnchor(p, span.side, span.start, span.end)
		if err != nil {
			return sourceread.Reference{}, view, false
		}
		target := cliAnchorTarget(anchor)
		target.PinLine = true
		ref := sourceread.Reference{Target: target}
		if fixedCLISource(anchor) {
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
		if !fixedFileRevision(p.sourceRev) {
			return sourceread.Reference{}, view, false
		}
		text := p.bodyDocumentValue().Values().Source
		hash := cliSourceLineHash(text, span.start, span.end)
		anchor := collaboration.Anchor{Kind: "line", Old: p.sourceRev, New: p.sourceRev, OID: p.sourceRev, Path: p.sourcePath,
			Side: "new", Line: span.start, EndLine: span.end, Context: hash}
		return sourceread.Reference{Target: cliAnchorTarget(anchor), Anchor: anchor}, view, hash != ""
	}
}

func cliMarkNumber(value string) uint64 {
	n, _ := strconv.ParseUint(value, 10, 64)
	return n
}

func (a *App) cliPendingFile(p *page) string {
	for i := len(a.commands.order) - 1; i >= 0; i-- {
		if e := a.commands.executions[a.commands.order[i]]; e != nil && e.file != nil && e.file.page == p && e.kernel.running() {
			return e.file.path
		}
	}
	return p.restoreFile
}
