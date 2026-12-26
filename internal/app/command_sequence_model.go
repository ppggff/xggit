// Cross-feature coordination. Join frozen definitions to the live task and page owners.
package app

import (
	"encoding/json"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/sequence"
	"xggit/internal/gitread"
)

type UISequenceStep = sequence.Step
type UISequenceRun = sequence.Run
type UISequenceState = sequence.Summary

// Only an inverse execution captures live undo payloads.
type sequencePlan struct {
	*sequence.Plan
	replay []undoCommand
	redo   bool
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
	history sequence.State
}

func (a *App) freezeSequence(id string) (*sequencePlan, error) {
	plan, err := sequence.Freeze(id, commandSchemas(), a.commands.definitions.Ready, undoCapacity)
	if err != nil {
		return nil, err
	}
	return &sequencePlan{Plan: plan}, nil
}
func (a *App) sequenceState() UISequenceState {
	r := &a.commands.sequences
	return sequence.Report(r.history, r.live, func(run *commandSequenceRun) sequence.Run { return run.view })
}
func (a *App) sequenceResult(id string) (UISequenceRun, bool) {
	if run := a.commands.sequences.live[id]; run != nil {
		return sequence.Clone(run.view), true
	}
	return a.commands.sequences.history.Result(id)
}
func (a *App) snapshotSequences() []UISequenceRun { return a.sequenceState().Save() }
func (a *App) restoreSequences(saved []UISequenceRun) {
	a.commands.sequences = sequenceRuntime{live: map[string]*commandSequenceRun{}, history: sequence.Restore(saved, a.tr)}
}
func (a *App) sequenceDisabled(id string) string {
	if a.closing {
		return a.tr("应用正在关闭")
	}
	if len(a.commands.sequences.live) >= sequence.LiveLimit {
		return a.tr("同时运行的组合已达 4 项")
	}
	_, err := a.freezeSequence(id)
	if err != nil {
		return a.definitionIssueText(err.Error())
	}
	return ""
}
