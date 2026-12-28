package app

// Cross-feature coordination. Describe the mounted text readers and their observed positions
// for state queries.

import (
	"xggit/internal/feature/body"
)

type UIReaderState = body.UIReaderState

func readerState(m *readerMount) (UIReaderState, error) {
	v := body.Reader{Address: body.ReaderRequest{Scope: m.args.Scope, Source: m.args.Source, Target: m.args.Target}, Identity: m.identity, File: m.file, Text: m.text, Reading: m.reading}
	if m.file != nil {
		v.Pose = m.page.fileBodyReadingValue()
	}
	return v.Report()
}

// Use only a mounted side of the same page in this observation. Artifact
// pages and non-file readers can be mounted without ordinary page content.
func observedReaderState(m *readerMount, observed *page, content *UIContentState) (UIReaderState, error) {
	if m.file == nil || m.page != observed || content == nil {
		return readerState(m)
	}
	for _, side := range content.Sides {
		if side.Target != m.args.Target {
			continue
		}
		value := UIReaderState{Scope: m.args.Scope, Source: m.args.Source, Side: side.Target, Token: m.identity, LineCount: side.LineCount, Cursor: side.Cursor, Find: side.Find, GoTo: side.GoTo}
		// Both public records own their mutable target.
		if side.GoTo.Target != nil {
			target := *side.GoTo.Target
			value.GoTo.Target = &target
		}
		return value, nil
	}
	return readerState(m)
}

func (a *App) readerStates(observed *page, content *UIContentState) []UIReaderState {
	out := []UIReaderState{}
	// Mount one candidate at a time. The full argument record is large
	// and its lifetime ends with this synchronous observation.
	observe := func(args readerInput) {
		m, err := a.readerMount(args)
		if err != nil {
			return
		}
		if value, err := observedReaderState(m, observed, content); err == nil {
			out = append(out, value)
		}
	}
	if s := a.current(); s != nil && acceptsPageReader(s.current()) {
		p := s.current()
		key := a.repositoryCommandKey(s)
		for _, side := range []string{"source", "old", "new"} {
			if a.readerSideVisible(p, side) {
				observe(readerInput{Scope: "page", Repository: key, Page: p.ID(), Target: side})
			}
		}
	}
	if a.logs.HasText() {
		observe(readerInput{Scope: "diagnostic", Target: "source"})
	}
	r := a.commandBook
	if r.texts[r.Editing()] != nil {
		observe(readerInput{Scope: "definition", Source: r.Editing(), Target: "source"})
	}
	if a.commandPanel.output != nil {
		observe(readerInput{Scope: "command-output", Target: "source"})
	}
	return out
}
