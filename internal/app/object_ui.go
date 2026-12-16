package app

import (
	"fmt"
	"slices"
	"strings"
	"xggit/internal/address"
	"xggit/internal/automation"

	"xggit/internal/filebodyview"
)

func (a *App) selectionToken(s *session, p *page) string {
	pose, ok := p.fileBodyComponentPose()
	if !ok {
		return ""
	}
	r := pose.Reading
	return preferenceKey([]any{a.fileBodyScene(s, p), a.fileBodyDocumentIdentity(p), r.Code.Selections, r.Diff.Selected, r.Diff.HasSelection, r.Diff.Sides[0].Selections, r.Diff.Sides[1].Selections})
}
func (a *App) checkObjectView(r automation.ObjectRequest) *automation.Response {
	fail := func(code string) *automation.Response { x := automationError(code); return &x }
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
func (a *App) submitObject(id string, args uiCommandArgs, uri string) automation.Response {
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Source: "automation", Arguments: commandArguments(args)})
	if result.Error != nil {
		return cliFailure(result.Error.Code, fmt.Errorf("%s", result.Error.Message))
	}
	if result.RequestID == "" {
		return automationError("target_unavailable")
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
			return automationError("not_found")
		}
		req.Method = "cli.ui.result"
		return a.executeCLIUI(req, automation.UIRequest{Operation: id})
	}
	res, ok := a.UICommandResult(id)
	if !ok {
		return automationError("operation_expired")
	}
	if res.Error != nil {
		return cliFailure(res.Error.Code, fmt.Errorf("%s", res.Error.Message))
	}
	out := objectData{"operationId": id, "command": res.CommandID, "status": res.Status, "address": uri}
	if res.Status == "completed" {
		out["current"] = a.objectCurrent()
		for _, receipt := range res.Receipts {
			for _, effect := range receipt.Effects {
				if effect.Kind == "history.location.applied" && len(effect.After.ObjectIDs) == 1 {
					page, oid := effect.After.DestinationPageID, effect.After.ObjectIDs[0]
					out["arrivedTarget"] = objectData{"page": page, "commit": oid}
					s := a.current()
					out["stillCurrent"] = s != nil && s.current() != nil && s.current().id == page && s.current().commit.OID == oid
				}
			}
		}
	}
	return objectOK(out)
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
		args := uiCommandArgs{Repository: repo.Source, Page: p.id}
		id := ""
		switch t.Path {
		case "repository":
			id = "repo.activate"
			args.Page = ""
		case "history":
			id = "history.main"
			args = uiCommandArgs{}
		case "history/latest":
			id = "history.latest"
		case "history/next", "history/prev":
			if !p.hasCommitTable() {
				return automationError("unsupported_page")
			}
			row := p.row + 1
			if t.Path == "history/prev" {
				row = p.row - 1
			}
			if row < 0 || row >= len(p.graph.Rows) {
				return automationError("end_of_window")
			}
			id = "history.select"
			args.Mode = "replace"
			args.Cursor = p.graph.Rows[row].Commit.OID
			args.Commits = []string{args.Cursor}
		case "back", "forward":
			id = "navigation." + t.Path
			args = uiCommandArgs{}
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
				path, code := p.adjacentFile(strings.HasSuffix(t.Path, "/prev"))
				if code != "" {
					return automationError(code)
				}
				args.Path = path
			}
			if args.Path == "" || detailTargetPending(p) {
				return automationError("target_unavailable")
			}
		default:
			if !strings.HasPrefix(t.Path, "tabs/") {
				return badObject("use ui/history/latest or ui/tabs/ID")
			}
			key := strings.TrimPrefix(t.Path, "tabs/")
			found := false
			for _, q := range s.pages.All() {
				if q.id == key {
					found = true
				}
			}
			if !found {
				return automationError("not_found")
			}
			id = "page.activate"
			args = uiCommandArgs{Page: key}
		}
		return a.submitObject(id, args, t.String())
	}
	if r.Action != "inspect" && r.Action != "read" && r.Action != "resolve" {
		return badObject("unsupported UI action")
	}
	if region == "tabs" {
		pages := []objectData{}
		for _, q := range s.pages.All() {
			pages = append(pages, objectData{"id": q.id, "kind": q.kind, "title": a.pageTitle(q), "active": s.current() == q, "address": t.Child("tabs/" + q.id).String()})
		}
		return objectOK(objectData{"items": pages, "complete": true, "repository": repo})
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
			return automationError("not_found")
		}
		region = rest
	} else if region == "history" || region == "history/latest" {
		p = s.pages.At(0)
	} else {
		region = strings.TrimPrefix(region, "current/")
	}
	if p == nil {
		return automationError("not_found")
	}
	g, _, err := a.cliAccess(req)
	if err != nil {
		return automationError("access_disabled")
	}
	u := a.cliUIState(req, automation.UIRequest{Page: p.id, Include: r.Include}, g, true)
	if u.Error != nil {
		return u
	}
	out := objectMap(u)
	out["repo"] = repo
	out["repoId"] = repo.ID
	out["sourceId"] = repo.Source
	out["worktree"] = p.repo.Location()
	out["address"] = t.String()
	base := t.Child("tabs/" + p.id)
	regions := objectData{}
	add := func(n string) { regions[n] = base.Child(base.Path + "/" + n).String() }
	if p.hasCommitTable() {
		add("list")
		add("query")
		add("summary")
	}
	if p.hasDiff() || p.hasSource() {
		add("viewer")
	}
	if p.kind == "todo" {
		add("discussion")
	}
	if len(p.files) > 0 {
		add("files")
	}
	out["regions"] = regions
	links := objectData{"page": base.String(), "tabs": t.Child("tabs").String(), "history": t.Child("history").String(), "latest": t.Child("history/latest").String()}
	if p.hasCommitTable() {
		links["selection"] = base.Child(base.Path + "/list/selection").String()
	}
	if current, ok := out["displayedTarget"].(map[string]any); ok {
		if ref, ok := current["ref"].(string); ok {
			fields := strings.Split(ref, ":")
			if len(fields) == 5 {
				links["displayed"] = address.Address{Repo: repo.Alias, Space: "collab", Path: fields[3] + "/" + fields[4]}.With("instance", req.Instance).With("space", repo.ID).String()
			}
		} else if !detailTargetPending(p) && !p.fileJob.busy {
			target := cliDisplayedTarget(p)
			if fixedFileRevision(target.Commit) {
				links["commit"] = gitAddress(repo, "commit/"+target.Commit).String()
			}
			if target.Path != "" {
				if loc := objectFileAddress(repo, p, target.Path); loc != "" {
					links["displayed"] = loc
				}
			}
		}
	}
	out["relations"] = links
	if a.foregroundPage(s, p) {
		out["selectionToken"] = a.selectionToken(s, p)
	}
	for _, field := range r.Include {
		switch field {
		case "focus":
			if out["focus"] == nil {
				out["focus"] = "unknown"
			}
		case "history":
			if p.hasCommitTable() {
				out["history"] = objectHistory(p)
				out["historyWindow"] = historyWindow(p)
			}
		case "files":
			count := p.visibleFileCount()
			out["files"] = objectData{"filter": p.fileFilter, "sort": fileSortID(p.fileSort), "foldersFirst": p.filesFoldersFirst, "layout": fileTreeValue(p).Layout, "count": count, "path": p.currentPath, "mode": p.mode}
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
	case "query":
		out["query"] = objectHistory(p)
	case "history/latest", "list", "list/items", "list/selection", "list/current", "list/cursor":
		if !p.hasCommitTable() {
			return automationError("unsupported_page")
		}
		if region == "history/latest" && (p.historyStart != 0 || len(p.commits) == 0) {
			return automationError("target_unavailable")
		}
		out["history"] = objectHistory(p)
		items := []objectData{}
		limit := r.Limit
		if limit == 0 {
			limit = 30
		}
		for i, row := range p.graph.Rows {
			c := row.Commit
			if region == "list/selection" && !p.selected.Has(c.OID) || (region == "list/current" || region == "list/cursor") && p.row != i {
				continue
			}
			if len(items) >= limit {
				out["complete"] = false
				break
			}
			items = append(items, objectData{"oid": c.OID, "subject": c.Subject(), "selected": p.selected.Has(c.OID), "cursor": p.row == i, "address": gitAddress(repo, "commit/"+c.OID).String()})
			if region == "history/latest" {
				break
			}
		}
		out["items"] = items
	case "files", "files/items", "files/selection":
		items := []objectData{}
		files := p.orderedFiles()
		from, end := 0, 1
		if region == "files/selection" {
			files = slices.Values(p.files)
		} else {
			// treeProjection advances whenever the loaded tree is rebuilt.
			// A selection or preview change also alters per-row output.
			key := preferenceKey([]any{req.Run, repo.Source, repo.Location, t.String(), p.id, p.commandInstance,
				p.comparison, p.mode, p.side, p.scope, p.treeProjection, p.fileFilter, p.fileSort, p.filesFoldersFirst, p.flatFiles,
				p.currentPath, p.preview, p.sourcePath, p.sourceRev})
			from, end, err = objectListPage(out, r, p.visibleFileCount(), 50, key)
			if err != nil {
				return cliFailure("cursor_expired", err)
			}
		}
		index := 0
		for f := range files {
			if region == "files/selection" && p.currentPath != f.Path {
				continue
			}
			if index >= end {
				break
			}
			index++
			if index <= from {
				continue
			}
			item := objectData{"path": f.Path, "oldPath": f.OldPath, "status": f.Status, "selected": p.currentPath == f.Path}
			if loc := objectFileAddress(repo, p, f.Path); loc != "" {
				item["address"] = loc
			}
			items = append(items, item)
		}
		out["items"] = items
	case "focus":
		out["focus"] = a.cliUIFocus(s, p)
	case "discussion":
		out["discussion"] = objectData{"open": p.collaboration.Open}
	case "comparison":
		out["comparison"] = comparisonOptions(p)
	case "marks":
		items := []any{}
		for _, group := range a.activeCLIMarks(s, p) {
			items = append(items, objectMap(a.cliMarkProjection(group, s, p))["group"])
		}
		return objectOK(objectData{"items": items, "markCount": out["markCount"], "viewToken": out["viewToken"], "address": t.String()})
	case "selection", "viewer/selection", "viewer/old/selection", "viewer/new/selection", "viewer/lines", "viewer/visible", "visible":
		if !a.foregroundPage(s, p) {
			return automationError("view_not_foreground")
		}
		if a.workspacePanelOpen() || p.detailsHidden || detailTargetPending(p) || p.fileJob.busy {
			return automationError("reading_pending")
		}
		if strings.HasSuffix(region, "visible") {
			return a.objectViewport(out, p, t)
		}
		if err := objectBody(out, p, repo, t, region, r.Around); err != nil {
			return cliFailure(err.Error(), err)
		}
	default:
		return automationError("invalid_target")
	}
	return objectOK(out)
}

