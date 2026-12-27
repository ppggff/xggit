package restart

import (
	"context"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/selfupdate"
)

// Host is what restarting needs from the application.
type Host interface {
	feature.Host
	Restarts() *Controller
	Environment() Environment
	// Task is the command, which goes on after its request.
	Task(*cmdexec.Execution) Task
	// EndUndos asks every running undo to stop, and returns how many there were.
	EndUndos() int
	// Checkpoint saves the workspace for the process that brings the token.
	Checkpoint(token string) error
	SaveSettings() error
	// Post runs a function on the goroutine that owns the application.
	Post(func())
}

// Environment is what the application is doing, as far as a restart depends on
// it.
type Environment struct {
	Window      bool   // there is a window to restart from
	StateDir    string // of this run, as an absolute path
	Workspace   any    // identity of the open workspace, or nil when it cannot be saved
	ResumeToken string // of the last checkpoint
	Update      Update
}

// Update is the installation that a restart may complete.
type Update struct {
	Manager     *selfupdate.Manager
	Transaction selfupdate.Transaction
	Armed       bool // the update is installed when this process quits
	Installing  bool
	Confirming  bool
}

// Task is the command of a restart. It goes on until the application has quit.
type Task interface {
	feature.Publication
	// Begin lists the task that the receipts belong to.
	Begin(lane string, generation uint64, location string) error
	// Running reports a command that has not ended.
	Running() bool
	Context() context.Context
	// Finish ends the command, with an error and its code if it failed.
	Finish(code string, err error)
	// Close leaves the state of the application after the restart in the result.
	Close()
}

// lane is the guard of the only restart in a run.
func lane(run string) string { return "restart:" + run }
