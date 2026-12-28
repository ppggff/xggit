package body

import (
	"slices"
)

// ReaderContent belongs to one observation. Reuse the current page's
// detached content for the reader list and exactly one matching page.
type ReaderContent struct {
	content *UIContentState
	ready   bool
}

func ObserveReaders(active bool, read func() *UIContentState, list func(*UIContentState) []UIReaderState) (ReaderContent, []UIReaderState) {
	value := ReaderContent{ready: active}
	if active {
		value.content = read()
	}
	return value, list(value.content)
}

func (v ReaderContent) ForPage(current bool, read func() *UIContentState) (*UIContentState, ReaderContent) {
	if current && v.ready {
		return v.content, ReaderContent{}
	}
	return read(), v
}

func FileMode(preview int) string {
	switch preview {
	case 1:
		return "source"
	case 2:
		return "preview"
	}
	return "diff"
}

// The output document has its own token. Excluding it also prevents a
// state query displayed there from changing the revision it reports.
func RevisionReaders(readers []UIReaderState) []UIReaderState {
	output := func(v UIReaderState) bool { return v.Scope == "command-output" }
	if !slices.ContainsFunc(readers, output) {
		return readers
	}
	return slices.DeleteFunc(slices.Clone(readers), output)
}
