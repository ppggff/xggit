package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/detailread"
	"xggit/internal/filebodyview"
	"xggit/internal/gitread"
	"xggit/internal/readingcontrol"
	"xggit/internal/sourceread"
)

type cliShowAdmission struct {
	grantRevision                 uint64
	repo, originalView, todoEntry string
	actor                         collaboration.Actor
	target                        sourceread.Target
	binding                       cliSourceBinding
	line                          cliUIViewTarget
	source                        bool
	local                         bool
	todoID, itemID, todoComment   string
	todoRevision                  uint64
	arrived, rejection            string
}

type cliShowOperation struct {
	repository, client, author string
	destination                *cliShowAdmission
}

type cliShowProjection struct {
	SchemaVersion int    `json:"schemaVersion"`
	Status        string `json:"status"`
	Operation     string `json:"operationId"`
	Reason        string `json:"reason,omitempty"`
	Page          string `json:"page,omitempty"`
}

func cliUIOperationID(data json.RawMessage) string {
	var v cliShowProjection
	_ = json.Unmarshal(data, &v)
	return v.Operation
}

func (a *App) cliShowAvailability(g cliScope, registered bool) string {
	if !registered || !g.write {
		return "collaboration_access_required"
	}
	if a.workspaceModalOpen() {
		return "view_not_ready"
	}
	return "available"
}

func (a *App) cliShow(req automation.Request, r automation.UIRequest, g cliScope, actor collaboration.Actor) automation.Response {
	s := a.current()
	if s == nil || s.current() == nil || !a.cliUIRepository(g, a.collaborationSpace(s)) {
		return automationError("permission_denied")
	}
	p := s.current()
	if a.cliViewToken(s, p) != r.View {
		return automationError("view_changed")
	}
	if reason := a.cliShowAvailability(g, true); reason != "available" {
		return automationError(reason)
	}
	plan := &cliShowAdmission{repo: a.collaborationSpace(s), actor: actor, originalView: r.View, grantRevision: g.Revision}
	isNumber := !strings.Contains(r.Target, ":")
	parts := strings.Split(r.Target, ":")
	isTodo := len(parts) == 5 && (parts[3] == "todo" || parts[3] == "thread")
	if len(parts) == 5 && parts[3] == "todo-item" {
		if parts[1] != req.Instance {
			return automationError("instance_mismatch")
		}
		if !a.cliUIRepository(g, parts[2]) {
			return automationError("permission_denied")
		}
		if plan.repo != parts[2] {
			return automationError("different_repository")
		}
		spaces := map[string]bool{plan.repo: true}
		scope := cliTodoScope{instance: req.Instance, spaces: spaces, state: a.collaboration.store.Published(spaces)}
		todo, item, ok := scope.compositeReference(plan.repo, r.Target)
		if !ok {
			return automationError("not_found")
		}
		if err := a.prepareTodoItemDestination(plan, scope.state, todo, item, a.prefs.AutomationContentRead); err != nil {
			return cliTodoFailure(err)
		}
	} else if isNumber || isTodo {
		spaces := map[string]bool{plan.repo: true}
		if isTodo && parts[1] == req.Instance && !a.cliUIRepository(g, parts[2]) {
			return automationError("permission_denied")
		}
		if isTodo && parts[1] == req.Instance && parts[2] != plan.repo {
			return automationError("different_repository")
		}
		scope := cliTodoScope{instance: req.Instance, spaces: spaces, state: a.collaboration.store.Published(spaces)}
		obj, err := scope.object(r.Target, "")
		if err != nil {
			return cliTodoFailure(err)
		}
		plan.todoEntry = obj.id
		if obj.kind == "thread" {
			plan.todoEntry = "thread:" + obj.id
		}
	} else {
		data, _ := json.Marshal(automation.GitRequest{AtRef: r.Target})
		sourceReq := req
		sourceReq.Method, sourceReq.Arguments, sourceReq.WaitMillis = "cli.git.read", data, 0
		target, repo, err := a.cliSourceTarget(sourceReq)
		if err != nil {
			return cliTodoFailure(err)
		}
		if repo != plan.repo {
			return automationError("different_repository")
		}
		plan.target, plan.source = target, true
		plan.line, _ = a.cliMarkTarget(req.Instance, repo, r.View, p, r.Target)
		if isCLIGitRef(r.Target) {
			var ref cliSourceReference
			ref, err = a.cliGitReference(r.Target)
			plan.binding = ref.binding
		} else {
			plan.binding, err = a.cliSourceBinding(repo)
		}
		if err != nil {
			return cliTodoFailure(err)
		}
	}
	args := uiCommandArgs{Page: p.id, Repository: a.repositoryCommandKey(s), ProjectionToken: r.View}
	a.automation.ui.showAdmission = plan
	defer func() { a.automation.ui.showAdmission = nil }()
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "ui.show", Source: "automation", Arguments: commandArguments(args)})
	if result.RequestID == "" {
		if result.Error != nil {
			return automationError(result.Error.Code)
		}
		return automationError("target_unavailable")
	}
	op := &a.automation.ui
	if op.operations == nil {
		op.operations = map[string]cliShowOperation{}
	}
	if len(op.operationOrder) >= 96 {
		delete(op.operations, op.operationOrder[0])
		op.operationOrder = op.operationOrder[1:]
	}
	op.operationOrder = append(op.operationOrder, result.RequestID)
	op.operations[result.RequestID] = cliShowOperation{plan.repo, actor.ClientID, actor.ID, plan}
	return a.cliShowResult(result.RequestID, g, actor)
}

