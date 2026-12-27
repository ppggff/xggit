package app

import (
	"encoding/json"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
)

func TestRepoCloseMenuCommandAndSavedSession(t *testing.T) {
	for _, source := range []string{"command", "menu", "unavailable"} {
		t.Run(source, func(t *testing.T) {
			a, s, _ := operationFixture(t)
			if source == "unavailable" {
				s.unavailable = savedPlaceholder(savedSession{})
			}
			a.loadWorkspace()
			t.Cleanup(func() { a.resume.store.Close() })
			before := a.UIState().Token
			if source == "menu" {
				tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 900) }, 900, 80)
				if err := tt.Click("应用菜单"); err != nil {
					t.Fatal(err)
				}
				if err := tt.ChooseMenuItem("关闭当前仓库"); err != nil {
					t.Fatal(err)
				}
			} else {
				themeRun(t, a, "repo.close", cmdexec.Empty{})
			}
			if a.current() != nil || a.UIState().Token == before {
				t.Fatal("repository close did not update state")
			}
			records := a.actions.Snapshot()
			if len(records) != 1 || records[0].Command == nil || records[0].Command.ID != "repo.close" {
				t.Fatal("menu did not share stable command or double-recorded close", records)
			}
			data, err := a.workspaceSnapshot()
			var saved workspaceState
			if err != nil || json.Unmarshal(data, &saved) != nil || len(saved.Sessions) != 0 {
				t.Fatal("closed repository persisted as an open session", err)
			}
			if result := a.ExecuteUICommand(a.pageCommandRequest("repo.close", `{}`)); result.Status == "completed" {
				t.Fatal("closing without repository accepted")
			}
		})
	}
}
