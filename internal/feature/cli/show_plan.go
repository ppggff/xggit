package cli

import (
	"encoding/json"
	"strings"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/sourceread"
)

// ShowTicket belongs to one UI command. Only the detached ShowRead may
// cross the worker boundary. The command retains the latest value.
type ShowTicket struct {
	*showTarget
	originalView, arrived, rejection string
}

// Only the initial synchronous resolver builds this value. Subsequent
// progress replaces the small ticket without duplicating the source.
type showTarget struct {
	grantRevision               uint64
	repo, todoEntry             string
	actor                       collaboration.Actor
	target                      sourceread.Target
	binding                     SourceBinding
	line                        ViewTarget
	source                      bool
	local                       bool
	todoID, itemID, todoComment string
	todoRevision                uint64
}

func (g Scope) ShowAvailability(registered bool, modal func() bool) string {
	if !registered || !g.CanWrite() {
		return "collaboration_access_required"
	}
	if modal() {
		return "view_not_ready"
	}
	return "available"
}

func (h ReadAccess) PlanShow(req automation.Request, r automation.UIRequest, g Scope, actor collaboration.Actor, repo string,
	view func() string, modal func() bool, lineTarget func(repo, ref string) (ViewTarget, bool)) (*ShowTicket, automation.Response) {
	if view() != r.View {
		return nil, Error("view_changed")
	}
	if reason := g.ShowAvailability(true, modal); reason != "available" {
		return nil, Error(reason)
	}
	plan := &ShowTicket{showTarget: &showTarget{repo: repo, actor: actor, grantRevision: g.Revision()}, originalView: r.View}
	isNumber := !strings.Contains(r.Target, ":")
	parts := strings.Split(r.Target, ":")
	isTodo := len(parts) == 5 && (parts[3] == "todo" || parts[3] == "thread")
	if len(parts) == 5 && parts[3] == "todo-item" {
		if parts[1] != req.Instance {
			return nil, Error("instance_mismatch")
		}
		if !g.Active(parts[2], h.Sources.catalog) {
			return nil, Error("permission_denied")
		}
		if plan.repo != parts[2] {
			return nil, Error("different_repository")
		}
		spaces := map[string]bool{plan.repo: true}
		scope := TodoScope{Instance: req.Instance, Spaces: spaces, State: h.Store.Published(spaces)}
		todo, item, ok := scope.CompositeReference(plan.repo, r.Target)
		if !ok {
			return nil, Error("not_found")
		}
		if err := plan.prepareItem(h.Sources, scope.State, todo, item, h.ContentRead); err != nil {
			return nil, TodoFailure(err)
		}
	} else if isNumber || isTodo {
		spaces := map[string]bool{plan.repo: true}
		if isTodo && parts[1] == req.Instance && !g.Active(parts[2], h.Sources.catalog) {
			return nil, Error("permission_denied")
		}
		if isTodo && parts[1] == req.Instance && parts[2] != plan.repo {
			return nil, Error("different_repository")
		}
		scope := TodoScope{Instance: req.Instance, Spaces: spaces, State: h.Store.Published(spaces)}
		obj, err := scope.Object(r.Target, "")
		if err != nil {
			return nil, TodoFailure(err)
		}
		plan.todoEntry = obj.ID
		if obj.Kind == "thread" {
			plan.todoEntry = "thread:" + obj.ID
		}
	} else {
		data, _ := json.Marshal(automation.GitRequest{AtRef: r.Target})
		sourceReq := req
		sourceReq.Method, sourceReq.Arguments, sourceReq.WaitMillis = "cli.git.read", data, 0
		target, repo, err := h.Target(sourceReq)
		if err != nil {
			return nil, TodoFailure(err)
		}
		if repo != plan.repo {
			return nil, Error("different_repository")
		}
		plan.target, plan.source = target, true
		line, _ := lineTarget(repo, r.Target)
		if !target.RequiresDiffLine() || line.Side != "source" {
			plan.line = line
		}
		plan.binding, err = h.Sources.forRef(repo, r.Target)
		if err != nil {
			return nil, TodoFailure(err)
		}
	}

	return plan, automation.Response{}
}

