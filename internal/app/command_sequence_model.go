package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

const sequenceHistoryLimit = 10
const sequenceLiveLimit = 4
const sequenceSummaryStepLimit = 320 // <=256 definition invocations +64 leaves -root.

type UISequenceStep struct {
	RequestID string            `json:"requestId,omitempty"`
	ParentID  string            `json:"parentRequestId,omitempty"`
	StepID    string            `json:"stepId"`
	CommandID string            `json:"commandId"`
	Status    string            `json:"status"`
	Revision  uint64            `json:"revision,omitempty"`
	Effect    bool              `json:"effect"`
	Error     *cmdkernel.Error  `json:"error,omitempty"`
	Outputs   map[string]string `json:"outputs,omitempty"`
}
type UISequenceRun struct {
	Mode           string            `json:"mode,omitempty"`
	DetailsOmitted bool              `json:"detailsOmitted,omitempty"`
	RequestID      string            `json:"requestId"`
	DefinitionID   string            `json:"definitionId"`
	Name           string            `json:"name"`
	Revision       uint64            `json:"revision"`
	Status         string            `json:"status"`
	Cause          string            `json:"cause,omitempty"`
	ActionID       string            `json:"actionId,omitempty"`
	Started        time.Time         `json:"started"`
	Finished       time.Time         `json:"finished,omitempty"`
	Historical     bool              `json:"historical"`
	HasEffects     bool              `json:"hasEffects"`
	Completed      int               `json:"completed"`
	Total          int               `json:"total"`
	Error          *cmdkernel.Error  `json:"error,omitempty"`
	Definitions    map[string]uint64 `json:"definitions"`
	Steps          []UISequenceStep  `json:"steps"`
}
type UISequenceState struct {
	Runs []UISequenceRun `json:"runs"`
	Live int             `json:"live"`
}

type sequencePlan struct {
	replay      []undoCommand
	redo        bool
	definitions map[string]*userCommandDefinition
	leaves      int
}

func sequenceDefinitionLeaves(plan *sequencePlan, id string) int {
	n := 0
	for _, step := range plan.definitions[id].Steps {
		if plan.definitions[step.Command] != nil {
			n += sequenceDefinitionLeaves(plan, step.Command)
		} else {
			n++
		}
	}
	return n
}

type sequenceSource struct {
	owner    *session
	page     *page
	epoch    uint64
	executor gitread.Executor
	binding  *gitread.Binding
}
type sequenceFrame struct {
	definition *userCommandDefinition
	execution  *cmdexec.Execution
	anchor     *cmdkernel.Task
	inputs     map[string]json.RawMessage
	results    map[string]UISequenceStep
	index      int
	parentStep int
	effect     bool
}
type commandSequenceRun struct {
	groupIncomplete          bool
	groupOwner               *session
	groupEntries             []string
	view                     UISequenceRun
	plan                     *sequencePlan
	stack                    []*sequenceFrame
	sources                  map[*session]*sequenceSource
	owner                    *session
	page                     *page
	pageInstance             uint64
	pages                    map[*page]uint64
	invocationSource         string
	active                   *cmdexec.Execution
	waitingIndex             int
	queued, driving, stopped bool
}

// sequenceParent marks a command as a step of a running sequence.
type sequenceParent struct{ run *commandSequenceRun }

func sequenceOwnerOf(e *cmdexec.Execution) *commandSequenceRun {
	if v := cmdexec.ValueOf[sequenceParent](e); v != nil {
		return v.run
	}
	return nil
}
func sequenceOf(e *cmdexec.Execution) *commandSequenceRun {
	return cmdexec.ValueOf[commandSequenceRun](e)
}

type sequenceInvocation struct {
	run                *commandSequenceRun
	parent, root, step string
}
type sequenceRuntime struct {
	live    map[string]*commandSequenceRun
	history []UISequenceRun
}

