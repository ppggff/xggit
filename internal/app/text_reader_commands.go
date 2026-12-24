package app

import "xggit/internal/stdreader"

import (
	"fmt"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/readingcontrol"
)

type textReaderIntent struct {
	text      *readingcontrol.Text
	beforeKey string
	after     stdreader.ReadingState
	failure   error
}

func textReaderFact(m *readerMount, view readingcontrol.TextView, mode string) *readerSummary {
	r := readingcontrol.CloneReading(view.Reading)
	r.X, r.Y, r.AnchorLine, r.AnchorOffset = 0, 0, 0, 0
	r.GoToOrigin = nil
	return &readerSummary{Scope: m.args.Scope, Source: m.args.Source, Side: m.args.Target, Identity: m.identity, Mode: mode, StateKey: cmdkernel.Key(r), FindOpen: r.FindOpen, GoToOpen: r.GoToOpen, LineCount: view.LineCount}
}

func (a *App) resolveTextReader(m *readerMount, args cmdexec.Args) (*readerIntent, error) {
	if args.Scope != "diagnostic" && args.Scope != "definition" && args.Scope != "command-output" {
		return nil, fmt.Errorf("未知文本阅读处理合同")
	}
	before := m.reading
	after, failure := m.text.Plan(before, preparedReaderRequest(args))
	if failure != nil && !(args.Mode == "goto.apply" && (args.Line != "" || args.Present["line"]) && cmdkernel.Key(before) != cmdkernel.Key(after)) {
		return nil, failure
	}
	v := &readerIntent{args: args, text: &textReaderIntent{text: m.text, beforeKey: cmdkernel.Key(before), after: after, failure: failure}}
	v.before = cmdkernel.Target{Facts: cmdkernel.Facts{readerFact.Of(textReaderFact(m, m.text.View(before), args.Mode))}}
	v.after = cmdkernel.Target{Facts: cmdkernel.Facts{readerFact.Of(textReaderFact(m, m.text.View(after), args.Mode))}}
	frozen := m.args
	frozen.ProjectionToken = m.identity
	v.mountArgs = frozen
	return v, nil
}

func (a *App) applyTextReader(e *cmdexec.Execution) error {
	v := readerOf(e)
	if v.args.Scope != "diagnostic" && v.args.Scope != "definition" && v.args.Scope != "command-output" {
		return fmt.Errorf("未知文本阅读发布合同")
	}
	mounted, err := a.readerMount(v.mountArgs)
	if err != nil {
		return err
	}
	if mounted.text != v.text.text || cmdkernel.Key(mounted.reading) != v.text.beforeKey {
		return fmt.Errorf("文本阅读状态已变化")
	}
	failure := v.text.failure
	err = e.Kernel.Commit(cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: "reader.changed", Before: v.before, After: v.after}}, func() cmdkernel.StateToken {
		reveal := v.text.failure == nil && (v.args.Mode == "find.selection" || v.args.Mode == "find" || v.args.Mode == "find.edit" || v.args.Mode == "find.move" || v.args.Mode == "find.all" || v.args.Mode == "goto.apply")
		switch v.args.Scope {
		case "diagnostic":
			a.installDiagnosticReading(diagnosticSectionKey(a.diagnostic.detailSection), v.text.after)
			a.diagnostic.readerVersion++
			a.diagnostic.readerReveal = reveal
		case "definition":
			draft := a.commands.definitions.drafts[mounted.args.Source]
			draft.Reading = cloneCommandReading(&v.text.after)
			draft.readerEpoch++
			draft.bodyReveal = reveal
		case "command-output":
			a.commands.panel.outputReading = cloneCommandReading(&v.text.after)
			a.commands.panel.readingVersion++
			a.commands.panel.bodyReveal = reveal
		}

		if (v.args.Mode == "find.selection" || v.args.Mode == "find.open" || v.args.Mode == "find") && v.args.Query == nil && v.args.CaseSensitive == nil && v.args.WholeWord == nil && v.args.Regexp == nil && v.args.InSelection == nil || v.args.Mode == "goto" && v.args.Line == "" && !v.args.Present["line"] {
			a.readerFocus = readerFocusRequest{Token: mounted.identity, Kind: strings.TrimSuffix(strings.TrimSuffix(v.args.Mode, ".selection"), ".open"), Serial: a.readerFocus.Serial + 1}
		}
		if v.text.failure == nil && (v.args.Mode == "find.close" || v.args.Mode == "find.all" || v.args.Mode == "goto.close" || v.args.Mode == "goto.apply") {
			switch v.args.Scope {
			case "diagnostic":
				a.diagnostic.bodyFocusSerial++
			case "definition":
				a.commands.definitions.drafts[mounted.args.Source].bodyFocusSerial++
			case "command-output":
				a.commands.panel.bodyFocusSerial++
			}
		}
		return a.uiStateToken()
	})
	if err != nil {
		return err
	}
	return failure
}
