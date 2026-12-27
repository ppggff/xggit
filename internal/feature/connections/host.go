package connections

import (
	"context"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// Host is what connections need from the application.
type Host interface {
	feature.Host
	Connections() *Engine
	Settings() Settings
	Catalog() Catalog
	Windowed() bool // work that outlives its command can bring back a result
	// Bind gives the source that a command reads with an executor.
	Bind(gitread.Executor) (*gitread.Binding, error)
	Browser() func(url string) error // nil when there is none
	CommandWork() feature.CommandWork
	// Background starts work that belongs to no command.
	Background(name string, slot *cmdexec.Slot, work func(context.Context) (func(), error))
}

// Settings are the application settings, as far as they are about running Git.
type Settings interface {
	// Pending verifies the draft and freezes a save of that specific form.
	// The change can only be published by the existing verification intent.
	Pending() (Change, error)
	// Git is the program in use, as configured; "" is the one in PATH.
	Git() string
	// Key changes with every setting in use.
	Key() string
	Form() SettingsForm
	// SaveGit writes the settings with another program.
	SaveGit(executable string) (Written, error)
	// Servers are the SSH servers that have opened a repository, by ID.
	Servers() map[string]gitread.SSHConfig
	SaveServers(map[string]gitread.SSHConfig) (install func(), err error)
}

// SettingsForm is the window in which the settings are edited.
type SettingsForm struct {
	Open    bool
	Session uint64
	Key     string // changes with everything typed
	Git     string // the program, as typed
}

// Closed advances the window lifetime while keeping the submitted key in
// the receipt. Installing a closed window never resubmits the form.
func (f SettingsForm) Closed() SettingsForm {
	f.Open = false
	f.Session++
	return f
}

// Written are settings that have been saved and wait to be put to use.
type Written struct {
	Key     string // of the settings
	Install func() // puts them to use; it cannot fail
	Settled func() // runs once they are in use, or is nil
}

// Catalog is the repository catalog, which keeps the shared profiles, and the
// window that edits it.
type Catalog interface {
	Store() *repocatalog.Store // nil when there is none
	// Unavailable is why the catalog cannot change now, or "".
	Unavailable() string
	// Slot is where profiles are verified. The catalog does so one at a time,
	// together with its own sources.
	Slot() *cmdexec.Slot
	// Token identifies what the window shows.
	Token() string
	Editing(kind, target string) Editing
	// Verifying tells whether a command from the window has taken the slot, so
	// that closing the window ends it.
	Verifying(fromWindow bool)
	// SyncGit writes the program in use into the catalog.
	SyncGit(executable string) (before, after repocatalog.Catalog, err error)
	// Settle is what the window does once a profile has been saved or removed.
	Settle(Settlement) ([]cmdkernel.Effect, func())
}

// Editing is how the management window stands to one profile.
type Editing struct {
	Open  bool   // the window is open
	Shown bool   // and shows this profile
	Key   string // changes with the window, its selection and the draft of the profile
}

// Settlement is a profile that has been saved or removed.
type Settlement struct {
	Kind, Target string // as the command named it
	Saved        string // its ID, unless it was removed
	Owned        bool   // its draft is the one the command has used up
}
