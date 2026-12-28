package cli

import (
	"fmt"
)

// ReportSession is read only for commands that inspect the report.
type ReportSession struct {
	Usage, Feedback, Connection bool
	Session                     uint64
}

func (action Action) Inputs(state State, saved Saved, admission *Admission, report func() ReportSession) Inputs {
	input := Inputs{State: state}
	switch action {
	case Configure:
		input.Saved = saved
	case Report:
		r := report()
		input.Usage, input.Feedback, input.Connection, input.Session = r.Usage, r.Feedback, r.Connection, r.Session
	case Set, Clear:
		input.Admission = admission
	}
	return input
}

// Only the application can bind settings persistence and a live report
// server. The change decides which checks and effects apply at commit time.
type CommandBindings struct {
	Settings    func(Saved) (persist func() error, install func())
	Report      func() (sameServer bool, state State, open bool, session uint64)
	ClearReport func(usage, feedback bool) error
	Text        func(string) string
	Live        func(MarkGroup) bool
	Active      func() int
	Publish     func()
}
type Effects struct {
	Validate, Persist func() error
	Install           func()
}

func (c Change) Auxiliary(h CommandBindings) (Effects, error) {
	p := Effects{Install: h.Publish}
	switch c.action {
	case Configure:
		p.Persist, p.Install = h.Settings(c.Settings())
	case Report:
		p.Validate = func() error {
			same, state, open, id := h.Report()
			if !same || !c.ReportCurrent(state, open, id) {
				return fmt.Errorf("%s", h.Text("请先打开使用报告"))
			}
			return nil
		}
		if usage, feedback, clear := c.ClearReport(); clear {
			p.Persist = func() error { return h.ClearReport(usage, feedback) }
		}
	case Set:
		p.Validate = func() error { return c.ValidateMark(h.Live, h.Active) }
	case Clear:
		// The original location or author was checked during preparation.
	default:
		return Effects{}, fmt.Errorf("辅助状态发布缺少准备合同")
	}
	return p, nil
}

func (c Change) ShowCommand(d *ShowTicket, owner bool, foreground func() bool, view func() string) (string, error) {
	if err := c.CheckShow(owner && d != nil && foreground(), d != nil, d.View(), view); err != nil {
		return "", err
	}
	return "ui.show", nil
}

func (t Location) Matches(owned bool, active func() bool, view func() string) bool {
	return owned && active() && t.ProjectionToken == view()
}