func objectFileAddress(repo objectRepo, p *page, path string) string {
	if p.hasSource() && p.preview == 1 && path == p.sourcePath && fixedFileRevision(p.sourceRev) {
		return gitAddress(repo, "blob/"+path).With("rev", p.sourceRev).String()
	}
	c := p.comparison
	if c.Old == p.repo.EmptyTree && fixedFileRevision(c.New) {
		return gitAddress(repo, "diff/"+path).With("commit", c.New).String()
	}
	if fixedFileRevision(c.Old) && fixedFileRevision(c.New) && c.Old != c.New {
		return gitAddress(repo, "diff/"+path).With("old", c.Old).With("new", c.New).String()
	}
	return ""
}
func objectHistory(p *page) objectData {
	out := cliFilterDescription(p.query)
	out["window"], out["scope"], out["order"] = historyWindow(p), pageReferenceScopeState(p), p.query.Order
	out["selectionCount"], out["cursor"], out["rows"] = p.selected.Len(), p.commit.OID, len(p.graph.Rows)
	return out
}

func objectBody(out objectData, p *page, repo objectRepo, t address.Address, region string, around int) error {
	var targets []cliUIViewTarget
	if t.Start != 0 {
		target := cliDisplayedTarget(p)
		target.Start, target.End = t.Start, t.End
		if side := t.Get("side"); side != "" {
			if target.Kind != "diff" {
				return fmt.Errorf("invalid_side")
			}
			target.Side = side
		}
		targets = append(targets, target)
	} else {
		pose, ok := p.fileBodyComponentPose()
		if !ok {
			return fmt.Errorf("no_selection")
		}
		for _, span := range cliUISelections(p, pose.Reading) {
			if strings.Contains(region, "/old/") && span.side != "old" || strings.Contains(region, "/new/") && span.side != "new" {
				continue
			}
			target := cliDisplayedTarget(p)
			target.Start, target.End, target.Side = span.start, span.end, span.side
			targets = append(targets, target)
		}
	}
	if len(targets) == 0 {
		return fmt.Errorf("no_selection")
	}
	items := []objectData{}
	for _, v := range targets {
		side, kind := "source", "file"
		var coords []int
		if v.Kind == "diff" {
			side = v.Side
			if side != "old" && side != "new" {
				return fmt.Errorf("invalid_side")
			}
			kind = "diff-" + side
			coords = filebodyview.CommentLines(p.bodyDocumentValue(), side == "old")
			v.Version, v.Path = automationDiffSource(p, side == "old")
		} else if v.Kind != "source" {
			return fmt.Errorf("unsupported_page")
		}
		buf := contextBuffer(p, kind)
		if buf == nil {
			return fmt.Errorf("content_unavailable")
		}
		snapshot := buf.Snapshot()
		first, last := 0, snapshot.LineCount()
		if coords == nil {
			first = max(0, v.Start-around-1)
			last = min(last, v.End+around)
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
			if n < max(1, v.Start-around) || n > v.End+around {
				continue
			}
			begin, end := snapshot.LineStart(i), snapshot.LineEnd(i)
			budget -= end - begin + 1
			if budget < 0 {
				return fmt.Errorf("source_too_large")
			}
			line := snapshot.Slice(begin, end)
			context = append(context, line)
			if n >= v.Start && n <= v.End {
				text = append(text, line)
			}
		}
		if len(text) != v.End-v.Start+1 {
			return fmt.Errorf("lines_unavailable")
		}

		loc := gitAddress(repo, "blob/"+v.Path).With("rev", v.Version)
		if v.Version == "WORKTREE" || v.Version == "INDEX" {
			loc = gitAddress(repo, "blob/"+v.Path).With("version", strings.ToLower(v.Version))
		}
		if v.Kind == "diff" && fixedFileRevision(v.Old) && fixedFileRevision(v.New) {
			if v.Old == p.repo.EmptyTree {
				loc = gitAddress(repo, "diff/"+p.currentPath).With("commit", v.New).With("side", side)
			} else {
				loc = gitAddress(repo, "diff/"+p.currentPath).With("old", v.Old).With("new", v.New).With("side", side)
			}
		}
		loc.Start, loc.End = v.Start, v.End
		items = append(items, objectData{"side": side, "path": v.Path, "version": v.Version, "start": v.Start, "end": v.End, "text": strings.Join(text, "\n"), "context": context, "address": loc.String()})
	}
	if t.Start == 0 {
		out["selection"] = items
	} else {
		out["lines"] = items
	}
	return nil
}