func cloneSequenceRun(v UISequenceRun) UISequenceRun {
	v.Error = cmdkernel.CloneError(v.Error)
	v.Definitions = maps.Clone(v.Definitions)
	v.Steps = slices.Clone(v.Steps)
	for i := range v.Steps {
		v.Steps[i].Error = cmdkernel.CloneError(v.Steps[i].Error)
		v.Steps[i].Outputs = maps.Clone(v.Steps[i].Outputs)
	}
	return v
}
func sequenceStepSupported(id string) bool {
	// These coordinators discover a new execution environment or manage an
	// application lifetime outside the ordinary required-task barrier.
	if strings.HasPrefix(id, "updates.") {
		return false
	}
	switch id {
	case "history.undo", "history.redo", "app.restart", "repo.open", "repo.ssh.open", "catalog.activate", "worktree.activate", "navigation.recent.open", "commands.sequence.cancel":
		return false
	}
	return true
}
func (a *App) freezeSequence(id string) (*sequencePlan, error) {
	entry := a.commands.definitions.entry(id)
	if entry == nil || entry.record == nil || entry.record.Archived || len(entry.issues) > 0 {
		return nil, fmt.Errorf("用户定义不可运行，请先校验已保存定义")
	}
	plan := &sequencePlan{definitions: map[string]*userCommandDefinition{}}
	var walk func(string, int) error
	walk = func(id string, depth int) error {
		if depth > definitionDepth {
			return fmt.Errorf("引用深度超过 8 层")
		}
		if plan.definitions[id] != nil {
			return nil
		}
		e := a.commands.definitions.entry(id)
		if e == nil || e.record == nil || e.record.Archived || len(e.issues) > 0 {
			return fmt.Errorf("引用定义不可用")
		}
		d := cloneUserDefinition(e.record)
		plan.definitions[id] = d
		for _, s := range d.Steps {
			if _, ok := findCommand(s.Command); ok {
				if !sequenceStepSupported(s.Command) {
					return fmt.Errorf("此命令暂不支持组合执行：%s", s.Command)
				}
			} else if err := walk(s.Command, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(id, 1); err != nil {
		return nil, err
	}
	if issues := validateDefinition(plan.definitions[id], plan.definitions); len(issues) > 0 {
		return nil, fmt.Errorf("定义校验失败：%s", issues[0].Message)
	}
	var count func(string)
	count = func(id string) {
		for _, s := range plan.definitions[id].Steps {
			if plan.definitions[s.Command] != nil {
				count(s.Command)
			} else {
				plan.leaves++
			}
		}
	}
	count(id)
	if plan.definitions[id].Undo == "group" {
		if err := reversibleSequencePlan(plan); err != nil {
			return nil, err
		}
	}
	return plan, nil
}
func sequenceInputs(d *userCommandDefinition, raw json.RawMessage) (map[string]json.RawMessage, error) {
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	if len(raw) > 16<<10 {
		return nil, fmt.Errorf("命令参数超过上限")
	}
	if _, err := definitionJSONPositions(string(raw)); err != nil {
		return nil, err
	}
	var values map[string]json.RawMessage
	if json.Unmarshal(raw, &values) != nil || values == nil {
		return nil, fmt.Errorf("命令参数必须是对象")
	}
	allowed := map[string]feature.Parameter{}
	for _, p := range definitionParameters(d.Parameters) {
		allowed[p.Name] = p
		if p.Required && values[p.Name] == nil {
			return nil, fmt.Errorf("缺少参数：%s", p.Name)
		}
	}
	for k, v := range values {
		p, ok := allowed[k]
		if !ok {
			return nil, fmt.Errorf("未知参数：%s", k)
		}
		if err := literalValue(p, v); err != nil {
			return nil, fmt.Errorf("%s：%s", k, err)
		}
	}
	return values, nil
}
func sequenceArguments(frame *sequenceFrame, step definitionStep) (json.RawMessage, error) {
	values := map[string]json.RawMessage{}
	if err := json.Unmarshal(step.Arguments, &values); err != nil {
		return nil, err
	}
	for _, binding := range step.Bindings {
		if binding.Source == "input" {
			if value, ok := frame.inputs[binding.Input]; ok {
				values[binding.Argument] = slices.Clone(value)
			}
		} else {
			result, ok := frame.results[binding.Step]
			if !ok || result.Status != "completed" {
				return nil, fmt.Errorf("前序步骤尚未成功")
			}
			value := result.Outputs[binding.Field]
			raw, _ := sequenceJSON(value)
			values[binding.Argument] = raw
		}
	}
	return sequenceJSON(values)
}
func (a *App) sequenceState() UISequenceState {
	out := UISequenceState{Runs: []UISequenceRun{}}
	for _, v := range a.commands.sequences.history {
		out.Runs = append(out.Runs, cloneSequenceRun(v))
	}
	ids := slices.Sorted(maps.Keys(a.commands.sequences.live))
	for _, id := range ids {
		r := a.commands.sequences.live[id]
		out.Live++
		out.Runs = append(out.Runs, cloneSequenceRun(r.view))
	}
	return out
}
func (a *App) sequenceResult(id string) (UISequenceRun, bool) {
	if run := a.commands.sequences.live[id]; run != nil {
		return cloneSequenceRun(run.view), true
	}
	for _, v := range a.commands.sequences.history {
		if v.RequestID == id {
			return cloneSequenceRun(v), true
		}
	}
	return UISequenceRun{}, false
}
func (a *App) sequenceDisabled(id string) string {
	if a.closing {
		return a.tr("应用正在关闭")
	}
	if len(a.commands.sequences.live) >= sequenceLiveLimit {
		return a.tr("同时运行的组合已达 4 项")
	}
	_, err := a.freezeSequence(id)
	if err != nil {
		return a.definitionIssueText(err.Error())
	}
	return ""
}

func sequenceJSON(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	err := e.Encode(v)
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), err
}
