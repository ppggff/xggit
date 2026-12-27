package app

// Cross-feature coordination. Answer object reads from current views and submit guarded UI
// commands.

import (
	"fmt"
	"slices"
	"strings"
	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/cli"
	"xggit/internal/filebodyview"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

func (a *App) selectionToken(s *session, p *page) string {
	pose, ok := p.fileBodyComponentPose()
	if !ok {
		return ""
	}
	r := pose.Reading
	return cmdkernel.Key([]any{a.fileBodyScene(s, p), a.fileBodyDocumentIdentity(p), r.Code.Selections, r.Diff.Selected, r.Diff.HasSelection, r.Diff.Sides[0].Selections, r.Diff.Sides[1].Selections})
}
func (a *App) checkObjectView(r automation.ObjectRequest) *automation.Response {
	fail := func(code string) *automation.Response { x := cli.Error(code); return &x }
	if a.workspacePanelOpen() {
		return fail("modal_open")
	}
	s := a.current()
	if s == nil || s.current() == nil {
		return fail("no_active_repo")
	}
	if r.View != "" && a.cliViewToken(s, s.current()) != r.View {
		return fail("view_changed")
	}
	if r.Selection != "" && a.selectionToken(s, s.current()) != r.Selection {
		return fail("selection_changed")
	}
	return nil
}
func (a *App) submitObject(id string, args objectInput, uri string) automation.Response {
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Source: "automation", Arguments: cmdexec.EncodeArgs(args)})
	if result.Error != nil {
		return cli.Failure(result.Error.Code, fmt.Errorf("%s", result.Error.Message))
	}
	if result.RequestID == "" {
		return cli.Error("target_unavailable")
	}
	if a.automation.objectOps == nil {
		a.automation.objectOps = map[string]string{}
	}
	for key := range a.automation.objectOps {
		if _, ok := a.UICommandResult(key); !ok {
			delete(a.automation.objectOps, key)
		}
	}
	a.automation.objectOps[result.RequestID] = uri
	return a.objectResult(automation.Request{}, result.RequestID)
}
func (a *App) objectResult(req automation.Request, id string) automation.Response {
	uri, ok := a.automation.objectOps[id]
	if !ok {
		if _, ok := a.automation.ui.operations[id]; !ok {
			return cli.Error("not_found")
		}
		req.Method = "cli.ui.result"
		return a.executeCLIUI(req, automation.UIRequest{Operation: id})
	}
	res, ok := a.UICommandResult(id)
	if !ok {
		return cli.Error("operation_expired")
	}
	if res.Error != nil {
		return cli.Failure(res.Error.Code, fmt.Errorf("%s", res.Error.Message))
	}
	out := cli.Data{"operationId": id, "command": res.CommandID, "status": res.Status, "address": uri}
	if res.Status == "completed" {
		out["current"] = a.objectCurrent()
		for _, receipt := range res.Receipts {
			for _, effect := range receipt.Effects {
				if effect.Kind == "history.location.applied" && len(effect.After.ObjectIDs) == 1 {
					page, oid := effect.After.DestinationPageID, effect.After.ObjectIDs[0]
					out["arrivedTarget"] = cli.Data{"page": page, "commit": oid}
					s := a.current()
					out["stillCurrent"] = s != nil && s.current() != nil && s.current().id == page && s.current().commit.OID == oid
				}
			}
		}
	}
	return cli.ObjectOK(out)
}
func (a *App) openObjectRef(req automation.Request, ref string) automation.Response {
	s := a.current()
	req.Method = "cli.ui.show"
	return a.executeCLIUI(req, automation.UIRequest{Target: ref, View: a.cliViewToken(s, s.current())})
}

