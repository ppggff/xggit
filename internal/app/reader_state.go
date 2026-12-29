package app

// Cross-feature coordination. Describe the mounted text readers and their observed positions
// for state queries.

import (
	"xggit/internal/feature/body"
)

type UIReaderState = body.UIReaderState

func readerState(m *readerMount) (UIReaderState, error) {
	v := (body.ReaderRequest{Scope: m.args.Scope, Target: m.args.Target}).Bound("", "", m.args.Source, m.identity)
	v.File, v.Text, v.Reading = m.file, m.text, m.reading
	if m.file != nil {
		v.Pose = m.page.fileBodyReadingValue()
	}
	return v.Report()
}

// Use only a mounted side of the same page in this observation. Artifact
// pages and non-file readers can be mounted without ordinary page content.
func observedReaderState(m *readerMount, observed *page, content *UIContentState) (UIReaderState, error) {
	if m.file != nil && m.page == observed {
		if v, ok := content.Observed(m.args.Scope, m.args.Source, m.args.Target, m.identity); ok {
			return v, nil
		}
	}
	return readerState(m)
}

func (a *App) readerStates(observed *page, content *UIContentState) []UIReaderState {
	out := []UIReaderState{}
	s := a.current()
	var p *page
	var owner string
	if s != nil && acceptsPageReader(s.current()) {
		p = s.current()
		owner = a.repositoryCommandKey(s)
	}
	r := a.commandBook
	sources := body.ReaderSources{Page: p != nil, Diagnostic: a.logs.HasText(), Definition: r.texts[r.Editing()] != nil, Editing: r.Editing(), Output: a.commandPanel.output != nil}
	sources.Each(func(side string) bool { return a.readerSideVisible(p, side) }, func(scope, source, side string) {
		args := readerInput{Scope: scope, Source: source, Target: side}
		if scope == "page" {
			args.Repository, args.Page = owner, p.ID()
		}
		m, err := a.readerMount(args)
		if err != nil {
			return
		}
		if v, err := observedReaderState(m, observed, content); err == nil {
			out = append(out, v)
		}
	})
	return out
}
