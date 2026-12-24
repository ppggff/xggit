package app

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/logconsole"
	"xggit/internal/operation"
)

func operationControlCommand(id string) bool {
	return id == "operations.filter" || id == "operations.select" || id == "operations.clear" || id == "operations.diagnostics"
}
func operationCommandDefinitions() []commandDefinition {
	str := func(n, t string) feature.Parameter { return feature.Parameter{Name: n, Title: t, Type: "string"} }
	def := func(id string, handler commandHandler, admission feature.Admission, undo commandUndo, contract commandContract, title string, async bool, params ...feature.Parameter) commandDefinition {
		return commandDefinition{handler: handler, contract: contract, admission: admission, undo: undo, UICommandSpec: UICommandSpec{ID: id, Title: title, Parameters: params}, action: "operations-control", async: async}
	}
	return []commandDefinition{
		def("operations.receipts", handleQueryOperationsReceipts, feature.AdmitForeground, undoNone, contract(availableBase, stateObservation, feature.ResultObservation), "查询实际执行收据", false, feature.Parameter{Name: "target", Title: "操作记录 ID", Type: "string", Required: true}),
		def("operations.filter", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateOperations, feature.ResultAuxiliary), "筛选操作历史", false, str("query", "搜索操作历史"), feature.Parameter{Name: "scope", Title: "仓库范围", Type: "string", Enum: []string{"all", "repository"}}, feature.Parameter{Name: "result", Title: "操作结果", Type: "string", Enum: []string{"all", "abnormal", "running", "canceled"}}, str("projectionToken", "操作历史版本")),
		def("operations.select", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateOperations, feature.ResultAuxiliary), "展开操作记录", false, str("target", "操作记录 ID，空值收起"), feature.Parameter{Name: "visible", Title: "展开记录", Type: "boolean"}, str("projectionToken", "操作历史版本")),
		def("operations.clear", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateOperations, feature.ResultAuxiliary), "清空操作记录", false, str("projectionToken", "操作历史版本")),
		def("operations.diagnostics", handleAuxiliary, feature.AdmitResolved, undoNone, contract(availableBase, stateOperations, feature.ResultAuxiliary), "查看操作关联诊断", true, feature.Parameter{Name: "target", Title: "操作记录 ID", Type: "string", Required: true}, str("task", "操作任务键"), str("projectionToken", "操作历史版本")),
	}
}

func operationResultID(v string) string {
	switch v {
	case "仅异常":
		return "abnormal"
	case "正在运行":
		return "running"
	case "已取消":
		return "canceled"
	}
	return "all"
}
func operationResultLabel(v string) string {
	return map[string]string{"all": "全部结果", "abnormal": "仅异常", "running": "正在运行", "canceled": "已取消"}[v]
}
func operationTaskKey(t operation.Task) string { return t.Run + "/" + strconv.FormatUint(t.ID, 10) }

type UIOperationCandidate struct {
	Receipts   operation.ReceiptSummary `json:"receipts"`
	ID         string                   `json:"id"`
	Kind       string                   `json:"kind"`
	Target     string                   `json:"target"`
	Repository string                   `json:"repository"`
	Status     string                   `json:"status"`
	TaskCount  int                      `json:"taskCount"`
	Tasks      []UIOperationTask        `json:"tasks"`
	Omitted    int                      `json:"tasksOmitted"`
}
type UIOperationTask struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	Result string `json:"result"`
}
type UIOperationsState struct {
	Open                bool                   `json:"open"`
	Query               string                 `json:"query"`
	Scope               string                 `json:"scope"`
	Result              string                 `json:"result"`
	Expanded            string                 `json:"expanded"`
	Token               string                 `json:"token"`
	Recording           bool                   `json:"recording"`
	Failure             string                 `json:"failure,omitempty"`
	Retained            int                    `json:"retainedCount"`
	CandidatesAvailable bool                   `json:"candidatesAvailable"`
	Visible             int                    `json:"visibleCount"`
	Candidates          []UIOperationCandidate `json:"candidates"`
	Omitted             int                    `json:"omitted"`
}

