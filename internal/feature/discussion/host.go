package discussion

import (
	"iter"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/repocatalog"
)

// Host supplies current sources during synchronous preparation. Only Coordinate
// retains the original page identity across a background verification.
type Host interface {
	feature.Host
	Resources() Environment
	Page(command string, r collaboration.Request) (Page, error)
	Editors(space string) iter.Seq[Editor]
	Lookup(command string, r collaboration.Request) Observation
	FindHits(List) Matches
	Panel(target string) PanelReading
	Handoff(active bool) error
	Coordinate(Plan) (feature.Intent[Host], error)
}

type Environment struct {
	Store                         *collaboration.Store
	Catalog                       *repocatalog.Store
	Failure, Destination          string
	Actor                         *collaboration.Actor
	StatusAllowed, CLIPublication bool
	CLISourceRef, CLICompositeKey string
	Local                         Local
}

// Page holds read-only inputs from the target's workspace and file viewers.
// None of the iterators, references or displayed content survive admission.
type Page struct {
	ID, Space, Location, Commit string
	Kind                        pagekind.Kind
	Notes                       State
	Content                     Content
	Refs                        []gitread.Ref
	Commits                     iter.Seq2[int, gitread.Commit]
	FindSerial                  uint64
	Mark                        *collaboration.TodoItem
}

type Editor struct {
	Page, Editing              string
	SameSource, Target, Active bool
	Input                      *Input
}
type Input struct {
	Request                          collaboration.Request
	Editing, BeforeBody, BeforeTitle string
	Composing, Queued                bool
}

func (input Input) Unfinished() bool {
	return input.Composing || input.Queued || input.Request.Title != input.BeforeTitle || input.Request.Body != input.BeforeBody
}

// PanelReading binds scroll events and deletion confirmations to what the
// user can currently see, including revalidated working-tree comments.
type PanelReading struct {
	Anchor collaboration.Anchor
	Line   bool
	Status string
}
