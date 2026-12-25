package export

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

// Host is what exports need from the application.
type Host interface {
	feature.Host
	Exports() *Engine
	// Choosing reports whether another dialog asks for a file or folder.
	Choosing() bool
	// Source describes the page that a command names.
	Source() Source
	// Bind gives the source that the repository at a location is read from.
	Bind(location string) (*gitread.Binding, error)
	// Ask prepares the dialog that asks where to save a file of this name. It
	// is shown by calling what Ask returns, in the background; "" is nowhere.
	Ask(name string) func() (string, error)
	// Worker starts work of a command in one slot.
	Worker(*cmdexec.Execution, *cmdexec.Slot) func(feature.Work)
	// Retry takes away the failure that the window shows.
	Retry()
	// Tell lets the user know where a file is.
	Tell(path string)
}

// Source is a page, as it is when a command is prepared.
type Source struct {
	Window     bool // there is one that can show a dialog
	Restoring  bool // the page is not what it was yet
	Reading    bool // its list is being read
	Owner      cmdkernel.Owner
	Kind       string
	Location   string // of its repository
	Repository string // the path of it
	// At most one of these is there.
	Document *Document
	Matches  *Matches
	History  *History
}

// Document is a Diff or Patch that has been read.
type Document struct {
	Kind, Name, Revision string
	Text                 []byte
}

// Matches are the results of a code search.
type Matches struct {
	Token, SelectionToken string
	Revision, Text        string
	Regexp                bool
	Rows                  func(selected bool) []gitread.Match // copies
}

// History is a list of commits. When it has an Index, that knows all of them
// and Rows only those that have been read.
type History struct {
	Token, SelectionToken string
	Repo                  *gitread.Repo
	Query                 gitread.Query
	Index                 *gitread.HistoryIndex
	Rows                  func(selected bool) []gitread.Commit // copies
}