func (a *App) operationControlKey() string {
	return operationControlKeyFor(a.actionView.filter, a.operationScopeID(), operationResultID(a.actionView.result), a.actionView.expanded)
}
func operationControlKeyFor(query, scope, result, expanded string) string {
	return cmdkernel.Key(struct{ Query, Scope, Result, Expanded string }{query, scope, result, expanded})
}
func (a *App) operationScopeID() string {
	if a.actionView.repoOnly {
		return "repository"
	}
	return "all"
}
func (a *App) operationProjectionToken() string {
	var rev uint64
	if a.actions != nil {
		rev = a.actions.Revision()
	}
	current := ""
	if a.actionView.repoOnly && a.current() != nil {
		current = a.current().repo.Location()
	}
	return fmt.Sprintf("operations:%s:%d:%p:%d:%s:%s", a.commandRun(), a.actionView.session, a.actions, rev, a.operationControlKey(), cmdkernel.Key(current))
}
func (a *App) refreshOperationEntries() {
	if a.actions == nil {
		return
	}
	revision := a.actions.Revision()
	if a.actionView.entriesStore != a.actions || revision != a.actionView.revision {
		a.actionView.entries = a.actions.Snapshot()
		a.actionView.entriesStore = a.actions
		a.actionView.revision = revision
	}
}
func (a *App) retainedOperation(id string) (operation.Record, bool) {
	if id == "" {
		return operation.Record{}, false
	}
	if a.actions != nil {
		for _, r := range a.actions.Snapshot() {
			if r.ID == id {
				return r, true
			}
		}
	}
	return operation.Record{}, false
}
func (a *App) operationsUIState() UIOperationsState {
	v := UIOperationsState{Open: a.actionView.open, Query: a.actionView.filter, Scope: a.operationScopeID(), Result: operationResultID(a.actionView.result), Token: a.operationProjectionToken(), Recording: !a.prefs.OperationsDisabled, Expanded: a.actionView.expanded, Candidates: []UIOperationCandidate{}}
	if a.actions == nil {
		return v
	}
	_, v.Retained, v.Recording, v.Failure = a.actions.Metadata()
	if !v.Open {
		return v
	}
	a.refreshOperationEntries() // a runtime cache, not a restored/user selection
	v.Expanded = ""
	for _, r := range a.actionView.entries {
		if r.ID == a.actionView.expanded {
			v.Expanded = r.ID
			break
		}
	}
	rows := a.visibleOperations()
	v.CandidatesAvailable, v.Visible = true, len(rows)
	for _, r := range rows[:min(128, len(rows))] {
		c := UIOperationCandidate{ID: r.ID, Kind: r.Kind, Target: r.Target, Repository: r.RepositoryPath, Status: r.Status, TaskCount: len(r.Tasks), Tasks: []UIOperationTask{}}
		c.Receipts = r.Receipts.Summary()
		for _, t := range r.Tasks[:min(16, len(r.Tasks))] {
			c.Tasks = append(c.Tasks, UIOperationTask{operationTaskKey(t), t.Kind, t.Result})
		}
		c.Omitted = len(r.Tasks) - len(c.Tasks)
		v.Candidates = append(v.Candidates, c)
	}
	v.Omitted = len(rows) - len(v.Candidates)
	return v
}
func (a *App) resolveOperationControl(id string, args cmdexec.Args) (*auxiliaryIntent, error) {
	if args.ProjectionToken != "" && args.ProjectionToken != a.operationProjectionToken() {
		return nil, fmt.Errorf("操作历史已变化，请重新查询")
	}
	store := a.operationStore()
	view := &a.actionView
	before := &feature.PanelSummary{Session: view.session, Panel: "operations", Visible: view.open, Key: a.operationControlKey(), Selected: view.expanded}
	after := *before
	v := &auxiliaryIntent{before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(before)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&after)}}, kind: "operations.view.applied", swap: func() {}}
	switch id {
	case "operations.filter":
		if args.Query == nil && !args.Present["scope"] && !args.Present["result"] {
			return nil, fmt.Errorf("请提供操作历史条件")
		}
		query, repoOnly, result := view.filter, view.repoOnly, view.result
		if args.Query != nil {
			query = *args.Query
		}
		if args.Present["scope"] {
			repoOnly = args.Scope == "repository"
		}
		if args.Present["result"] {
			result = operationResultLabel(args.Result)
		}
		after.Key = operationControlKeyFor(query, map[bool]string{false: "all", true: "repository"}[repoOnly], operationResultID(result), view.expanded)
		v.changed = before.Key != after.Key
		v.swap = func() { view.filter, view.repoOnly, view.result = query, repoOnly, result }
	case "operations.select":
		target := args.Target
		if args.Visible != nil && !*args.Visible {
			target = ""
		}
		if target != "" {
			if _, ok := a.retainedOperation(target); !ok {
				return nil, fmt.Errorf("操作记录已不再保留")
			}
			// Recording this selection can evict an oldest record at capacity.
			v.validate = func() error {
				if _, ok := a.retainedOperation(target); !ok {
					return fmt.Errorf("操作记录已不再保留")
				}
				return nil
			}
		}
		after.Selected = target
		after.Key = operationControlKeyFor(view.filter, a.operationScopeID(), operationResultID(view.result), target)
		v.changed = view.expanded != target
		v.swap = func() { view.expanded = target }
	case "operations.clear":
		after.Selected, after.Count = "", 0
		after.Key = operationControlKeyFor(view.filter, a.operationScopeID(), operationResultID(view.result), "")
		v.kind, v.changed = "operations.history.cleared", true
		v.swap = func() {
			store.Clear()
			view.expanded = ""
			view.entries = nil
			view.revision, view.entriesStore = store.Revision(), store
		}
	case "operations.diagnostics":
		r, ok := a.retainedOperation(args.Target)
		if !ok {
			return nil, fmt.Errorf("操作记录已不再保留")
		}
		if a.win == nil && a.uiPost == nil {
			return nil, fmt.Errorf("此命令需要应用窗口")
		}
		task := ""
		if args.Task != "" {
			found := false
			for _, t := range r.Tasks {
				if operationTaskKey(t) == args.Task {
					task, found = operationTaskKey(t), true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("任务不属于此操作记录")
			}
		}
		read, err := a.resolveDiagnosticRead(id, cmdexec.Args{}, logconsole.OpenContext{FromOperations: true, Operation: r.ID, Task: task})
		if err != nil {
			return nil, err
		}
		read.operationStore, read.operationBefore = store, *before
		return diagnosticReadAuxiliary(read), nil
	}
	prior := v.validate
	v.validate = func() error {
		if a.actions != store || view.session != before.Session || view.open != before.Visible || a.operationControlKey() != before.Key {
			return fmt.Errorf("原操作历史目标已变化")
		}
		if prior != nil {
			return prior()
		}
		return nil
	}
	return v, nil
}
func operationFilterText(r operation.Record, locale string) string {
	return strings.ToLower(strings.Join([]string{actionLabel(r.Kind, locale), operationDisplayTarget(r), r.Repository, actionStatus(r.Status, locale)}, "\n"))
}

// Only project the affected bookmark. Serialized post-state can include
// unrelated bookmarks, filters and drafts from other actions.
func operationDisplayTarget(r operation.Record) string {
	if r.Command != nil && r.Command.ID == "favorite.set" {
		var args struct{ Name, Target, Path string }
		if json.Unmarshal(r.Command.Arguments, &args) == nil {
			b := Bookmark{Label: args.Name, Target: args.Target, Path: args.Path}
			if name := operationBookmarkName(b); name != "" {
				return name
			}
		}
	}
	if r.Target == "" && len(r.After) > 0 {
		var s operationState
		if json.Unmarshal(r.After, &s) == nil && s.Page != nil {
			if s.Page.Commit != "" {
				return s.Page.Commit
			}
			return s.Page.Title
		}
	}
	return r.Target
}
func operationBookmarkName(b Bookmark) string {
	if b.Label != "" {
		return b.Label
	}
	return strings.TrimSpace(b.Target + " " + b.Path)
}
