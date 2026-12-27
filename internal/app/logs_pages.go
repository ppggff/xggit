package app

// Cross-feature coordination. Connect diagnostics to the operation store, export slot,
// repository and reader.

import (
	"fmt"
	"xggit/internal/stdreader"

	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
	"xggit/internal/feature/logs"
	"xggit/internal/gitread"
)

// logsHost serves the diagnostics console of this application.
type logsHost struct{ featureHost }

func (a *App) logsHost() logs.Host { return logsHost{featureHost{a}} }

func (h logsHost) Logs() *logs.Engine       { return &h.a.logs }
func (h logsHost) Store() *diagnostic.Store { return diagnostic.Default }
func (h logsHost) Exports() *cmdexec.Slot   { return h.a.exports.Slot() }

func (h logsHost) Environment() logs.Environment {
	a := h.a
	return logs.Environment{
		Window: a.win != nil || a.uiPost != nil, Clock: a.win != nil, Clipboard: a.clipboard.ready,
		Saving: a.exports.Slot().Busy || a.chooseJob.Busy, Busy: a.commands.active != nil, Repository: a.repositoryReport,
	}
}

func (h logsHost) Raise(e *cmdexec.Execution, linked bool) {
	h.a.coordinatePanelClose(e, "commands")
	h.a.coordinatePanelClose(e, "activity")
	if linked {
		h.a.coordinatePanelClose(e, "operations")
	}
}

// repositoryReport describes the open repository without its path.
func (a *App) repositoryReport() string {
	s := a.current()
	if s == nil || s.repo == nil {
		return a.tr("尚无仓库能力信息")
	}
	r := s.repo
	partial := fmt.Sprint(r.Capabilities.PartialClone)
	if !r.Capabilities.PartialCloneKnown {
		partial = "unknown"
	}
	token := gitread.DiagnosticRepository(r.Path)
	if token == "" {
		token = "unrecorded"
	}
	return fmt.Sprintf("%s · %s · %s · bare=%t · shallow=%t · partial=%s", token, r.Capabilities.GitVersion, r.Capabilities.ObjectFormat, r.Bare, r.Shallow, partial)
}

func (a *App) installDiagnosticReading(reading stdreader.ReadingState, reveal, focus bool) {
	a.logs.State = a.logs.State.WithReaderCommand(reading, reveal, focus)
}
