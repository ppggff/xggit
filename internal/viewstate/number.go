// Package viewstate contains detached scalar values shared by state owners and
// UI components. It provides no storage, execution or writable owner handles.
package viewstate

type NumberDraft struct {
	Valid       bool
	Draft       string
	Initialized bool
}

// InputReading belongs to the native editor, independently of business intent.
// RestoreNext is a one-time snapshot installation flag, never persisted.
type InputReading struct {
	Anchor, Caret int
	Focused       bool
	RestoreNext   bool `json:"-"`
}

// Embedded scalar fields preserve the current workspace Numbers JSON shape.
type NumberInput struct {
	NumberDraft
	InputReading
}
