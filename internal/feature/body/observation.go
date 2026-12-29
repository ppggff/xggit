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

// Observed returns a detached side from this observation only. An
// artifact or any missing side still needs its own mounted reading.
func (content *UIContentState) Observed(scope, source, target, identity string) (UIReaderState, bool) {
	if content == nil {
		return UIReaderState{}, false
	}
	for _, side := range content.Sides {
		if side.Target != target {
			continue
		}
		value := UIReaderState{Scope: scope, Source: source, Side: side.Target, Token: identity, LineCount: side.LineCount, Cursor: side.Cursor, Find: side.Find, GoTo: side.GoTo}
		// Both public records own their mutable target.
		if side.GoTo.Target != nil {
			target := *side.GoTo.Target
			value.GoTo.Target = &target
		}
		return value, true
	}
	return UIReaderState{}, false
}

type ReaderSources struct {
	Page, Diagnostic, Definition, Output bool
	Editing                              string
}

// Each candidate is resolved synchronously in the same public order as
// reader.control. Do not retain editing inputs between observations.
func (s ReaderSources) Each(visible func(string) bool, yield func(scope, source, side string)) {
	if s.Page {
		for _, side := range [...]string{"source", "old", "new"} {
			if visible(side) {
				yield("page", "", side)
			}
		}
	}
	if s.Diagnostic {
		yield("diagnostic", "", "source")
	}
	if s.Definition {
		yield("definition", s.Editing, "source")
	}
	if s.Output {
		yield("command-output", "", "source")
	}
}
