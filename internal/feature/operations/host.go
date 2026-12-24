package operations

import (
	"xggit/internal/feature"
	"xggit/internal/operation"
)

// Host is what the window needs from the application.
type Host interface {
	feature.Host
	History() *Engine
	// Store keeps the records, which the application writes for every command.
	Store() *operation.Store
	Repository() string // the location of the one in front, or ""
	Windowed() bool     // there is a window to show the logs in
	// Diagnostics opens the logs of an operation, or of one of its tasks.
	Diagnostics(operation, task string) (*feature.Step, error)
}