func (a *App) objectUI(req automation.Request, r automation.ObjectRequest, t address.Address, repo objectRepo) automation.Response {
	s := repo.session
	p := s.current()
	region := t.Path
	if r.Action == "open" || r.Action == "select" {
		args := objectInput{Repository: repo.Source, Page: p.id}
		id := ""
		switch t.Path {
		case "repository":
			id = "repo.activate"
			args.Page = ""
		case "history":
			id = "history.main"
			args = objectInput{}
		case "history/latest":
			id = "history.latest"
		case "history/next", "history/prev":
			if !p.hasCommitTable() {
				return cli.Error("unsupported_page")
			}
			table := p.displayedHistory()
			oid := table.adjacent(t.Path == "history/prev")
			if oid == "" {
				return cli.Error("end_of_window")
			}
			if table.mode != "" {
				id, args.Target = "comparison.inspect", oid
			} else {
				id, args.Mode, args.Cursor = "history.select", "replace", oid
				args.Commits = []string{oid}
			}
		case "back", "forward":
			id = "navigation." + t.Path
			args = objectInput{}
		case "current/top":
			id = "page.top"
		case "current/refresh":
			id = "page.refresh"
		case "workspace":
			id = "workspace.open"
		case "current/files", "current/files/next", "current/files/prev":
			id = "file.select"
			args.Path = t.Get("path")
			if t.Path != "current/files" {
				path, code := a.displayedFiles(s, p).Adjacent(strings.HasSuffix(t.Path, "/prev"))
				if code != "" {
					return cli.Error(code)
				}
				args.Path = path
			}
			if args.Path == "" || detailTargetPending(p) {
				return cli.Error("target_unavailable")
			}
		default:
			if !strings.HasPrefix(t.Path, "tabs/") {
				return cli.BadObject("use ui/history/latest or ui/tabs/ID")
			}
			key := strings.TrimPrefix(t.Path, "tabs/")
			found := false
			for _, q := range s.pages.All() {
				if q.id == key {
					found = true
				}
			}
			if !found {
				return cli.Error("not_found")
			}
			id = "page.activate"
			args = objectInput{Page: key}
		}
		return a.submitObject(id, args, t.String())
	}
	if r.Action != "inspect" && r.Action != "read" && r.Action != "resolve" {
		return cli.BadObject("unsupported UI action")
	}
	if region == "tabs" {
		pages := []cli.Data{}
		for _, q := range s.pages.All() {
			pages = append(pages, cli.Data{"id": q.id, "kind": q.kind, "title": a.pageTitle(q), "active": s.current() == q, "address": t.Child("tabs/" + q.id).String()})
		}
		return cli.ObjectOK(cli.Data{"items": pages, "complete": true, "repository": repo})
	}
	if strings.HasPrefix(region, "tabs/") {
		key, rest, _ := strings.Cut(strings.TrimPrefix(region, "tabs/"), "/")
		p = nil
		for _, q := range s.pages.All() {
			if q.id == key {
				p = q
			}
		}
		if p == nil {
			return cli.Error("not_found")
		}
		region = rest
	} else if region == "history" || region == "history/latest" {
		p = s.pages.At(0)
	} else {
		region = strings.TrimPrefix(region, "current/")
	}
	if p == nil {
		return cli.Error("not_found")
	}
	g, _, err := a.cliAccess(req)
	if err != nil {
		return cli.Error("access_disabled")
	}
	u := a.cliUIState(req, automation.UIRequest{Page: p.id, Include: r.Include}, g, true)
	if u.Error != nil {
		return u
	}
	out := cli.ObjectMap(u)
	out["repo"] = repo
	out["repoId"] = repo.ID
	out["sourceId"] = repo.Source
	out["worktree"] = p.repo.Location()
	out["address"] = t.String()
	base := t.Child("tabs/" + p.id)
	regions := cli.Data{}
	add := func(n string) { regions[n] = base.Child(base.Path + "/" + n).String() }
	if p.hasCommitTable() {
		add("list")
		add("query")
		add("summary")
	}
	if p.hasDiff() || p.hasSource() {
		add("viewer")
	}
	if p.kind == pagekind.Todo {
		add("discussion")
	}
	if p.files.Len() > 0 {
		add("files")
	}
	out["regions"] = regions
	links := cli.Data{"page": base.String(), "tabs": t.Child("tabs").String(), "history": t.Child("history").String(), "latest": t.Child("history/latest").String()}
	if p.hasCommitTable() {
		links["selection"] = base.Child(base.Path + "/list/selection").String()
	}
	if current, ok := out["displayedTarget"].(map[string]any); ok {
		if ref, ok := current["ref"].(string); ok {
			fields := strings.Split(ref, ":")
			if len(fields) == 5 {
				links["displayed"] = address.Address{Repo: repo.Alias, Space: "collab", Path: fields[3] + "/" + fields[4]}.With("instance", req.Instance).With("space", repo.ID).String()
			}
		} else if !detailTargetPending(p) && !p.fileJob.Busy {
			target := p.displayedReading()
			if historyread.FixedRevision(target.commit) {
				links["commit"] = cli.GitAddress(repo.Repository, "commit/"+target.commit).String()
			}
			if loc, ok := target.fixedAddress(repo, p.repo.EmptyTree); ok {
				links["displayed"] = loc.String()
			}
		}
	}
	out["relations"] = links
	if a.foregroundPage(s, p) {
		out["selectionToken"] = a.selectionToken(s, p)
	}
	var table historyTable
	if p.hasCommitTable() && (region == "query" || region == "list" || strings.HasPrefix(region, "list/") || slices.Contains(r.Include, "history")) {
		table = p.displayedHistory()
		history := objectHistory(p, table)
		if region == "query" {
			out["query"] = history
		}
		if slices.Contains(r.Include, "history") {
			out["historyWindow"] = history["window"]
		}
		if region != "query" || slices.Contains(r.Include, "history") {
			out["history"] = history
		}
	}
	list := a.displayedFiles(s, p)
	for _, field := range r.Include {
		switch field {
		case "focus":
			if out["focus"] == nil {
				out["focus"] = "unknown"
			}
		case "files":
			options := list.Options()
			out["files"] = cli.Data{"filter": options.Filter, "sort": options.Sort, "foldersFirst": options.FoldersFirst, "layout": options.Layout, "count": list.Count(), "path": list.HighlightedPath, "mode": p.mode}
		case "comparison":
			out["comparison"] = comparisonOptions(p)
		case "diff":
			if p.hasDiff() {
				out["diff"] = cliDisplayedTarget(p)
			}
		}
	}
	switch region {
	case "", "current", "summary", "viewer", "history":
	case "query", "list", "list/items", "list/selection", "list/current", "list/cursor":
		if !p.hasCommitTable() {
			return cli.Error("unsupported_page")
		}
		if region != "query" {
			objectHistoryList(out, table, repo, region, r.Limit)
		}
	case "files", "files/items", "files/selection":
		items := []cli.Data{}
		files := p.files.InOrder()
		from, end := 0, 1
		if region == "files/selection" {
			files = list.Highlighted()
		} else {
			// A new highlight changes row output even before body delivery.
			// Changing the viewer alone no longer changes the list.
			key := cmdkernel.Key([]any{req.Run, repo.Source, repo.Location, t.String(), p.id, p.commandInstance,
				p.Comparison, p.mode, p.Side, p.Scope, p.files.Generation(), list.Options(), list.HighlightedPath})
			from, end, err = cli.ObjectListPage(out, r, list.Count(), 50, key)
			if err != nil {
				return cli.Failure("cursor_expired", err)
			}
		}
		index := 0
		for f := range files {
			if index >= end {
				break
			}
			index++
			if index <= from {
				continue
			}
			row := list.Row(f)
			item := cli.Data{"path": row.Path, "oldPath": row.OldPath, "status": row.Status, "selected": list.HighlightedPath == row.Path}
			if loc, ok := p.listedTarget(f).fixedAddress(repo, p.repo.EmptyTree); ok {
				item["address"] = loc.String()
			}
			items = append(items, item)
		}
		out["items"] = items
	case "focus":
		out["focus"] = a.cliUIFocus(s, p)
	case "discussion":
		out["discussion"] = cli.Data{"open": p.notes.Open()}
	case "comparison":
		out["comparison"] = comparisonOptions(p)
	case "marks":
		items := []any{}
		for _, group := range a.activeCLIMarks(s, p) {
			items = append(items, cli.ObjectMap(a.cliMarkProjection(group, s, p))["group"])
		}
		return cli.ObjectOK(cli.Data{"items": items, "markCount": out["markCount"], "viewToken": out["viewToken"], "address": t.String()})
	case "selection", "viewer/selection", "viewer/old/selection", "viewer/new/selection", "viewer/lines", "viewer/visible", "visible":
		if !a.foregroundPage(s, p) {
			return cli.Error("view_not_foreground")
		}
		if a.workspacePanelOpen() || p.info.Hidden() || detailTargetPending(p) || p.fileJob.Busy {
			return cli.Error("reading_pending")
		}
		if strings.HasSuffix(region, "visible") {
			return a.objectViewport(out, p, t)
		}
		if err := objectBody(out, p, repo, t, region, r.Around); err != nil {
			return cli.Failure(err.Error(), err)
		}
	default:
		return cli.Error("invalid_target")
	}
	return cli.ObjectOK(out)
}

