// Package detail owns the selected parent, stash components, commit
// information and the independent full-message panel.
package detail

import (
	"maps"
	"slices"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// State holds what has been installed. Pending choices remain separate until
// their reads match the target on which the command started.
type State struct {
	parent, part          int
	parts                 []gitread.Comparison
	focused, hidden, info bool
	x, y                  float32
	notice                string
	counts                map[string]int
}

func (s State) Parent() int                 { return s.parent }
func (s State) Part() int                   { return s.part }
func (s State) Parts() []gitread.Comparison { return slices.Clone(s.parts) }
func (s State) Focused() bool               { return s.focused }
func (s State) Hidden() bool                { return s.hidden }
func (s State) Info() bool                  { return s.info }
func (s State) X() float32                  { return s.x }
func (s State) Y() float32                  { return s.y }
func (s State) Notice() string              { return s.notice }
func (s State) Counts() map[string]int      { return maps.Clone(s.counts) }

func (s State) WithParent(i int) State                     { s.parent = i; return s }
func (s State) WithPart(i int) State                       { s.part = i; return s }
func (s State) WithParts(parts []gitread.Comparison) State { s.parts = slices.Clone(parts); return s }
func (s State) WithFocused(v bool) State                   { s.focused = v; return s }
func (s State) WithHidden(v bool) State                    { s.hidden = v; return s }
func (s State) WithInfo(v bool) State                      { s.info = v; return s }
func (s State) At(x, y float32) State                      { s.x, s.y = x, y; return s }
func (s State) WithNotice(text string) State               { s.notice = text; return s }
func (s State) WithCounts(v map[string]int) State          { s.counts = maps.Clone(v); return s }

// Panel is the independent, application-owned window over a commit.
// It survives closing the originating page.
type Panel struct {
	open    bool
	commit  gitread.Commit
	session uint64
	x, y    float32
}

func (p Panel) Open() bool                        { return p.open }
func (p Panel) Commit() gitread.Commit            { return copyCommit(p.commit) }
func (p Panel) Session() uint64                   { return p.session }
func (p Panel) X() float32                        { return p.x }
func (p Panel) Y() float32                        { return p.y }
func (p Panel) WithOpen(v bool) Panel             { p.open = v; return p }
func (p Panel) WithCommit(v gitread.Commit) Panel { p.commit = copyCommit(v); return p }
func (p Panel) WithSession(v uint64) Panel        { p.session = v; return p }
func (p Panel) At(x, y float32) Panel             { p.x, p.y = x, y; return p }

func copyCommit(v gitread.Commit) gitread.Commit {
	v.Parents = slices.Clone(v.Parents)
	return v
}

type Summary struct {
	Open   bool   `json:"open"`
	Commit string `json:"commit"`
	Key    string `json:"key"`
}

func (p Panel) Summary() Summary {
	v := Summary{Open: p.open, Commit: p.commit.OID}
	if v.Commit != "" {
		v.Key = cmdkernel.Key(p.commit)
	}
	return v
}

// Shown retains the details in the previous frame, not the current page layout
// or the working tree's counters. Commits and paths belong to the page target.
func (s State) Shown() State { s.focused = false; s.counts = nil; return s }
