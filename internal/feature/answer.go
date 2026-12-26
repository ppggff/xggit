package feature

import (
	"context"
	"slices"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// Answer writes what a command has done into its receipt and result. The
// application hands one out for a running command, and one for each result that
// its work brings back.
type Answer interface {
	// Request identifies the command.
	Request() string
	// Live reports whether the command can still publish.
	Live() bool
	// Commit records the effects and runs apply, or refuses both when the
	// command has lost its target.
	Commit(effects []cmdkernel.Effect, apply func()) error
	Report(data any)
	Fail(code, message string)
	// FailContent also marks the work itself as one whose content is missing.
	FailContent(code, message string)
	// FailWork also marks the work itself as failed, after it has returned: what
	// it found could not be used.
	FailWork(code, message string)
	// Cancel ends the command because what it was for has gone.
	Cancel(code, message string)
}

// Work is what a command does in the background, in a slot of its feature.
type Work struct {
	Name string // in the logs
	// Settles keeps the result of work that was canceled, because what it did
	// cannot be taken back.
	Settles bool
	Binding *gitread.Binding // what it runs Git with, if it does
	// Location is what it reads, in the logs. It is the server of the Binding
	// unless it is set.
	Location string
	Do       func(context.Context) (publish func(Answer), err error)
}

// TaskSummary names a task in receipts.
type TaskSummary struct {
	Name        string `json:"name"`
	Owner       string `json:"owner,omitempty"`
	Generation  uint64 `json:"generation"`
	ExecutionID string `json:"executionId,omitempty"`
	Requested   bool   `json:"cancelRequested"`
}

var (
	TasksFact = cmdkernel.NewFactWith(110, "jobs", slices.Clone[[]TaskSummary], slices.Equal[[]TaskSummary])
	TaskFact  = cmdkernel.NewFact[TaskSummary](370, "task")
)

// Applied content identity/counts only. Never retain code, matches or errors in
// the result cache, nor treat a ready model as a persistence/Undo payload.
type BodySummary struct {
	SourceRevision string `json:"sourceRevision,omitempty"`
	SourcePath     string `json:"sourcePath,omitempty"`
	Kind           string `json:"kind"`
	Status         string `json:"status"`
	Revision       string `json:"revision,omitempty"`
	Path           string `json:"path,omitempty"`
	Count          int    `json:"count,omitempty"`
	Bytes          int    `json:"bytes,omitempty"`
}

var BodyFact = cmdkernel.NewFact[BodySummary](340, "body")