func objectBody(out cli.Data, p *page, repo objectRepo, t address.Address, region string, around int) error {
	var spans []cliSelectionSpan
	if t.Start != 0 {
		spans = []cliSelectionSpan{{side: t.Get("side"), start: t.Start, end: t.End}}
	} else {
		pose, ok := p.fileBodyComponentPose()
		if !ok {
			return fmt.Errorf("no_selection")
		}
		for _, span := range cliUISelections(p, pose.Reading) {
			if strings.Contains(region, "/old/") && span.side != "old" || strings.Contains(region, "/new/") && span.side != "new" {
				continue
			}
			spans = append(spans, span)
		}
	}
	if len(spans) == 0 {
		return fmt.Errorf("no_selection")
	}
	items := []cli.Data{}
	for _, span := range spans {
		target := p.readingOnSide(span.side)
		side, kind := "source", "file"
		var coords []int
		switch target.kind {
		case "diff":
			side = target.side
			kind = "diff-" + side
			coords = filebodyview.CommentLines(p.bodyDocumentValue(), side == "old")
		case "source":
			if span.side != "" && span.side != "source" {
				return fmt.Errorf("invalid_side")
			}
		default:
			return fmt.Errorf("unsupported_page")
		}
		buf := contextBuffer(p, kind)
		if buf == nil {
			return fmt.Errorf("content_unavailable")
		}
		snapshot := buf.Snapshot()
		first, last := 0, snapshot.LineCount()
		if coords == nil {
			first = max(0, span.start-around-1)
			last = min(last, span.end+around)
		}
		budget := automation.CLISourceBytes
		var text, context []string
		for i := first; i < last; i++ {
			n := i + 1
			if coords != nil {
				if i >= len(coords) {
					break
				}
				n = coords[i]
			}
			if n < max(1, span.start-around) || n > span.end+around {
				continue
			}
			begin, end := snapshot.LineStart(i), snapshot.LineEnd(i)
			budget -= end - begin + 1
			if budget < 0 {
				return fmt.Errorf("source_too_large")
			}
			line := snapshot.Slice(begin, end)
			context = append(context, line)
			if n >= span.start && n <= span.end {
				text = append(text, line)
			}
		}
		if len(text) != span.end-span.start+1 {
			return fmt.Errorf("lines_unavailable")
		}

		loc, fixed := target.fixedAddress(repo, p.repo.EmptyTree)
		if !fixed {
			// Working lines keep their source coordinates and symbolic version.
			loc = cli.GitAddress(repo.Repository, "blob/"+target.path)
			switch target.version {
			case "WORKTREE", "INDEX":
				loc = loc.With("version", strings.ToLower(target.version))
			default:
				loc = loc.With("rev", target.version)
			}
		}
		loc.Start, loc.End = span.start, span.end
		items = append(items, cli.Data{"side": side, "path": target.path, "version": target.version, "start": span.start, "end": span.end, "text": strings.Join(text, "\n"), "context": context, "address": loc.String()})
	}
	if t.Start == 0 {
		out["selection"] = items
	} else {
		out["lines"] = items
	}
	return nil
}

