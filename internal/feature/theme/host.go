// Package theme is the editor of the user's own themes, and the commands that
// choose, save, import and export them.
package theme

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/themeedit"
)

// Host is what the editor needs from the application.
type Host interface {
	feature.Host
	Themes() *Engine
	Settings() Settings
	Files() Files
	// Translate gives a text in another language than that of the interface.
	Translate(language, key string) string
	// Reading is how far the window has scrolled, which it knows better than
	// the state while it is drawn.
	Reading(Reading) Reading
	// Repaint is called after the palette in use may have changed.
	Repaint()
	// Answer writes to the receipt of a running command.
	Answer(*cmdexec.Execution) feature.Answer
	// Worker starts work of a command in one slot.
	Worker(*cmdexec.Execution, *cmdexec.Slot) func(feature.Work)
}

// Settings keep the chosen theme and the user's own ones.
type Settings interface {
	Applied() string
	Own() map[string]themeedit.Definition
	// System is the built-in theme for the appearance of the system.
	System() string
	// Key changes with every setting.
	Key() string
	// Save writes the choice and the user's themes.
	Save(chosen string, own map[string]themeedit.Definition) (install func(), err error)
	// Verifying reports whether settings are being checked, which has to end
	// before their window can give way to the editor.
	Verifying() bool
	// Form is the settings window, which the editor covers and returns to.
	Form() Form
	// FormKey is the key of the form if it chose another theme.
	FormKey(theme string) string
	// Show opens or closes the window with a theme chosen in its form.
	Show(form Form)
}

// Form is the window of the settings.
type Form struct {
	Open    bool
	Session uint64 // a new one each time it opens or closes
	Theme   string // chosen in the form
}

// Files are the dialogs that ask for a file, and the work that uses it.
type Files interface {
	// Slot is where a file is chosen and read. Dialogs that choose something
	// share it, so that there is one at a time.
	Slot() *cmdexec.Slot
	// Exporting reports whether a dialog asks where to write a file.
	Exporting() bool
	// Windowed reports whether a dialog can be shown.
	Windowed() bool
	// Choose asks for a theme file. It runs in the background, and gives "" when
	// none was chosen.
	Choose() func() (string, error)
}