func (a *App) cliShowResult(id string, g cliScope, actor collaboration.Actor) automation.Response {
	op, ok := a.automation.ui.operations[id]
	if !ok || !g.write || op.client != actor.ClientID || op.author != actor.ID || !a.cliUIRepository(g, op.repository) ||
		op.destination.source && !a.prefs.AutomationContentRead {
		return automationError("not_found")
	}
	result, ok := a.UICommandResult(id)
	if !ok {
		return automationError("not_found")
	}
	response := cliShowProjection{SchemaVersion: 1, Status: result.Status, Operation: id, Page: op.destination.arrived}
	switch {
	case result.Error != nil:
		response.Reason = result.Error.Code
		if response.Reason == "execution_failed" && op.destination.rejection != "" {
			response.Reason = op.destination.rejection
		}
	case result.Status == "completed" && response.Page != "":
		response.Status = "arrived"
	case result.Status == "completed":
		response.Status, response.Reason = "failed", "target_unavailable"
	}
	if actor.ClientID == collaboration.LocalCLI {
		out := objectData{"status": response.Status, "operationId": id, "command": "ui.show", "page": response.Page}
		if response.Reason != "" {
			out["reason"] = response.Reason
		}
		if response.Status == "arrived" {
			out["status"] = "completed"
			out["current"] = a.objectCurrent()
			s := a.current()
			out["stillCurrent"] = s != nil && s.current() != nil && s.current().id == response.Page
			if d := op.destination; d.source {
				start, end := d.target.Start, d.target.End
				if d.target.Anchor.Kind == "line" {
					start, end = d.target.Anchor.Line, d.target.Anchor.EndLine
				}
				if start > 0 {
					visibility := "unverified"
					if out["stillCurrent"] == true {
						p := s.current()
						side := d.target.Side
						if d.target.Anchor.Kind == "line" {
							side = d.target.Anchor.Side
						}
						if p.preview == 1 && p.hasSource() {
							side = "source"
						}
						if rows := objectViewportRows(p, side); len(rows) > 0 {
							visibility = "outside"
							for _, line := range rows {
								if line == start {
									visibility = "start_visible"
									break
								}
							}
						}
					}
					out["requestedLines"] = objectData{"start": start, "end": end, "visibility": visibility}
				}
			}
		}
		v := objectOK(out)
		v.Ready = response.Status != "running" && response.Status != "queued" && response.Status != "accepted"
		return v
	}
	return automationResponse(response, response.Status != "running" && response.Status != "queued" && response.Status != "accepted")
}

func (a *App) resolveCLIShow(args uiCommandArgs) (*readLifecycleIntent, error) {
	d := a.automation.ui.showAdmission
	s, p, err := a.commandOwnerPageByID(args, func(p *page) bool { return p != nil })
	if err != nil || d == nil || !a.foregroundPage(s, p) || d.originalView != args.ProjectionToken || a.cliViewToken(s, p) != d.originalView {
		return nil, &commandPreparationError{"view_changed", "前台现场已变化"}
	}
	return a.prepareShowIntent("ui.show", s, p, d)
}

func (a *App) prepareShowIntent(command string, s *session, p *page, d *cliShowAdmission) (*readLifecycleIntent, error) {
	if err := a.handoffCollaborationInput(s, p); err != nil {
		return nil, err
	}
	guard := a.historyOwnerGuard(s, p)
	v := &readLifecycleIntent{id: command, route: command, cliShow: d, owner: s, origin: p,
		focus: p, activate: true, guard: guard, originGuard: guard, startFocus: a.navigationFocus(), location: p.repo.Location(),
		state: commandKernelReadLifecycle{Operation: command, Phase: "requested", Location: p.repo.Location()}}
	if d.source && d.line.Start == 0 {
		binding, err := a.newExecutionBinding(d.binding.executor)
		if err != nil {
			return nil, err
		}
		v.binding = binding
	}
	return v, nil
}

