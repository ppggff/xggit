package app

// Cross-feature coordination. Join frozen definitions to the live task and page owners.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/sequence"
)

type UISequenceStep = sequence.Step
type UISequenceRun = sequence.Run
type UISequenceState = sequence.Summary

// Undo payloads and executable bindings remain owned by this application.
type sequencePlan struct {
	prepared sequence.Prepared
	replay   []undoCommand
	redo     bool
}
type sequenceSource struct {
	owner  *session
	page   *page
	epoch  uint64
	source cmdexec.BoundSource
}

type sequenceBarrier struct {
	execution *cmdexec.Execution
	anchor    *cmdkernel.Task
}
type commandSequenceRun struct {
	exports         feature.Exports
	report          reportTarget
	barriers        []sequenceBarrier
	active          *cmdexec.Execution
	driver          *sequence.Driver
	groupIncomplete bool
	groupOwner      *session
	groupEntries    []string
	inverse         []undoCommand
	redo            bool
	sources         map[*session]*sequenceSource
	owner           *session
	page            *page
	pages           map[*page]uint64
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

func (a *App) sequenceAdmission() sequence.Admission {
	return sequence.Admission{Closing: a.closing, Live: len(a.sequences.live), Capacity: undoCapacity, Registry: commandSchemas, Lookup: a.commandBook.Ready, Problem: a.commandBook.Problem}
}
func (a *App) sequenceState() UISequenceState {
	r := &a.sequences
	return sequence.ReportLive(r.history, r.live, func(run *commandSequenceRun) *sequence.Driver { return run.driver })
}
func (a *App) sequenceResult(id string) (UISequenceRun, bool) {
	if run := a.sequences.live[id]; run != nil {
		return run.driver.Snapshot(), true
	}
	return a.sequences.history.Result(id)
}
func (a *App) snapshotSequences() []UISequenceRun { return a.sequenceState().Save() }
func (a *App) restoreSequences(saved []UISequenceRun) {
	a.sequences = sequenceRuntime{live: map[string]*commandSequenceRun{}, history: sequence.Restore(saved, a.tr)}
}
func (a *App) sequenceDisabled(id string) string {
	return a.sequenceAdmission().Disabled(id, a.tr, func(s string) string { return a.commandWindow().IssueText(s) })
}