func (a *App) objectCurrent() objectData {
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
	snapshot := objectMap(a.cliUIState(automation.Request{Instance: instance, Local: true}, automation.UIRequest{Page: p.id}, g, true))
	return objectData{"repository": repo, "page": p.id, "kind": p.kind, "commit": p.commit.OID, "path": p.currentPath, "viewToken": a.cliViewToken(s, p), "readiness": snapshot["readiness"], "selectedTarget": snapshot["selectedTarget"], "displayedTarget": snapshot["displayedTarget"]}
}

func objectViewportRows(p *page, side string) []int {
	if _, ok := p.fileBodyComponentPose(); !ok {
		return nil
	}
	rows := p.bodySource.ViewportRows(side, automation.CLISourceLines+1)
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
func (a *App) objectViewport(out objectData, p *page, t address.Address) automation.Response {
	target := cliDisplayedTarget(p)
	side := "source"
	if target.Kind == "diff" {
		side = target.Side
		if t.Get("side") != "" {
			side = t.Get("side")
		}
	} else if target.Kind != "source" || t.Get("side") != "" {
		return automationError("unsupported_page")
	}
	rows := objectViewportRows(p, side)
	if len(rows) == 0 {
		return automationError("viewport_unavailable")
	}
	text, err := p.body.Text(side)
	if err != nil {
		return automationError("content_unavailable")
	}
	var coords []int
	if side != "source" {
		coords = filebodyview.CommentLines(p.bodyDocumentValue(), side == "old")
	}
	budget := automation.CLISourceBytes
	items := []objectData{}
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
		items = append(items, objectData{"number": n, "text": line})
		if len(items) == len(rows) {
			break
		}
	}
	if len(items) == 0 {
		return automationError("content_unavailable")
	}
	out["visible"] = objectData{"side": side, "lines": items, "truncated": len(items) < len(rows)}
	return objectOK(out)
}
