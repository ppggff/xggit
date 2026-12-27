package sequence

// Replay identifies a group action before its individual steps are built.
type Replay uint8

const (
	NoReplay Replay = iota
	Undo
	Redo
)

func (r Replay) Label() string {
	switch r {
	case Undo:
		return "撤销"
	case Redo:
		return "重做"
	}
	return ""
}