func (a *App) cliShowCurrent(v *readLifecycleIntent) bool {
	s, p, d := v.owner, v.origin, v.cliShow
	return a.foregroundPage(s, p) && a.navigationFocus() == v.startFocus && a.cliViewToken(s, p) == d.originalView &&
		(d.local || a.prefs.AutomationEnabled && a.cliActorLive(d.actor, d.repo, d.grantRevision, true)) &&
		(!d.source || (d.local || a.prefs.AutomationContentRead) && a.cliSourceBindingCurrent(d.repo, d.binding)) &&
		a.todoItemDestinationCurrent(d)
}

func (a *App) applyCLIShow(v *readLifecycleIntent) error {
	s, p, d := v.owner, v.origin, v.cliShow
	if !a.cliShowCurrent(v) {
		return &commandPreparationError{"view_changed", "前台现场已变化"}
	}
	a.automation.ui.steering++
	d.originalView = a.cliViewToken(s, p)
	if !d.source {
		dest, err := a.openTodoPageDestination(s, p, d.todoEntry, d.todoID != "" && p.kind == "todo", d.todoComment)
		if err != nil {
			return err
		}
		if dest.kind == "todo" && dest.todoListValue().Selected == d.todoEntry && a.foregroundPage(s, dest) {
			d.arrived = dest.id
		}
		return nil
	}
	if d.line.Start > 0 {
		return a.revealCLILine(v)
	}
	if d.target.Scope != "" && d.target.Path == "" {
		return &commandPreparationError{"target_unavailable", "工作区展示需要明确的文件引用"}
	}
	e, parent := a.commands.active, a.commands.activeTask
	reader := a.fileReader()
	admitted := *d
	a.runTask(e, parent, &p.sourceJob, d.binding.location, "cli-show-source",
		taskResources{binding: v.binding}, discardCanceledRead, func(ctx context.Context) (func(), error) {
			snapshot, err := readCLIShow(ctx, reader, v.binding, admitted)
			sourceErr, precise := err.(*automation.Error)
			if err != nil && !precise {
				return nil, err
			}
			return func() {
				if !a.cliShowCurrent(v) {
					d.rejection = "view_changed"
					e.fail("view_changed", a.tr("前台现场已变化"))
					return
				}
				if sourceErr != nil {
					d.rejection = sourceErr.Code
					message := sourceErr.Message
					if sourceErr.Code == "source_changed" {
						message = a.tr("原代码版本已变化")
					}
					e.fail(sourceErr.Code, message)
					return
				}
				if err := a.handoffCollaborationInput(s, p); err != nil {
					e.fail("input_pending", a.tr("输入尚未交接"))
					return
				}
				d.arrived = a.installCLIShow(v, snapshot)
			}, nil
		})
	return nil
}

func (a *App) revealCLILine(v *readLifecycleIntent) error {
	s, p, target := v.owner, v.origin, v.cliShow.line
	line := target.Start
	if target.Side != "source" {
		line = 0
		for i, n := range filebodyview.CommentLines(p.bodyDocumentValue(), target.Side == "old") {
			if n == target.Start {
				line = i + 1
				break
			}
		}
	}
	if line == 0 || p.body == nil {
		return &commandPreparationError{"target_changed", "当前正文没有该行"}
	}
	position, err := p.body.PlanReader(target.Side, readingcontrol.Request{Mode: "goto.apply", Line: fmt.Sprint(line), HasLine: true}, p.fileBodyReadingValue(), a.fileBodyDiffOptions(p))
	if err != nil {
		return err
	}
	before := a.lifecycleValue(s, p, p.repo, "reading")
	after := a.lifecycleValue(s, p, p.repo, "positioned")
	if a.publishReadLifecycle(a.commands.active, "page.activated", before, after, func() {
		p.body.Install(position)
		p.bodyReadingVersion++
		p.bodyDelivery = filebodyview.Delivery{Kind: "reveal", Version: p.bodyReadingVersion}
	}) {
		v.cliShow.arrived = p.id
	}
	return nil
}