func (a *App) objectCurrent() cli.Data {
	s := a.current()
	if s == nil || s.current() == nil {
		return nil
	}
	p := s.current()
	repo := a.collaborationSpace(s)
	instance, _ := a.cliInstance()
	g := cliScope{Allows: func(id string) bool { return id == repo }}
	// Use the same displayed vs selected snapshot as ui state. Empty pages
	// and pending file loads must not claim a commit is displayed.
	snapshot := cli.ObjectMap(a.cliUIState(automation.Request{Instance: instance, Local: true}, automation.UIRequest{Page: p.id}, g, true))
	return cli.Data{"repository": repo, "page": p.id, "kind": p.kind, "commit": p.commit.OID, "path": a.displayedFiles(s, p).HighlightedPath, "viewToken": snapshot["viewToken"], "readiness": snapshot["readiness"], "selectedTarget": snapshot["selectedTarget"], "displayedTarget": snapshot["displayedTarget"]}
}

func objectViewportRows(p *page, side string) []int {
	if _, ok := p.fileBodyComponentPose(); !ok {
		return nil
	}
	rows := p.bodySource.native.ViewportRows(side, automation.CLISourceLines+1)
	var coords []int
	if side != "source" {
		coords = filebodyview.CommentLines(p.bodyDocumentValue(), side == "old")
	}
	numbers := rows[:0]
	for _, row := range rows {
		n := row + 1
		if side != "source" {
			if row >= len(coords) {
				continue
			}
			n = coords[row]
		}
		if n > 0 {
			numbers = append(numbers, n)
		}
	}
	return numbers
}
func (a *App) objectViewport(out cli.Data, p *page, t address.Address) automation.Response {
	target := p.readingOnSide(t.Get("side"))
	side := "source"
	if target.kind == "diff" {
		side = target.side
	} else if target.kind != "source" || t.Get("side") != "" {
		return cli.Error("unsupported_page")
	}
	rows := objectViewportRows(p, side)
	if len(rows) == 0 {
		return cli.Error("viewport_unavailable")
	}
	text, err := p.fileBody.Model().Text(side)
	if err != nil {
		return cli.Error("content_unavailable")
	}
	var coords []int
	if side != "source" {
		coords = filebodyview.CommentLines(p.bodyDocumentValue(), side == "old")
	}
	budget := automation.CLISourceBytes
	items := []cli.Data{}
	i := 0
	for line := range strings.SplitSeq(text, "\n") {
		n := i + 1
		if side != "source" {
			if i >= len(coords) {
				break
			}
			n = coords[i]
		}
		i++
		if n != rows[len(items)] {
			continue
		}
		budget -= len(line) + 1
		if budget < 0 || len(items) >= automation.CLISourceLines {
			break
		}
		items = append(items, cli.Data{"number": n, "text": line})
		if len(items) == len(rows) {
			break
		}
	}
	if len(items) == 0 {
		return cli.Error("content_unavailable")
	}
	out["visible"] = cli.Data{"side": side, "lines": items, "truncated": len(items) < len(rows)}
	return cli.ObjectOK(out)
}

type objectInput struct {
	cmdexec.Empty
	Commits    []string `json:"commits,omitempty"`
	Cursor     string   `json:"cursor,omitempty"`
	Mode       string   `json:"mode,omitempty"`
	Repository string   `json:"repository,omitempty"`
	Page       string   `json:"page,omitempty"`
	Target     string   `json:"target,omitempty"`
	Path       string   `json:"path,omitempty"`
	Revision   string   `json:"revision,omitempty"`
}
