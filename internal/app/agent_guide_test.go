package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"xggit/internal/feature/cli"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/settings"

	"github.com/egoist/mygo/ui"
)

func TestAgentGuideSettingsCopyFollowsLanguage(t *testing.T) {
	for _, tc := range []struct{ locale, button, lang, opening string }{
		{"zh-Hans", "复制给 AI", "zh", "请用 xggitctl"},
		{"en", "Copy for AI", "en", "Review code"},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			a, _, _ := collaborationFixture(t)
			a.prefs.Language = tc.locale
			a.refreshTheme()
			auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
			submitSettings(a, settings.Edit{Category: "connection"})
			tt := ui.NewTester(func(c *ui.Context) { a.bindClipboard(c); a.managementView(c) }, 530, 590)
			tt.SetLocale(tc.locale)
			settleKeyboard(tt)
			if err := tt.Click(tc.button); err != nil {
				t.Fatal(err, tt.Texts())
			}
			tt.Frame()
			text := tt.Clipboard()
			id, _ := a.cliInstance()
			for _, part := range []string{tc.opening, "guide --lang " + tc.lang, "status --brief --json", "ui state --json", id, cli.Path(), automationDirectory()} {
				if strings.Count(text, part) != 1 {
					t.Fatalf("expected one %q in handoff: %q", part, text)
				}
			}
			if a.prefs.AutomationEnabled || a.automation.server != nil {
				t.Fatal("copy started connection")
			}
		})
	}
}

func TestAgentGuideInspectionChain(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	creationGit(t, p.repo.Path, "commit", "--allow-empty", "-m", "New while in Todo")
	a.prefs.AutomationEnabled = true
	a.prefs.AutomationContentRead = true
	a.uiPost = func(f func()) { f() }
	instance, _ := a.cliInstance()
	before := a.cliViewToken(a.current(), a.current().current())
	type result struct {
		Actions               []string
		Relations             map[string]string
		Address, Message, OID string
	}
	inspect := func(uri string) result {
		t.Helper()
		b, _ := json.Marshal(automation.ObjectRequest{Action: "inspect", URI: uri})
		resp := a.queryAutomation(t.Context(), automation.Request{Local: true, Method: "cli.object", Protocol: automation.CLIProtocol, Instance: instance, Run: a.commandRun(), Arguments: b})
		var v result
		if resp.Error != nil || json.Unmarshal(resp.Data, &v) != nil || !slices.Contains(v.Actions, "read") {
			t.Fatal(uri, resp.Error, string(resp.Data))
		}
		return v
	}
	info := inspect("xggit://app/info")
	current := inspect(info.Relations["current"])
	inspect("xggit://ui")
	page := current.Relations["page"]
	for _, action := range []string{"read", "inspect"} {
		raw, _ := json.Marshal(automation.ObjectRequest{Action: action, URI: page, Include: []string{"actions"}})
		v := contextData(t, a.queryAutomation(t.Context(), automation.Request{Local: true, Method: "cli.object", Protocol: automation.CLIProtocol, Instance: instance, Run: a.commandRun(), Arguments: raw}))
		field := "actions"
		if action == "inspect" {
			field = "viewActions"
		}
		if _, ok := v[field].(map[string]any); !ok {
			t.Fatal("lost UI action availability", action, v[field])
		}
	}
	latest := inspect(current.Relations["latest"])
	head := inspect(latest.Relations["commit"])
	if head.OID == "" || !strings.Contains(head.Message, "New while in Todo") || !slices.Contains(latest.Actions, "open") {
		t.Fatal(head, latest)
	}
	inspect(head.Relations["files"])
	inspect(current.Relations["todos"])
	blob := inspect("xggit://git/blob/README.md?rev=HEAD#L3")
	if !slices.Contains(blob.Actions, "mark") || !strings.Contains(blob.Address, head.OID) {
		t.Fatal(blob)
	}
	if before != a.cliViewToken(a.current(), a.current().current()) {
		t.Fatal("inspection changed foreground")
	}
}
