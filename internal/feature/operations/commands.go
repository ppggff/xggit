package operations

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/operation"
)

type FilterRequest struct {
	Query           *string `json:"query,omitempty"`
	Scope           *string `json:"scope,omitempty"`
	Result          *string `json:"result,omitempty"`
	ProjectionToken string  `json:"projectionToken,omitempty"`
}

type SelectRequest struct {
	Target          string `json:"target,omitempty"`
	Visible         *bool  `json:"visible,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

type ClearRequest struct {
	ProjectionToken string `json:"projectionToken,omitempty"`
}

type DiagnosticsRequest struct {
	Target          string `json:"target"`
	Task            string `json:"task,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

// source is the window that a command was prepared for.
type source struct {
	store  *operation.Store
	before feature.PanelSummary
}

func sourceOf(h Host, token string) (source, error) {
	if err := shownFor(h, token); err != nil {
		return source{}, err
	}
	return source{h.Store(), h.History().State.PanelSummary()}, nil
}

func (v source) check(h Host) error {
	if s := h.History().State; h.Closing() || h.Store() != v.store || s.session != v.before.Session || s.open != v.before.Visible || s.key() != v.before.Key {
		return fmt.Errorf("原操作历史目标已变化")
	}
	return nil
}

func panel(v feature.PanelSummary) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&v)}}
}

// choice changes a condition or the opened record.
type choice struct {
	source
	after State
	opens string // the record, if it opens one
}

func prepareFilter(h Host, args FilterRequest) (feature.Intent[Host], error) {
	from, err := sourceOf(h, args.ProjectionToken)
	if err != nil {
		return nil, err
	}
	if args.Query == nil && args.Scope == nil && args.Result == nil {
		return nil, fmt.Errorf("请提供操作历史条件")
	}
	s := h.History().State
	if args.Query != nil {
		s.query = *args.Query
	}
	if args.Scope != nil {
		s.here = *args.Scope == "repository"
	}
	if args.Result != nil {
		s.result = *args.Result
	}
	return &choice{source: from, after: s}, nil
}

func prepareSelect(h Host, args SelectRequest) (feature.Intent[Host], error) {
	from, err := sourceOf(h, args.ProjectionToken)
	if err != nil {
		return nil, err
	}
	target := args.Target
	if args.Visible != nil && !*args.Visible {
		target = ""
	}
	v := &choice{from, h.History().State.withExpanded(target), target}
	return v, v.kept(h)
}

// kept checks a record that is to be opened. The record of the command itself
// may push it out of a full history.
func (v *choice) kept(h Host) error {
	if _, ok := retained(h, v.opens); !ok && v.opens != "" {
		return fmt.Errorf("操作记录已不再保留")
	}
	return nil
}

func (v *choice) Start(Host) (feature.Start, error) {
	return feature.Start{Target: panel(v.after.PanelSummary())}, nil
}

func (v *choice) Apply(h Host, e *cmdexec.Execution) error {
	if err := v.check(h); err != nil {
		return err
	}
	if err := v.kept(h); err != nil {
		return err
	}
	after := v.after.PanelSummary()
	if v.before.Key == after.Key {
		return nil
	}
	return e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: "operations.view.applied", Before: panel(v.before), After: panel(after)}}, func() cmdkernel.StateToken {
		l := h.History()
		l.State = v.after.withPosition(l.State.position)
		return h.StateToken()
	})
}

// clearing removes all records, also the one of the command itself.
type clearing struct{ source }

func prepareClear(h Host, args ClearRequest) (feature.Intent[Host], error) {
	from, err := sourceOf(h, args.ProjectionToken)
	if err != nil {
		return nil, err
	}
	return &clearing{from}, nil
}

func (v *clearing) after(h Host) feature.PanelSummary {
	return h.History().State.withExpanded("").PanelSummary()
}

func (v *clearing) Start(h Host) (feature.Start, error) {
	return feature.Start{Target: panel(v.after(h))}, nil
}

func (v *clearing) Apply(h Host, e *cmdexec.Execution) error {
	if err := v.check(h); err != nil {
		return err
	}
	l, before := h.History(), v.before
	_, count, _, failure := v.store.Metadata()
	if count == 0 && before.Selected == "" && failure == "" {
		return nil
	}
	before.Count = count
	return e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: "operations.history.cleared", Before: panel(before), After: panel(v.after(h))}}, func() cmdkernel.StateToken {
		v.store.Clear()
		l.State = l.State.withExpanded("")
		l.records, l.store, l.revision = nil, v.store, v.store.Revision()
		return h.StateToken()
	})
}

// diagnosing opens the logs of an operation in place of the history.
type diagnosing struct {
	source
	step *feature.Step
}

func prepareLogs(h Host, args DiagnosticsRequest) (feature.Intent[Host], error) {
	from, err := sourceOf(h, args.ProjectionToken)
	if err != nil {
		return nil, err
	}
	r, ok := retained(h, args.Target)
	if !ok {
		return nil, fmt.Errorf("操作记录已不再保留")
	}
	if !h.Windowed() {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	if args.Task != "" && !hasTask(r, args.Task) {
		return nil, fmt.Errorf("任务不属于此操作记录")
	}
	step, err := h.Diagnostics(r.ID, args.Task)
	if err != nil {
		return nil, err
	}
	return &diagnosing{from, step}, nil
}

func hasTask(r operation.Record, key string) bool {
	for _, t := range r.Tasks {
		if TaskKey(t) == key {
			return true
		}
	}
	return false
}

func (v *diagnosing) Start(Host) (feature.Start, error) { return v.step.Start, nil }

func (v *diagnosing) Apply(h Host, e *cmdexec.Execution) error {
	if err := v.check(h); err != nil {
		return err
	}
	return v.step.Apply(e)
}

func (v *diagnosing) TaskGuard(generation uint64) cmdkernel.Guard {
	return v.step.TaskGuard(generation)
}