type cliShowSnapshot struct {
	repo        *gitread.Repo
	comparison  gitread.Comparison
	commit      gitread.Commit
	files       []gitread.File
	f           gitread.File
	content     *fileContent
	bodyMode    int
	line        int
	side, scope string
}

func readCLIShow(ctx context.Context, reader fileContentReader, binding *gitread.Binding, d cliShowAdmission) (cliShowSnapshot, error) {
	var v cliShowSnapshot
	source := sourceread.Read(ctx, binding, d.binding.location, d.binding.identity, d.target, 0)
	if source.Status != "current" {
		return v, cliTodoError(source.Status, source.Status)
	}
	ctx = gitread.WithBinding(ctx, binding)
	location := d.binding.location
	if source.Worktree != "" {
		location = source.Worktree
	}
	repo, err := gitread.Open(ctx, location)
	if err != nil {
		return v, err
	}
	if repo.Identity() != d.binding.identity {
		return v, fmt.Errorf("repository_changed")
	}
	v.repo = repo

	v.scope = source.Scope
	v.comparison = gitread.Comparison{Old: source.Old, New: source.New, Scope: source.Scope}
	head := source.Head
	if source.Kind == "file" {
		if source.Version == "HEAD" {
			source.Version = head
		}
		v.comparison = gitread.Comparison{Old: source.Version, New: source.Version}
	}
	if head == "" && fixedFileRevision(v.comparison.New) {
		head = v.comparison.New
	}
	if head != "" {
		if v.commit, err = repo.Commit(ctx, head); err != nil {
			return v, err
		}
	}
	if source.Path == "" {
		v.files, err = repo.ChangedPaths(ctx, v.comparison)
		return v, err
	}
	v.f = gitread.File{Path: source.Path, OldPath: source.Path}
	v.side, v.line = source.Side, source.Line
	if v.line == 0 {
		v.line = d.target.Start
	}
	if v.comparison.Old != v.comparison.New && source.Scope != "untracked" {
		files, err := repo.ChangedPaths(ctx, v.comparison)
		if err != nil {
			return v, err
		}
		for _, f := range files {
			if source.Side == "old" && f.OldPath == source.Path || source.Side != "old" && f.Path == source.Path {
				v.f = f
				break
			}
		}
	}
	if v.comparison.Old == v.comparison.New || v.f.Status == "" {
		v.bodyMode, v.scope = 1, ""
		v.f.Path, v.f.OldPath, v.side = source.Path, source.Path, "source"
		v.comparison = gitread.Comparison{Old: source.Version, New: source.Version}
	}
	if want := d.target.Anchor; want.Kind == "line" && want.Old != want.New && v.bodyMode != 0 {
		return v, cliTodoError("source_changed", "source_changed")
	}
	readSide := 0
	if v.side == "old" {
		readSide = 1
	}
	v.content, err = reader.read(ctx, repo, detailread.FileRequest{Comparison: v.comparison, Mode: v.bodyMode, Side: readSide, Scope: v.scope,
		File: v.f, Limit: gitread.MaxBlob, Strict: true})
	if err == nil && (v.content == nil || v.content.large || v.content.noticeOnly || (v.bodyMode == 0 && !v.content.model.HasPatch()) || (v.bodyMode == 1 && !v.content.model.HasSource())) {
		return v, fmt.Errorf("target_unavailable")
	}
	if err == nil && source.ContentDigest != "" && collaboration.Hash(string(v.content.raw)) != source.ContentDigest {
		return v, cliTodoError("source_changed", "source_changed")
	}
	return v, err
}

func (a *App) installCLIShow(plan *readLifecycleIntent, v cliShowSnapshot) string {
	title := a.tr("代码位置")
	if v.f.Path != "" {
		title = path.Base(v.f.Path)
	}
	p := newPage(v.repo, title, "compare")
	restorePageSidebar(p, capturePageSidebar(plan.origin))
	p.primaryReady, p.mode, p.comparison, p.commit, p.fullContext = true, v.bodyMode, v.comparison, v.commit, v.line > 0
	p.files, p.scope = v.files, v.scope
	if v.content != nil {
		p.files = []gitread.File{v.f}
		p.buildTree()
		setFileIdentity(p, v.f)
		if v.side == "source" {
			p.pendingLine = v.line
		} else if v.line > 0 {
			p.pendingComment = &collaboration.Anchor{Path: v.f.Path, Side: v.side, Line: v.line}
		}
		v.content.install(a, p)
	} else {
		p.buildTree()
	}
	if !a.addPage(plan.owner, p) || !a.foregroundPage(plan.owner, p) {
		return ""
	}
	return p.id
}
