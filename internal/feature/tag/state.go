// Package tag shows one tag, or one Git object, on a page of its own.
package tag

import (
	"xggit/internal/feature"
	"xggit/internal/pagekind"
	"xggit/internal/pageview"
)

// Target is the object a page shows and the name it was opened by. The object
// stays the target when the tag moves or disappears later.
type Target struct{ Name, Object string }

// State is what a page keeps about the tag it shows. Methods named With and
// MovedTo return a changed copy.
type State struct {
	name    string
	reading pageview.Reading
	moved   uint64
}

// Saved is the part of the reading position kept in the workspace file. The
// application writes the name, which shares a field with other pages.
type Saved struct {
	TagX float32 `json:",omitempty"`
	TagY float32 `json:",omitempty"`
}

func Restore(v Saved) State { return State{reading: pageview.Reading{X: v.TagX, Y: v.TagY}} }

func (s State) Save() Saved { return Saved{TagX: s.reading.X, TagY: s.reading.Y} }

// Name is the reference the page was opened by, or the ID of the object.
func (s State) Name() string { return s.name }

func (s State) WithName(name string) State { s.name = name; return s }

func (s State) Reading() pageview.Reading { return s.reading }

// WithReading records where the user has scrolled to.
func (s State) WithReading(v pageview.Reading) State { s.reading = v; return s }

// MovedTo asks the text to scroll to v.
func (s State) MovedTo(v pageview.Reading) State {
	s.reading = v
	s.moved++
	return s
}

// Moved counts the calls of MovedTo. A position the text reports for an earlier
// count is out of date.
func (s State) Moved() uint64 { return s.moved }

var saved = feature.NewPart("AppPageReading", Restore)

// DocumentTarget combines the tag name with the installed object. Neither
// is inferred from the possibly still loading tag body.
func (s State) DocumentTarget(revision string) Target { return Target{Name: s.name, Object: revision} }

func (s State) PageSummary(kind pagekind.Kind, revision string, c Content, busy bool, active func() string) *Summary {
	if kind != pagekind.Tag {
		return nil
	}
	request := ""
	if busy {
		request = active()
	}
	return Summarize(s.DocumentTarget(revision), c, request)
}
