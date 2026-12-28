package detail

import "xggit/internal/gitread"

// Saved contains the applied choices, never a mode or side that is still
// waiting for its content. Field order on disk is kept by the workspace codec.
type Saved struct {
	DetailFocus             bool
	Parent, StashPart       int
	InfoOpen, DetailsHidden bool
}

func Restore(v Saved) State { return State{}.Restored(v) }
func (s State) Restored(v Saved) State {
	s.focused, s.parent, s.part, s.info, s.hidden = v.DetailFocus, v.Parent, v.StashPart, v.InfoOpen, v.DetailsHidden
	return s
}
func (s State) Save() Saved { return Saved{s.focused, s.parent, s.part, s.info, s.hidden} }

type SavedPosition struct{ InfoX, InfoY float32 }
type Scroll struct{ x, y float32 }

func RestorePosition(v SavedPosition) Scroll { return Scroll{v.InfoX, v.InfoY} }
func (s Scroll) Save() SavedPosition         { return SavedPosition{s.x, s.y} }
func (s State) Scroll() Scroll               { return Scroll{s.x, s.y} }
func (s State) Positioned(v Scroll) State    { return s.At(v.x, v.y) }

type SavedPanel struct {
	MessageX, MessageY float32
	Message            bool
	MessageCommit      gitread.Commit
}

func RestorePanel(v SavedPanel) Panel { return Panel{}.Restored(v) }
func (p Panel) Restored(v SavedPanel) Panel {
	p.session++
	p.x, p.y, p.open, p.commit = v.MessageX, v.MessageY, v.Message, copyCommit(v.MessageCommit)
	return p
}
func (p Panel) Save() SavedPanel { return SavedPanel{p.x, p.y, p.open, p.Commit()} }

func (v SavedPosition) WithoutFile() SavedPosition {
	v.InfoX, v.InfoY = 0, 0
	return v
}
