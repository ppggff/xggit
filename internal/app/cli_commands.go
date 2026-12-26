// Cross-feature coordination. Publish CLI commands using the original auxiliary or guarded page read.
package app

import (
	"fmt"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/cli"
)

type cliHost struct {
	featureHost
	before *UIStateSnapshot
}

// The before snapshot is captured once by ExecuteUICommand, before the query.
func (h cliHost) Before() any                             { return *h.before }
func (h cliHost) Specifications() any                     { return h.a.UICommands() }
func (h cliHost) Status() cli.Status                      { return h.a.automationState() }
func (h cliHost) Result(id string) (cmdexec.Result, bool) { return h.a.UICommandResult(id) }
func (h cliHost) Context(r automation.Request) automation.Response {
	return h.a.readAutomationContext(r)
}
func (h cliHost) Inputs(action cli.Action) cli.Inputs {
	a := h.a
	input := cli.Inputs{State: a.automation.state}
	switch action {
	case cli.Configure:
		input.Saved = cli.Saved{Enabled: a.prefs.AutomationEnabled, ContentRead: a.prefs.AutomationContentRead}
	case cli.Report:
		input.Usage, _ = a.automation.server.UsageState()
		input.Feedback, _ = a.automation.server.FeedbackState()
		input.Connection = a.settings.State.Shows("connection")
		input.Session = a.settings.State.Session()
	case cli.Set, cli.Clear:
		input.Admission = a.automation.ui.markAdmission
	}
	return input
}
func (h cliHost) owner(t cli.Location) (*session, *page, error) {
	return h.a.commandOwnerPageByID(cmdexec.Args{Repository: t.Repository, Page: t.Page}, func(p *page) bool { return p != nil })
}
func (h cliHost) Matches(group cli.MarkGroup, t cli.Location) bool {
	s, p, err := h.owner(t)
	return err == nil && h.a.cliMarkMatches(group, s, p) && t.ProjectionToken == h.a.cliViewToken(s, p)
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
	v.swap = func() { a.automation.state = change.Apply(a.automation.state, h.live) }
	switch change.Action() {
	case cli.Configure:
		candidate := a.prefs
		next := change.Settings()
		candidate.AutomationEnabled, candidate.AutomationContentRead = next.Enabled, next.ContentRead
		v.persist = func() error { return a.persistPrefs(candidate) }
		v.swap = func() { a.prefs = candidate; a.reconcileAutomation() }
	case cli.Report:
		server := a.automation.server
		v.validate = func() error {
			if a.automation.server != server || !change.ReportCurrent(a.automation.state, a.settings.State.Shows("connection"), a.settings.State.Session()) {
				return fmt.Errorf("%s", a.tr("请先打开使用报告"))
			}
			return nil
		}
		if usage, feedback, clear := change.ClearReport(); clear {
			v.persist = func() error { return server.ConfigureReports(usage, feedback, true) }
		}
	case cli.Set:
		v.validate = func() error {
			return change.ValidateMark(h.live, func() int {
				s := a.current()
				return len(a.activeCLIMarks(s, s.current()))
			})
		}
	case cli.Clear:
		// The original location or author was checked during preparation.
	default:
		return nil, fmt.Errorf("辅助状态发布缺少准备合同")
	}
	return &linkedCommand[cli.Host, auxiliaryIntent]{value: v, start: a.beginAuxiliary, apply: a.applyAuxiliary}, nil
}

func (h cliHost) show(change cli.Change) (feature.Intent[cli.Host], error) {
	a := h.a
	d := a.automation.ui.showAdmission
	s, p, err := h.owner(change.Location())
	original := ""
	if d != nil {
		original = d.originalView
	}
	if err := change.CheckShow(err == nil && d != nil && a.foregroundPage(s, p), d != nil, original, func() string { return a.cliViewToken(s, p) }); err != nil {
		return nil, err
	}
	v, err := a.prepareShowIntent("ui.show", s, p, d)
	if err != nil {
		return nil, err
	}
	return coordinateRead[cli.Host](a, v), nil
}
