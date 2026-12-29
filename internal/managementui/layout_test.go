package managementui

import (
	"strings"
	"testing"

	"xggit/internal/managementview"
	"xggit/internal/viewui"

	"github.com/egoist/mygo/ui"
)

func TestManagementNarrowKeepsPrimaryActionsVisible(t *testing.T) {
	for _, theme := range []*ui.Theme{ui.LightTheme(), ui.DarkTheme()} {
		for _, section := range []string{"drafts", "grants"} {
			t.Run(section+map[bool]string{true: "/dark", false: "/light"}[theme.Dark], func(t *testing.T) {
				const width, height = 520, 460
				m := Model{Section: section, Location: "repo · " + strings.Repeat("/directory", 20), OwnerKey: "repo", SelectedClient: "client"}
				m.Labels = Labels{Close: "关闭", Settings: "设置", Catalog: "仓库管理", Drafts: "草稿", Grants: "AI 授权",
					Restore: "恢复草稿", Client: "客户端名称", Create: "创建授权", Disable: "停用", Delete: "删除客户端", Discard: "丢弃", AllRepos: "全部仓库", SelectedScope: "仅所选仓库", AllScope: "所有仓库", SaveScope: "保存范围", Active: "有效",
					CLINone: "未启用 CLI", CLIRead: "共读", CLICollaborate: "协作"}
				m.Drafts = []managementview.DraftRow{{ID: "draft", Origin: "页面已关闭", Target: strings.Repeat("文件", 100),
					Preview: strings.Repeat("讨论正文", 100), Updated: "11-16 16:19"}}
				m.Grants = []managementview.GrantRow{{ID: "client", Name: strings.Repeat("测试客户端", 70), CLIAccess: "none"}}
				var closeRequested bool
				tt := ui.NewTester(func(c *ui.Context) {
					viewui.InstallTheme(c, *theme)
					closeRequested = Render(c, m, nil, nil).Close || closeRequested
				}, width, height)
				labels := []string{"关闭"}
				if section == "drafts" {
					labels = append(labels, "恢复草稿", "页面已关闭")
				} else {
					labels = append(labels, "创建授权", "删除客户端")
				}
				for _, label := range labels {
					b, ok := tt.Find(label)
					if !ok || b.W <= 0 || b.H <= 0 || b.X < 0 || b.Y < 0 || b.X+b.W > width || b.Y+b.H > height {
						t.Fatalf("%q is outside the dialog viewport: %+v", label, b)
					}
				}
				if err := tt.Click("关闭"); err != nil || !closeRequested {
					t.Fatal("close did not report the existing intent", err)
				}
			})
		}
	}
}
