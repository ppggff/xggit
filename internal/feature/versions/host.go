package versions

import (
	"context"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/navigationview"
)

// Host is what the window needs from the application.
type Host interface {
	feature.Host
	Versions() *Engine
	// Front is the repository that the user sees, and Repository one that is
	// open, by its ID.
	Front() (Repository, bool)
	Repository(id uint64) (Repository, bool)
	// Reading is where the list of a scene is, if it has been drawn.
	Reading(scene string) (navigationview.Reading, bool)
	// Selection identifies the repository and the page that have been chosen. It
	// changes even when the same ones are chosen again later.
	Selection() string
	// HasWindow reports whether work can come back to one.
	HasWindow() bool
	// Uncover closes the palettes that would cover the window.
	Uncover(*cmdexec.Execution)
	// Answer writes to the receipt of a running command.
	Answer(*cmdexec.Execution) feature.Answer
	// Worker starts work of a command in one slot.
	Worker(*cmdexec.Execution, *cmdexec.Slot) func(feature.Work)
}

// Repository is one that is open in the application, as it is now.
type Repository interface {
	ID() uint64 // of this opening; never 0
	Front() bool
	Available() bool
	Source() Source
	// Is reports whether a command means it by this name.
	Is(name string) bool
	Name() string
	Shown() string          // the version that its page shows
	Guard() cmdkernel.Guard // of its page
	Slot() *cmdexec.Slot    // where its files are read
	// Configuration identifies how its Git runs.
	Configuration() string
	Reader() (Reader, error)
	// OpenFile binds the chosen path to the existing page reading lifecycle.
	OpenFile(OpenRequest, *Choice) (feature.Intent[Host], error)
}

// Reader lists the files of a repository.
type Reader struct {
	Binding  *gitread.Binding
	Location string // in the logs
	Files    func(ctx context.Context, revision string) (commit string, files []gitread.File, err error)
}
