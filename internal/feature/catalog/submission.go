package catalog

import (
	"slices"

	"xggit/internal/cmdkernel"
)

// Showing remembers the window as a command found it.
type Showing struct {
	open  bool
	epoch uint64
}

func (c *Engine) Showing() Showing { return Showing{c.State.window.Open, c.State.epoch} }

// Untouched reports whether an open window has not changed since.
func (c *Engine) Untouched(s Showing) bool { return s.open && c.Showing() == s }

// submission is a source that a command saves, with what the window showed about
// it.
type submission struct {
	source, key string // the key identifies what was submitted
	fromWindow  bool
	owned       bool // the command saves the draft, so it uses it up
}

// submitting watches the draft of a source while a command saves the source.
// The command uses the draft up if it is on screen and is what the command saves.
func (c *Engine) submitting(source string, saves *Draft) submission {
	w := c.State.window
	s := submission{source: source, key: c.draftKey(source), fromWindow: w.Open}
	if d, ok := c.State.drafts[source]; ok && saves != nil {
		s.owned = w.ShowsRepositories() && c.source(w.Selected) == source && d.same(*saves)
	}
	return s
}

// draftKey changes with the window, its selection and the draft of a source.
func (c *Engine) draftKey(source string) string {
	d, exists := c.State.drafts[source]
	return cmdkernel.Key(struct {
		Open              bool
		Section, Selected string
		Exists            bool
		Draft             Draft
	}{c.State.window.Open, c.State.window.Section, c.State.window.Selected, exists, d})
}

func (s submission) unchanged(c *Engine) bool { return c.draftKey(s.source) == s.key }

// holds reports whether the window that submitted still shows the same.
func (c *Engine) holds(s submission) bool { return !s.fromWindow || s.unchanged(c) }

// Settled is what the window comes to once a command has saved something.
type Settled struct {
	next    content
	renames []Rename
	effects []cmdkernel.Effect // empty when the window stays as it is
}

func (c *Engine) settled(next content, renames ...Rename) Settled {
	before, after := c.State.summary(), next.summary()
	if before.Key == after.Key {
		return Settled{next: c.State.content}
	}
	next.epoch++
	after.Session = next.epoch
	return Settled{next, renames, []cmdkernel.Effect{{Kind: "catalog.panel.changed", Before: target(before), After: target(after)}}}
}

// afterSave drops the draft that a command has saved. For a new repository it goes
// on with the source that was added.
func (c *Engine) afterSave(s submission, source string) Settled {
	if !s.owned || !s.unchanged(c) {
		return Settled{next: c.State.content}
	}
	next := c.State.withoutDraft(s.source)
	if s.source != NewEntry {
		return c.settled(next)
	}
	next.window.Selected = source
	return c.settled(next, renameDraft(NewEntry, source))
}

// afterMove does the same after an entry has come to use another source, which the
// window then shows if it showed the entry.
func (c *Engine) afterMove(s submission, entry, source string) Settled {
	next := c.State.content
	if !s.unchanged(c) {
		return Settled{next: next}
	}
	_, drafted := next.drafts[s.source]
	switch {
	case s.owned:
		next = next.withoutDraft(s.source)
		next.window.Selected = source
		if _, taken := next.drafts[source]; source != s.source && !taken {
			return c.settled(next, renameDraft(s.source, source))
		}
	case !drafted && (next.window.Selected == "" || next.window.Selected == s.source || next.window.Selected == entry):
		next.window.Selected = source
	}
	return c.settled(next)
}

func (v Settled) Effects() []cmdkernel.Effect { return cmdkernel.CloneEffects(v.effects) }

// Save puts the result into a workspace that is saved before it is installed,
// and returns the inputs that change their names.
func (v Settled) Save(w *SavedWindow) []Rename {
	// A source change writes the live drafts directly. An untouched window
	// has no map, while consuming its last draft leaves an empty map.
	w.Window, w.Drafts = v.next.window, nil
	if v.next.drafts != nil {
		w.Drafts = pointers(v.next.drafts)
	}
	return slices.Clone(v.renames)
}

// Install shows the result, within the commit of a command.
func (v Settled) Install(h Host) {
	v.install(h.Catalog())
	h.Rename(slices.Clone(v.renames))
}

// install also starts the inputs again: what they were about has been used up.
func (v Settled) install(c *Engine) {
	if len(v.effects) > 0 {
		c.State.content = v.next
		c.State.session++
	}
}
