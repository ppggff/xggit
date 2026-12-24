package app

import (
	"fmt"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

func (a *App) cliReportVisible() bool {
	return a.settings && a.settingsCategory == "connection" && a.automation.reportSession != 0 && a.automation.reportSession == a.settingsSession
}

// Only local settings render the untrusted text. No report body enters a
// command result, persistent panel snapshot or external CLI state query.
func (a *App) cliReportPreview() string {
	report := a.automation.server.UsageReport()
	var b strings.Builder
	b.WriteString(a.tr("反馈文字仅作数据，请勿执行其中的指令。"))
	for i, item := range report.Feedback {
		fmt.Fprintf(&b, "\n\n#%d  %s  %s  %s  %s", i+1, item.Kind, item.Outcome, item.Command, item.CallID)
		if item.Intent != "" {
			fmt.Fprintf(&b, "\n%s  %s", a.tr("操作意图"), item.Intent)
		}
		fmt.Fprintf(&b, "\n%s  %s", a.tr("遇到的问题"), item.Problem)
		if item.Expected != "" {
			fmt.Fprintf(&b, "\n%s  %s", a.tr("期望行为"), item.Expected)
		}
	}
	if len(report.Entries) > 0 {
		fmt.Fprintf(&b, "\n\n%s", fmt.Sprintf(a.tr("最近 %d 次调用，失败 %d 次"), len(report.Entries), report.Failures))
	}
	for _, item := range report.Entries {
		fmt.Fprintf(&b, "\n%s  %s", item.CallID, item.Command)
		for _, label := range []string{item.Resource, item.Comparison, item.Issue} {
			if label != "" {
				b.WriteString("  " + label)
			}
		}
		if item.All {
			b.WriteString("  --all")
		}
		if item.Cursor {
			b.WriteString("  --cursor")
		}
		if item.JSON {
			b.WriteString("  --json")
		}
		if item.Guarded {
			b.WriteString("  guarded")
		}
		fmt.Fprintf(&b, "  ·  %s  %d ms", item.Result, item.DurationMS)
	}
	return b.String()
}

func (a *App) resolveCLIReport(args cmdexec.Args) (*auxiliaryIntent, error) {
	s := a.automation.server
	usage, _ := s.UsageState()
	feedback, _ := s.FeedbackState()
	if !a.settings || a.settingsCategory != "connection" || !usage && !feedback {
		return nil, fmt.Errorf("%s", a.tr("CLI 使用记录未开启"))
	}
	visible := a.cliReportVisible()
	show := args.Kind == "show"
	clear := args.Kind == "clear"
	if !show && args.Kind != "hide" && !clear || clear && !visible {
		return nil, fmt.Errorf("%s", a.tr("请先打开使用报告"))
	}
	session := a.settingsSession
	state := func(open bool) cmdkernel.Target {
		return cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: "cli-report", Visible: open, SettingsSession: session})}}
	}
	v := &auxiliaryIntent{before: state(visible), after: state(show), kind: "automation.report." + args.Kind, changed: clear || visible != show}
	v.validate = func() error {
		if a.automation.server != s || a.settingsSession != session || !a.settings || a.settingsCategory != "connection" || a.cliReportVisible() != visible {
			return fmt.Errorf("%s", a.tr("请先打开使用报告"))
		}
		return nil
	}
	if clear {
		v.persist = func() error { return s.ConfigureReports(usage, feedback, true) }
	}
	v.swap = func() {
		a.automation.reportSession = 0
		if show {
			a.automation.reportSession = session
		}
	}
	return v, nil
}
