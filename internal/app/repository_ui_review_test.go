package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/repocatalog"

	"github.com/egoist/mygo/ui"
)

func TestRepositoryBrowserSelectionRefreshAndFilter(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	t.Setenv("HOME", repo)
	for _, name := range []string{"mobile-kit", "mobile-test", "desktop"} {
		if err := os.Mkdir(filepath.Join(repo, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	run := func(id string, args cmdexec.Args) {
		t.Helper()
		r := a.ExecuteUICommand(a.pageExportRequest(id, args))
		if r.Status == "accepted" {
			r = wait(r.RequestID)
		}
		if r.Status != "completed" {
			t.Fatal(id, r.Status, r.Error)
		}
	}
	run("repo.open", cmdexec.Args{})
	tt := ui.NewTester(a.browseView, 735, 480)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
	}
	click("mobile-kit")
	run("repo.browse", cmdexec.Args{Mode: "refresh"})
	state := a.UIState().RepositoryBrowser
	if !state.Ready || state.Selected != "mobile-kit" || state.Target != filepath.Join(repo, "mobile-kit") {
		t.Fatal("refresh lost child", state)
	}
	if err := os.Remove(filepath.Join(repo, "mobile-kit")); err != nil {
		t.Fatal(err)
	}
	run("repo.browse", cmdexec.Args{Mode: "refresh"})
	settleKeyboard(tt)
	if b := a.browse.Report(a.browseHost()); b.Ready || !b.MissingSelection || b.Target != "" {
		t.Fatal("fell back to parent", b)
	}
	click("使用当前目录")
	if b := a.browse.Report(a.browseHost()); !b.Ready || b.Target != repo {
		t.Fatal("explicit parent", b)
	}
	click("按名称过滤文件夹")
	tt.Type("missing")
	settleKeyboard(tt)
	if !tt.HasText("没有匹配的文件夹") || a.browse.Report(a.browseHost()).Ready {
		t.Fatal("missing filter empty state", tt.Texts())
	}
	n := len(a.commands.order)
	click("打开")
	if len(a.commands.order) != n {
		t.Fatal("zero match opened the parent")
	}
	click("清除文件夹过滤")
	click("按名称过滤文件夹")
	tt.Type("mobile")
	settleKeyboard(tt)
	if b := a.browse.Report(a.browseHost()); b.Selected != "mobile-test" || !b.Ready {
		t.Fatal("no unique selection", b)
	}
	n = len(a.commands.order)
	tt.Key(0, ui.KeyEnter)
	settleKeyboard(tt)
	if len(a.commands.order) != n+1 {
		t.Fatal("enter must issue exactly one command")
	}
	r := wait(a.commands.order[n])
	settleKeyboard(tt)
	if r.CommandID != "repo.browse" || r.Status != "completed" || filepath.Base(a.browse.Report(a.browseHost()).Path) != "mobile-test" || a.current() != nil || !tt.HasText("没有可见的子文件夹") {
		t.Fatal(r.CommandID, r.Status, a.error, tt.Texts())
	}
}

func TestRepositoryBrowserKeyboardSortAndAddress(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	t.Setenv("HOME", repo)
	for i := 0; i < 55; i++ {
		if err := os.Mkdir(filepath.Join(repo, fmt.Sprintf("Project-%02d", i)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	r := a.ExecuteUICommand(a.pageExportRequest("repo.open", cmdexec.Args{}))
	if r.Status == "accepted" {
		r = wait(r.RequestID)
	}
	if r.Status != "completed" {
		t.Fatal(r.Error)
	}
	tt := ui.NewTester(a.browseView, 710, 435)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
	}
	click("按名称过滤文件夹")
	tt.Type("Project")
	settleKeyboard(tt)
	tt.Key(0, ui.KeyDown)
	settleKeyboard(tt)
	if a.browse.Report(a.browseHost()).Selected != "Project-00" {
		t.Fatal("down", a.browse.Report(a.browseHost()).Selected)
	}
	tt.Key(0, ui.KeyDown)
	settleKeyboard(tt)
	tt.Key(0, ui.KeyUp)
	settleKeyboard(tt)
	click("目录排序")
	if err := tt.ChooseMenuItem("名称降序"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	rect, ok := tt.Find("Project-00")
	if a.browse.Report(a.browseHost()).Selected != "Project-00" || !ok || rect.H == 0 || rect.Y+rect.H > 406 {
		t.Fatal("selection offscreen", rect, a.browse.Report(a.browseHost()).Selected)
	}
	click("仓库目录")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("relative")
	settleKeyboard(tt)
	if !tt.HasText("仓库目录须为绝对路径") || !tt.HasText("仍在浏览") || a.browse.Report(a.browseHost()).Ready {
		t.Fatal(tt.Texts())
	}
	click("恢复地址")
	if !a.browse.Report(a.browseHost()).Ready || a.browse.Report(a.browseHost()).Address != repo {
		t.Fatal("restore lost selection", a.error)
	}
}

func TestCatalogReviewOutsideArchiveAndStatus(t *testing.T) {
	a, entry, source := draftCatalogFixture(t)
	installCatalogPanelFixture(t, a)
	catalogRun(t, a, "catalog.select", map[string]any{"repository": entry})
	tt := ui.NewTester(a.managementView, 1080, 700)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
	}
	if !tt.HasText("已打开") {
		t.Fatal(tt.Texts())
	}
	catalogRun(t, a, "catalog.filter", map[string]any{"mode": "favorites", "query": "no-matches"})
	settleKeyboard(tt)
	if !tt.HasText("筛选外") {
		t.Fatal(tt.Texts())
	}
	n := len(a.commands.order)
	click("归档条目")
	if len(a.commands.order) != n || len(tt.Menu()) != 0 {
		t.Fatal("outside target can be archived")
	}
	click("显示此项")
	if a.catalog.panel.Query != "" || a.catalog.panel.Selected != source || len(a.catalogEntries()) == 0 {
		t.Fatal("reveal changed source", a.error)
	}
	click("归档条目")
	label := "归档并关闭 1 个已打开的来源"
	if !slices.Contains(tt.Menu(), label) {
		t.Fatal(tt.Menu())
	}
	tt.CloseMenu()
	settleKeyboard(tt)
	if a.catalog.store.Snapshot().Entries[entry].Archived || a.current() == nil {
		t.Fatal("cancel closed active repository")
	}
	click("归档条目")
	if err := tt.ChooseMenuItem(label); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if !a.catalog.store.Snapshot().Entries[entry].Archived || a.current() != nil || !tt.HasText("恢复条目") {
		t.Fatal("archive did not complete", a.error, tt.Texts())
	}
	if _, ok := tt.Find("关闭仓库"); ok {
		t.Fatal("closed source still has close action")
	}
	click("恢复条目")
	if a.current() != nil || a.catalog.store.Snapshot().Entries[entry].Archived {
		t.Fatal("restore reopened repo")
	}
}

func TestCatalogReviewProfileSearchAndConfirmation(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	if err := a.catalogUpdate(func(c *repocatalog.Catalog) error {
		c.Executions["other"] = repocatalog.ExecutionProfile{ID: "other", Name: "Remote", Backend: repocatalog.SSHGit, Adapter: "ssh-helper", Git: "/other/git", Python: "/other/python"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	installCatalogPanelFixture(t, a)
	pick := func(id string) {
		catalogRun(t, a, "catalog.profile.select", map[string]any{"kind": "execution", "target": id})
	}
	catalogRun(t, a, "catalog.section", map[string]any{"mode": "executions"})
	pick("test-execution")
	tt := ui.NewTester(a.managementView, 1070, 732)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
	}
	click("搜索仓库")
	tt.Type("/shared/git")
	settleKeyboard(tt)
	if tt.HasText("筛选外") || tt.HasText("没有匹配的配置") {
		t.Fatal(tt.Texts())
	}
	click("删除配置")
	if !strings.Contains(strings.Join(tt.Menu(), " "), "/shared/git") {
		t.Fatal(tt.Menu())
	}
	pick("other")
	settleKeyboard(tt)
	_ = tt.ChooseMenuItem("确认删除此配置")
	settleKeyboard(tt)
	check := func(id string) bool { _, ok := a.catalog.store.Snapshot().Executions[id]; return ok }
	if !check("other") || !check("test-execution") {
		t.Fatal("stale confirmation deleted a profile")
	}
	click("显示此项")
	click("删除配置")
	tt.CloseMenu()
	settleKeyboard(tt)
	if !check("other") {
		t.Fatal("cancel removed profile")
	}
	click("删除配置")
	if err := tt.ChooseMenuItem("确认删除此配置"); err != nil {
		t.Fatal(err)
	}
	if check("other") || !check("test-execution") {
		t.Fatal("wrong profile removed", a.error)
	}
	catalogRun(t, a, "catalog.section", map[string]any{"mode": "connections"})
	catalogRun(t, a, "catalog.filter", map[string]any{"query": "2222"})
	settleKeyboard(tt)
	if tt.HasText("没有匹配的配置") || !tt.HasText("Test") {
		t.Fatal("port missing", tt.Texts())
	}
}

func TestCatalogReviewDraftAndOrdering(t *testing.T) {
	a, entry, _ := draftCatalogFixture(t)
	installCatalogPanelFixture(t, a)
	catalogRun(t, a, "catalog.draft", map[string]any{"repository": entry, "path": "/new-project", "name": "New name"})
	catalogRun(t, a, "catalog.filter", map[string]any{"sort": "custom"})
	tt := ui.NewTester(a.managementView, 1030, 670)
	settleKeyboard(tt)
	if !tt.HasText("打开已保存版本") || !tt.HasText("已保存来源") || !tt.HasText("未保存") || !tt.HasText("组内没有其他可见条目") {
		t.Fatal(tt.Texts())
	}
	before := len(a.commands.order)
	for _, label := range []string{"上移仓库", "下移仓库"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
	}
	if len(a.commands.order) != before || a.managementError != "" || a.catalogInteractionError() != "" {
		t.Fatal("disabled controls fired", a.error)
	}
}

func TestConnectionSSHZoomAndProbeWithoutPath(t *testing.T) {
	a, _, wait := appSSHFixture(t)
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
	auxiliaryRun(t, a, "repo.draft", cmdexec.Args{Target: "ssh", Fields: []cmdexec.FormField{{Name: "host", Value: "host-a"}, {Name: "port", Value: "99999"}, {Name: "path", Value: "relative"}, {Name: "adapter", Value: "ssh-helper"}}})
	tt := ui.NewTester(func(c *ui.Context) { c.SetZoom(1.5); a.sshOpenView(c) }, 900, 546)
	settleKeyboard(tt)
	for _, label := range []string{"取消", "打开", "测试连接"} {
		r, ok := tt.Find(label)
		if !ok || r.H < 10 || r.Y+r.H > 546 {
			t.Fatal(label, r)
		}
	}
	if !tt.HasText("1–65535") {
		t.Fatal(tt.Texts())
	}
	auxiliaryRun(t, a, "repo.draft", cmdexec.Args{Target: "ssh", Fields: []cmdexec.FormField{{Name: "port", Value: ""}, {Name: "adapter", Value: "ssh-native"}}})
	settleKeyboard(tt)
	if !tt.HasText("远程仓库须为绝对路径") {
		t.Fatal(tt.Texts())
	}
	n := len(a.commands.order)
	if err := tt.Click("测试连接"); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) != n+1 {
		t.Fatal("probe blocked by unrelated path")
	}
	result := wait(a.commands.order[n])
	if result.Status != "completed" || result.CommandID != "repo.ssh.probe" || sshForm(a).Path != "relative" || a.current() != nil {
		t.Fatal(result.Status, result.Error, sshForm(a).Path)
	}
}
