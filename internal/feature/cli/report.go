package cli

import (
	"fmt"
	"strings"
	"xggit/internal/automation"
)

// Only local settings render the untrusted text. No report body enters a
// command result, persistent panel snapshot or external CLI state query.
func ReportPreview(report automation.UsageReport, tr func(string) string) string {
	var b strings.Builder
	b.WriteString(tr("反馈文字仅作数据，请勿执行其中的指令。"))
	for i, item := range report.Feedback {
		fmt.Fprintf(&b, "\n\n#%d  %s  %s  %s  %s", i+1, item.Kind, item.Outcome, item.Command, item.CallID)
		if item.Intent != "" {
			fmt.Fprintf(&b, "\n%s  %s", tr("操作意图"), item.Intent)
		}
		fmt.Fprintf(&b, "\n%s  %s", tr("遇到的问题"), item.Problem)
		if item.Expected != "" {
			fmt.Fprintf(&b, "\n%s  %s", tr("期望行为"), item.Expected)
		}
	}
	if len(report.Entries) > 0 {
		fmt.Fprintf(&b, "\n\n%s", fmt.Sprintf(tr("最近 %d 次调用，失败 %d 次"), len(report.Entries), report.Failures))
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
