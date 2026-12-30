package app

// Cross-feature coordination. Publish CLI commands using the original auxiliary or guarded
// page read.

import (
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/cli"
)

type cliHost struct {
	featureHost
	before *UIStateSnapshot
	report automation.ReportVersion
}

// The before snapshot is captured once by ExecuteUICommand, before the query.
func (h cliHost) Before() any                             { return *h.before }
func (h cliHost) Specifications() any                     { return h.a.UICommands() }
func (h cliHost) Status() cli.Status                      { return h.a.automationState() }
func (h cliHost) Result(id string) (cmdexec.Result, bool) { return h.a.UICommandResult(id) }
func (h cliHost) Context(r automation.Request) automation.Response {
	return (cliService{window: h.a}).readAutomationContext(r)
}
func (h cliHost) Inputs(action cli.Action) cli.Inputs {
	a := h.a
	return action.Inputs(a.automation.state, cli.Saved{Enabled: a.prefs.AutomationEnabled, ContentRead: a.prefs.AutomationContentRead}, a.automation.ui.MarkAdmission(), func() cli.ReportSession {
		state := a.automation.server.ReportState()
		return cli.ReportSession{Usage: state.Usage, Feedback: state.Feedback, Connection: a.settings.State.Shows("connection"), Session: a.settings.State.Session()}
	})
}

func (h cliHost) owner(t cli.Location) (*session, *page, error) {
	return h.a.commandOwnerPageByID(cmdexec.Address{Repository: t.Repository, Page: t.Page}, func(p *page) bool { return p != nil })
}
func (h cliHost) Matches(group cli.MarkGroup, t cli.Location) bool {
	s, p, err := h.owner(t)
	return t.Matches(err == nil, func() bool { return h.a.cliMarkMatches(group, s, p) }, func() string { return h.a.cliViewToken(s, p) })
}
func (h cliHost) live(group cli.MarkGroup) bool {
	s := h.a.current()
	return s != nil && h.a.cliMarkMatches(group, s, s.current())
}
func (h cliHost) Coordinate(change cli.Change) (feature.Intent[cli.Host], error) {
	a := h.a
	if change.Action() == cli.Show {
		return h.show(change)
	}
	before, after, kind, changed := change.Effect()
	v := &auxiliaryIntent{before: before, after: after, kind: kind, changed: changed}
	server := a.automation.server
	effects, err := change.Auxiliary(cli.CommandBindings{
		Settings: func(next cli.Saved) (func() error, func()) {
			candidate := a.prefs
			candidate.AutomationEnabled, candidate.AutomationContentRead = next.Enabled, next.ContentRead
			return func() error { return a.persistPrefs(candidate) }, func() { a.installPreferences(candidate); a.reconcileAutomation() }
		},
		Report: func() (bool, cli.State, bool, uint64) {
			return a.automation.server == server, a.automation.state, a.settings.State.Shows("connection"), a.settings.State.Session()
		},
		ClearReport: func(usage, feedback bool) error {
			return a.reportErrorFor(server.ClearReport(h.report, usage, feedback))
		},
		Live: h.live, Text: a.tr, Active: func() int { s := a.current(); return len(a.activeCLIMarks(s, s.current())) },
		Publish: func() { a.automation.state = change.Apply(a.automation.state, h.live) },
	})
	if err != nil {
		return nil, err
	}
	v.validate, v.persist, v.swap = effects.Validate, effects.Persist, effects.Install
	return coordinateAuxiliary[cli.Host](a, v), nil
}

func (h cliHost) show(change cli.Change) (feature.Intent[cli.Host], error) {
	a := h.a
	d := a.automation.ui.ShowAdmission()
	s, p, err := h.owner(change.Location())
	command, err := change.ShowCommand(d, err == nil, func() bool { return a.foregroundPage(s, p) }, func() string { return a.cliViewToken(s, p) })
	if err != nil {
		return nil, err
	}
	v, err := a.prepareShowIntent(command, s, p, d)
	if err != nil {
		return nil, err
	}
	return coordinateRead[cli.Host](a, v), nil
}
