package app

import (
	"fmt"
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

func (a *App) readerStates() []UIReaderState {
	var candidates []uiCommandArgs
	if s := a.current(); s != nil && s.current() != nil {
		p := s.current()
		for _, side := range []string{"source", "old", "new"} {
			candidates = append(candidates, uiCommandArgs{Scope: "page", Repository: a.repositoryCommandKey(s), Page: p.id, Target: side})
		}
	}
	d := &a.diagnostic
	if d.detailTexts[d.detailSection] != nil {
		candidates = append(candidates, uiCommandArgs{Scope: "diagnostic", Target: "source"})
	}
	r := &a.commands.definitions
	if r.texts[r.editing] != nil {
		candidates = append(candidates, uiCommandArgs{Scope: "definition", Source: r.editing, Target: "source"})
	}
	if a.commands.panel.output != nil {
		candidates = append(candidates, uiCommandArgs{Scope: "command-output", Target: "source"})
	}
	out := []UIReaderState{}
	for _, args := range candidates {
		if m, err := a.readerMount(args); err == nil {
			if value, err := readerState(m); err == nil {
				out = append(out, value)
			}
		}
	}
	return out
}
