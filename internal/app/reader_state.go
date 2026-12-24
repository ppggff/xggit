package app

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/filereading"
)

type UIReaderState struct {
	Scope     string            `json:"scope"`
	Source    string            `json:"source"`
	Side      string            `json:"side"`
	Token     string            `json:"token"`
	LineCount int               `json:"lineCount"`
	Cursor    UIContentPosition `json:"cursor"`
	Find      UIDiagnosticFind  `json:"find"`
	GoTo      UIContentGoTo     `json:"goto"`
}

func readerState(m *readerMount) (UIReaderState, error) {
	var view filereading.View
	if m.file != nil {
		var err error
		view, err = m.file.ReaderView(m.args.Target, m.page.fileBodyReadingValue())
		if err != nil {
			return UIReaderState{}, err
		}
	} else if m.text != nil {
		value := m.text.View(m.reading)
		view = filereading.View{Reading: value.Reading, Cursor: value.Cursor, GoTo: value.GoTo, HasGoTo: value.HasGoTo, LineCount: value.LineCount, Matches: value.Matches, Current: value.Current, FindError: value.FindError}
	} else {
		return UIReaderState{}, fmt.Errorf("阅读状态缺少必要正文合同")
	}

	r, pos := view.Reading, view.Cursor
	v := UIReaderState{Scope: m.args.Scope, Source: m.args.Source, Side: m.args.Target, Token: m.identity, LineCount: view.LineCount, Cursor: UIContentPosition{pos.Line + 1, pos.Col + 1}, Find: UIDiagnosticFind{Open: r.FindOpen, Query: r.Find, CaseSensitive: r.CaseSensitive, WholeWord: r.WholeWord, Regexp: r.Regex, InSelection: r.InSelection, Current: view.Current, Matches: view.Matches, Error: view.FindError}, GoTo: UIContentGoTo{Open: r.GoToOpen, Draft: r.GoToText}}
	if target := view.GoTo; view.HasGoTo {
		v.GoTo.Valid = true
		v.GoTo.Target = &UIContentPosition{target.Line + 1, target.Col + 1}
	}
	return v, nil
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
	observe := func(args cmdexec.Args) {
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
				observe(cmdexec.Args{Scope: "page", Repository: key, Page: p.id, Target: side})
			}
		}
	}
	d := &a.diagnostic
	if d.detailTexts[d.detailSection] != nil {
		observe(cmdexec.Args{Scope: "diagnostic", Target: "source"})
	}
	r := &a.commands.definitions
	if r.texts[r.editing] != nil {
		observe(cmdexec.Args{Scope: "definition", Source: r.editing, Target: "source"})
	}
	if a.commands.panel.output != nil {
		observe(cmdexec.Args{Scope: "command-output", Target: "source"})
	}
	return out
}
