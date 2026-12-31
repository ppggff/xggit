package sequence

import (
	"encoding/json"
	"fmt"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
)

// Coordinator operates the real tasks on the application thread. The
// driver owns only request identities, argument bindings and results.
type Coordinator interface {
	Closing() bool
	OpenFrame(cmdexec.Result, Invocation) (string, error)
	Observe() Observation
	Invoke(Leaf) cmdexec.Result
	Await(request string) (found, pending bool)
	Result() (cmdexec.Result, Published, bool)
	CancelChild(cause, message string) cmdexec.Result
	Committed(cmdkernel.StateToken)
	CloseFrame(FrameResult)
	Post(func())
	Complete(Completion)
}

type FrameResult struct {
	RequestID, Status, TaskStatus string
	Reason                        *cmdkernel.Error
	Summary                       Run
}

type Observation struct {
	Version   int
	RequestID string
	Token     cmdkernel.StateToken
	Origin    cmdexec.Context
}
type Invocation struct {
	Label, Prefix, Source string
	Arguments             json.RawMessage
	Revision              uint64
}
type Leaf struct {
	Sources                   map[string]Origin
	Command, Parent, Root, ID string
	Index                     int
	Arguments                 json.RawMessage
}
type Completion struct {
	RequestID, DefinitionID, Name string
	Revision                      uint64
	Seal                          bool
}

type frame struct {
	origins, inputOrigins map[string]Origin
	definition            *commandschema.Definition
	requestID, actionID   string
	inputs                map[string]json.RawMessage
	results               map[string]Step
	index                 int
	parentStep            int
	effect                bool
}

// Driver is transient, owned by one root invocation. It tracks actual task
// barriers and parent frames separately from the detached public Run.
type Driver struct {
	view                     Run
	plan                     *Plan
	replay                   Replay
	stack                    []*frame
	waitingIndex             int
	queued, driving, stopped bool
	source                   string
}

func (p Prepared) NewDriver(id, source string, closing bool, live int) (*Driver, error) {
	if closing || live >= LiveLimit {
		return nil, fmt.Errorf("组合执行当前不可用")
	}
	d := p.root
	v := Run{RequestID: id, DefinitionID: d.ID, Name: d.Name, Revision: d.Revision, Status: "accepted", Started: time.Now(), Total: p.plan.Count(), Definitions: p.plan.Revisions(), Steps: []Step{}}
	switch p.replay {
	case Undo:
		v.Mode = "undo"
	case Redo:
		v.Mode = "redo"
	}
	return &Driver{view: v, plan: p.plan, replay: p.replay, source: source, waitingIndex: -1}, nil
}

func (r *Driver) Start(h Coordinator, p Prepared, result cmdexec.Result) error {
	if r.stopped || len(r.stack) != 0 || r.plan == nil || r.plan != p.plan || result.RequestID != r.view.RequestID {
		return fmt.Errorf("组合执行当前不可用")
	}
	f, err := r.newFrame(h, p.root, p.inputs, result, -1)
	if err != nil {
		return err
	}
	r.stack = append(r.stack, f)
	r.view.ActionID = f.actionID
	return nil
}
func (r *Driver) newFrame(h Coordinator, d *commandschema.Definition, inputs map[string]json.RawMessage, result cmdexec.Result, parentStep int) (*frame, error) {
	raw, _ := JSON(inputs)
	source := "composite"
	if parentStep < 0 {
		source = r.source
	}
	action, err := h.OpenFrame(result, Invocation{Label: d.Name, Prefix: r.replay.Label(), Source: source, Arguments: raw, Revision: d.Revision})
	if err != nil {
		return nil, err
	}
	return &frame{definition: d, requestID: result.RequestID, actionID: action, inputs: inputs, results: map[string]Step{}, parentStep: parentStep}, nil
}

func (r *Driver) Snapshot() Run { return Clone(r.view) }
func (r *Driver) Released() bool {
	return r.stopped && r.plan == nil && r.stack == nil && r.waitingIndex < 0
}
func (r *Driver) Stopped() bool { return r.stopped }

func ReportLive[T any](s State, live map[string]T, driver func(T) *Driver) Summary {
	return Report(s, live, func(value T) Run { return driver(value).view })
}
func (s State) WithFinished(r *Driver) State { return s.WithCompleted(r.view) }

// Capture runs at publication time, which can precede the return of a
// synchronous leaf or follow a later asynchronous read.
func (r *Driver) Capture(h Coordinator, receipt cmdkernel.Receipt, request cmdexec.Result) bool {
	if r.stopped {
		return false
	}
	if hasEffects(r.replay != NoReplay, cmdexec.Result{Receipts: []cmdkernel.Receipt{receipt}}) {
		markStepEffect(&r.view, request)
		for _, f := range r.stack {
			f.effect = true
		}
		h.Committed(receipt.CommittedToken)
	}
	return true
}