// Native Todo navigation shares the resolved item and reading guards. It
// does not require the external connection to be enabled.
func (s Sources) LocalItem(space, view string, state collaboration.State, todo collaboration.Todo, item collaboration.TodoItem) (*ShowTicket, *automation.Error) {
	plan := &ShowTicket{showTarget: &showTarget{local: true, repo: space}, originalView: view}
	if err := plan.prepareItem(s, state, todo, item, true); err != nil {
		return nil, err
	}
	return plan, nil
}

func (plan *showTarget) prepareItem(sources Sources, state collaboration.State, todo collaboration.Todo, item collaboration.TodoItem, contentRead bool) *automation.Error {
	target := collaboration.DescribeTodoItem(state, todo.Space, item)
	if !target.Available {
		return TodoError("target_unavailable", "源条目不可用")
	}
	plan.todoID, plan.itemID, plan.todoRevision = todo.ID, item.ID, todo.Revision
	if item.Kind != "git" {
		plan.todoEntry, plan.todoComment = target.Entry, target.Comment
		return nil
	}
	if !contentRead {
		return TodoError("permission_denied", "需开启正文权限")
	}
	binding, err := sources.Default(todo.Space)
	if err != nil {
		return TodoError("repository_unavailable", err.Error())
	}
	if binding.Identity != item.Source.Identity {
		return TodoError("source_changed", "仓库来源已变化")
	}
	plan.binding, plan.source, plan.target = binding, true, SavedTodoTarget(item.Source)
	return nil
}

type showInput struct {
	cmdexec.Empty
	ProjectionToken string `json:"projectionToken,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
}

func (d *ShowTicket) Arguments(repo, page string) json.RawMessage {
	return cmdexec.EncodeArgs(showInput{Page: page, Repository: repo, ProjectionToken: d.originalView})
}

func (d *ShowTicket) View() string {
	if d == nil {
		return ""
	}
	return d.originalView
}
func (d *ShowTicket) Executor() (gitread.Executor, bool) {
	return d.binding.Executor, d.source && d.line.Start == 0
}

type ItemCheck func(repo, id, item string, revision uint64, source bool, entry, comment string) bool

func (d *ShowTicket) Current(view string, enabled, contentRead bool, live ActorCheck, current func(string, SourceBinding) bool, check ItemCheck) bool {
	return view == d.originalView && (d.local || enabled && live(d.actor, d.repo, d.grantRevision, true)) &&
		(!d.source || (d.local || contentRead) && current(d.repo, d.binding)) &&
		(d.todoID == "" || check(d.repo, d.todoID, d.itemID, d.todoRevision, d.source, d.todoEntry, d.todoComment))
}

// Begin runs after steering advances. Capture the new view for settlement
// and choose between a list entry, an already loaded line and a new read.
type ShowRoute struct {
	Todo, Reuse    bool
	Entry, Comment string
	Line           ViewTarget
	Read           ShowRead
}

func (d ShowTicket) WithView(view string) *ShowTicket { d.originalView = view; return &d }
func (d *ShowTicket) Begin(onTodo bool) (ShowRoute, error) {
	if !d.source {
		return ShowRoute{Todo: true, Entry: d.todoEntry, Comment: d.todoComment, Reuse: d.todoID != "" && onTodo}, nil
	}
	if d.line.Start > 0 {
		return ShowRoute{Line: d.line}, nil
	}
	if d.target.Scope != "" && d.target.Path == "" {
		return ShowRoute{}, &feature.Rejection{Code: "target_unavailable", Message: "工作区展示需要明确的文件引用"}
	}
	return ShowRoute{Read: ShowRead{d.binding, d.target}}, nil
}
func (d ShowTicket) Arrived(page string) *ShowTicket { d.arrived = page; return &d }
func (d *ShowTicket) ArrivedAtEntry(page, selected string, foreground bool) *ShowTicket {
	if selected == d.todoEntry && foreground {
		return d.Arrived(page)
	}
	return d
}
func (d ShowTicket) Rejected(code string) *ShowTicket { d.rejection = code; return &d }
func SettleShow(current bool, sourceErr *automation.Error, tr func(string) string) *cmdkernel.Error {
	if !current {
		return &cmdkernel.Error{Code: "view_changed", Message: tr("前台现场已变化")}
	}
	if sourceErr == nil {
		return nil
	}
	message := sourceErr.Message
	if sourceErr.Code == "source_changed" {
		message = tr("原代码版本已变化")
	}
	return &cmdkernel.Error{Code: sourceErr.Code, Message: message}
}
