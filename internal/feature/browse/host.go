package browse

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// Host is what the browser needs from the application.
type Host interface {
	feature.Host
	Browser() *Engine
	Repositories() Repositories
	// Slot is where folders are read. Dialogs that choose something share it, so
	// that there is one at a time.
	Slot() *cmdexec.Slot
	Settings() Settings
	Catalog() Catalog
	// Bind gives the source that folders are read from.
	Bind(gitread.Executor) (*gitread.Binding, error)
	CommandWork() feature.CommandWork
}

// Settings keep what the browser remembers between runs.
type Settings interface {
	// Servers have opened a repository before, in a fixed order.
	Servers() []gitread.SSHConfig
	Visits() []Visit
	SaveVisits([]Visit) (install func(), err error)
}

// Visit is a folder that has been shown. Its fields are part of the settings
// file.
type Visit struct {
	Source string // "local", or the ID of the server
	Path   string
}

// Catalog is the window that edits the repository catalog. It lets the user
// choose the folder of a repository here.
type Catalog interface {
	Connections() map[string]repocatalog.ConnectionProfile
	// Draft is the repository that the window edits, or false when it can take
	// no folder now.
	Draft() (Draft, bool)
	// Resolve gives the name under which the window keeps a draft.
	Resolve(repository string) string
	// Location is where the draft says that its repository is.
	Location(Draft) Location
	// Fill prepares to write a folder into the draft.
	Fill(Draft, Choice) (Filling, error)
}

// Draft identifies a repository that is being edited and what is typed about it.
type Draft struct {
	Key    string
	Window string // changes with everything the window shows
	Token  string // changes with the draft
}

// Location is where the repository of a draft is, as typed.
type Location struct {
	Remote     bool
	Connection string // the shared profile, or ""
	Address    connectionform.Address
}

// Choice is a folder that the user has chosen.
type Choice struct {
	Path       string
	Connection string            // the shared profile of the server, or ""
	Server     gitread.SSHConfig // without a host for this computer
}

// Filling is a change of the draft that is ready to be made.
type Filling struct {
	Target  cmdkernel.Target
	Effects []cmdkernel.Effect // none when the draft already says so
	Install func()
}

// Repositories shares the chooser with other dialogs. The host coordinates
// the catalog, file exports and opening tasks under the caller's execution.
type Repositories interface {
	Archived(path string) bool
	Exporting() bool
	Opening() bool
	Discover(Discovery) (feature.Intent[Host], error)
}
