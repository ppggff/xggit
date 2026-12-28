package logs

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

type CancelRequest struct {
	Target          string `json:"target"`
	TaskToken       string `json:"taskToken,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

// cancel ends the reading of the console, or the file it is writing.
type cancel struct {
	h     Host
	scope string
	slots []*cmdexec.Slot
	tasks []feature.TaskSummary
	epoch uint64
	watch *watch
}

// CancelToken changes with the tasks that a scope of diagnostics.cancel ends.
func (l *Engine) CancelToken(h Host, scope string) string {
	switch scope {
	case "export":
		slot := h.Exports()
		root, _ := slot.Root()
		return "log-export:" + h.Run() + ":" + cmdkernel.Key(struct {
			Generation uint64
			Busy       bool
			Execution  string
		}{slot.Seq, slot.Busy, root.RequestID})
	case "read":
		return "log-read:" + h.Run() + ":" + cmdkernel.Key(struct {
			Epoch, Read, Follow  uint64
			ReadBusy, FollowBusy bool
		}{l.State.Session(), l.task.Seq, l.follow.Seq, l.task.Busy, l.follow.Busy})
	}
	return ""
}

func prepareCancel(h Host, args CancelRequest) (feature.Intent[Host], error) {
	l := h.Logs()
	if h.Closing() {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if err := admit(h, cancelCommand, args.ProjectionToken); err != nil {
		return nil, err
	}
	if args.TaskToken != "" && args.TaskToken != l.CancelToken(h, args.Target) {
		return nil, fmt.Errorf("日志任务已变化，请重新查询")
	}
	v := &cancel{h: h, scope: args.Target, epoch: l.State.Session(), watch: l.watch}
	add := func(name string, slot *cmdexec.Slot) {
		root, _ := slot.Root()
		v.slots = append(v.slots, slot)
		v.tasks = append(v.tasks, feature.TaskSummary{Name: name, Generation: slot.Seq, ExecutionID: root.RequestID})
	}
	switch args.Target {
	case "read":
		if !l.State.Shown() {
			return nil, fmt.Errorf("请先打开诊断控制台")
		}
		if l.task.Busy {
			add("diagnostics", &l.task)
		}
		if l.follow.Busy {
			add("diagnostics-live", &l.follow)
		}
	case "export":
		if Exporting(h) {
			add("export", h.Exports())
		}
	default:
		return nil, fmt.Errorf("日志取消范围无效")
	}
	if len(v.slots) == 0 {
		return nil, fmt.Errorf("当前没有对应的日志任务")
	}
	return v, nil
}

// guard names the tasks, and the session of the console when it is its reading
// that ends.
func (v *cancel) guard() cmdkernel.Guard {
	g := cmdkernel.Guard{}
	for _, task := range v.tasks {
		g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: "cancel-job:" + task.Name, Generation: task.Generation})
	}
	if v.scope == "read" {
		g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: "log-console", Generation: v.epoch})
	}
	return g
}

// valid reports whether the same tasks still run.
func (v *cancel) valid() bool {
	if v.h.Closing() {
		return false
	}
	for i, slot := range v.slots {
		if !slot.Busy || slot.Seq != v.tasks[i].Generation {
			return false
		}
	}
	if v.scope == "export" {
		return Exporting(v.h)
	}
	l := v.h.Logs()
	return l.State.Session() == v.epoch && l.watch == v.watch
}

func (v *cancel) Start(Host) (feature.Start, error) {
	if !v.valid() {
		return feature.Start{}, fmt.Errorf("缺少正式任务取消合同")
	}
	task, tasks := v.tasks[0], v.tasks
	return feature.Start{Target: cmdkernel.Target{Facts: cmdkernel.Facts{feature.TaskFact.Of(&task), feature.TasksFact.Of(&tasks)}}, Guard: v.guard(), Release: func() { v.slots, v.watch = nil, nil }}, nil
}

func (v *cancel) Apply(h Host, e *cmdexec.Execution) error {
	if !v.valid() {
		return fmt.Errorf("缺少正式任务取消合同")
	}
	effects := []cmdkernel.Effect{}
	for _, task := range v.tasks {
		effects = append(effects, cancelEffect(task))
	}
	return e.Kernel.CommitGuard(v.guard(), v.guard(), effects, func() cmdkernel.StateToken {
		// Stopping a task tells its command, which may start another reading.
		for i, slot := range v.slots {
			if slot.Busy && slot.Seq == v.tasks[i].Generation {
				slot.Stop()
			}
		}
		if l := h.Logs(); v.scope == "read" && l.watch == v.watch {
			l.release()
		}
		return h.StateToken()
	})
}

type CancelInput struct {
	cmdexec.Empty
	TaskToken string `json:"taskToken,omitempty"`
	Target    string `json:"target,omitempty"`
}

// A diagnostic read/follow pair and a log export use their own token.
// Unrelated application jobs must still use the normal task generation.
func Cancellation(h Host, slot *cmdexec.Slot) (CancelInput, bool) {
	scope := ""
	reading, follow := h.Logs().Slots()
	if slot == reading || slot == follow {
		scope = "read"
	}
	if slot == h.Exports() && Exporting(h) {
		scope = "export"
	}
	if scope == "" {
		return CancelInput{}, false
	}
	return CancelInput{Target: scope, TaskToken: h.Logs().CancelToken(h, scope)}, true
}
