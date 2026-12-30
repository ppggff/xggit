package app

// Cross-feature coordination. Join the current CLI report to its settings session.

import (
	"fmt"
	"xggit/internal/automation"
)

// A bound empty observation means there was no report at admission.
// A listener started by a later step cannot supply that missing subject.
type reportTarget struct {
	version automation.ReportVersion
	bound   bool
}

func bindReport(version automation.ReportVersion) reportTarget {
	return reportTarget{version: version, bound: true}
}

func (a *App) cliReportVisible() bool {
	return a.automation.state.ReportVisible(a.settings.State.Shows("connection"), a.settings.State.Session())
}
func reportKey(v automation.ReportVersion) string {
	return fmt.Sprintf("report:%d:%d", v.Listener, v.Revision)
}

func (a *App) reportErrorFor(err error) error {
	if err == automation.ErrReportChanged {
		return fmt.Errorf("%s", a.tr("使用报告已变化，请重新确认"))
	}
	return err
}
