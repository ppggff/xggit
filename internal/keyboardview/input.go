// Package keyboardview contains detached native input and focus installation values.
package keyboardview

import "slices"

type InputPose struct {
	Key              string
	Anchor, Caret    int
	Focused, Changed bool
}
type InputInstall struct {
	focus          string
	allowWorkspace bool
	positions      []InputPose
}

func NewInputInstall(focus string, allowWorkspace bool, positions []InputPose) InputInstall {
	return InputInstall{focus: focus, allowWorkspace: allowWorkspace, positions: slices.Clone(positions)}
}
func (i InputInstall) Focus() string          { return i.focus }
func (i InputInstall) AllowWorkspace() bool   { return i.allowWorkspace }
func (i InputInstall) Positions() []InputPose { return slices.Clone(i.positions) }
