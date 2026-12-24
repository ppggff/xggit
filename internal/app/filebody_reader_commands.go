package app

import (
	"fmt"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
)

func fileReaderFact(m *readerMount, view filereading.View, mode string) *readerSummary {
	reading := view.Reading
	reading.X, reading.Y, reading.AnchorLine, reading.AnchorOffset = 0, 0, 0, 0
	reading.GoToOrigin = nil
	return &readerSummary{Scope: m.args.Scope, Source: m.args.Source, Side: m.args.Target, Identity: m.identity, Mode: mode, StateKey: cmdkernel.Key(reading), FindOpen: reading.FindOpen, GoToOpen: reading.GoToOpen, LineCount: view.LineCount}
}
func (a *App) resolveFileReader(m *readerMount, args cmdexec.Args) (*readerIntent, error) {
	before := m.page.fileBodyReadingValue()
	after, actionError := m.file.PlanReader(args.Target, preparedReaderRequest(args), before, a.fileBodyDiffOptions(m.page))
	if actionError != nil && !(args.Mode == "goto.apply" && (args.Line != "" || args.Present["line"]) && cmdkernel.Key(before) != cmdkernel.Key(after)) {
		return nil, actionError
	}
	beforeView, err := m.file.ReaderView(args.Target, before)
	if err != nil {
		return nil, err
	}
	afterView, err := m.file.ReaderView(args.Target, after)
	if err != nil {
		return nil, err
	}
	v := &readerIntent{args: args, owner: m.owner, page: m.page, guard: a.historyOwnerGuard(m.owner, m.page), file: &fileReaderIntent{model: m.file, after: after, failure: actionError}}
	v.before = cmdkernel.Target{Owner: v.guard.Owner, Facts: cmdkernel.Facts{readerFact.Of(fileReaderFact(m, beforeView, args.Mode))}}
	v.after = cmdkernel.Target{Owner: v.guard.Owner, Facts: cmdkernel.Facts{readerFact.Of(fileReaderFact(m, afterView, args.Mode))}}
	frozen := m.args
	frozen.ProjectionToken = m.identity
	v.mountArgs = frozen
	return v, nil
}
func (a *App) applyFileReader(e *cmdexec.Execution) error {
	v := readerOf(e)
	mounted, err := a.readerMount(v.mountArgs)
	if err != nil {
		return err
	}
	if mounted.file != v.file.model || mounted.page.body != v.file.model {
		return fmt.Errorf("文件阅读模型已替换")
	}
	live := a.liveOpenPageGuard(v.owner, v.page)
	var actionError error
	err = e.Kernel.Commit(live, []cmdkernel.Effect{{Kind: "reader.changed", Before: v.before, After: v.after}}, func() cmdkernel.StateToken {
		p := v.page
		p.body.Install(v.file.after)
		p.bodyReadingVersion++
		reveal := v.args.Mode == "find.selection" || v.args.Mode == "find" || v.args.Mode == "find.edit" || v.args.Mode == "find.move" || v.args.Mode == "find.all" || v.args.Mode == "goto.apply"
		p.bodyDelivery = filebodyview.Delivery{}
		if reveal && v.file.failure == nil {
			p.bodyDelivery = filebodyview.Delivery{Kind: "reveal", Version: p.bodyReadingVersion}
		}
		if (v.args.Mode == "find.selection" || v.args.Mode == "find.open" || v.args.Mode == "find") && v.args.Query == nil && v.args.CaseSensitive == nil && v.args.WholeWord == nil && v.args.Regexp == nil && v.args.InSelection == nil || v.args.Mode == "goto" && v.args.Line == "" && !v.args.Present["line"] {
			a.readerFocus = readerFocusRequest{Token: mounted.identity, Kind: strings.TrimSuffix(strings.TrimSuffix(v.args.Mode, ".selection"), ".open"), Serial: a.readerFocus.Serial + 1}
		}
		if v.file.failure == nil && (v.args.Mode == "find.close" || v.args.Mode == "find.all" || v.args.Mode == "goto.close" || v.args.Mode == "goto.apply") {
			a.readerFocus = readerFocusRequest{Token: mounted.identity, Kind: "body", Serial: a.readerFocus.Serial + 1}
		}
		actionError = v.file.failure
		return a.uiStateToken()
	})
	if err != nil {
		return err
	}
	return actionError
}

// Other Core scopes still use transient facts from their own canonical work.
func fileReaderActualFact(m *readerMount, mode string) *readerSummary {
	view, err := m.file.ReaderView(m.args.Target, m.page.fileBodyReadingValue())
	if err != nil {
		return nil
	}
	return fileReaderFact(m, view, mode)
}
