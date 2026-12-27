package app

// Cross-feature coordination. Join the current CLI report to its settings session.

import (
	"xggit/internal/feature/cli"
)

func (a *App) cliReportVisible() bool {
	return a.automation.state.ReportVisible(a.settings.State.Shows("connection"), a.settings.State.Session())
}
func (a *App) cliReportPreview() string {
	return cli.ReportPreview(a.automation.server.UsageReport(), a.tr)
}
