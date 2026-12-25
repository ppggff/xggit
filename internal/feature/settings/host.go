// Package settings is the window that edits the settings of the application,
// and the commands that change a few of them at once.
package settings

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/preferences"
)

// Host is what the settings need from the application.
type Host interface {
	feature.Host
	Settings() *Engine
	Store() Store
	// Themes are the IDs of the themes that can be chosen.
	Themes() []string
	// Git verifies the program that the form names.
	Git() Git
	// Reading is how far the window has scrolled, which it knows better than
	// the state while it is drawn.
	Reading(Reading) Reading
	// Answer writes to the receipt of a running command.
	Answer(*cmdexec.Execution) feature.Answer
}

// Store keeps the settings that are in use.
type Store interface {
	Values() preferences.Values
	// Key changes with everything that is stored along with the settings.
	Key() string
	Save(preferences.Values) (install func(), err error)
}

// Git is where a program is tried before the settings name it.
type Git interface {
	// Verifying reports whether settings wait for the program to answer.
	Verifying() bool
	// Forget drops what was found out about the program in the form.
	Forget()
}
