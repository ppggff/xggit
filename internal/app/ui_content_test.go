package app

import (
	"strings"
	"testing"
	"xggit/internal/feature/navigator"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestHistoryLimitFieldEditingAndPresets(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	for _, locale := range []string{"zh-Hans", "en"} {
		a := &App{prefs: defaults()}
		a.prefs.Language = locale
		installSettingsViewFixture(a)
		tt := ui.NewTester(a.settingsView, 520, 700)
		tt.SetLocale(locale)
		if err := tt.Click(localize(locale, "仓库与加载")); err != nil {
			t.Fatal(err)
		}
		tt.Frame()

		limit, ok := tt.Find(localize(locale, "自动加载提交上限"))
		cancel, _ := tt.Find(localize(locale, "取消"))
		save, _ := tt.Find(localize(locale, "保存"))
		if !ok || limit.W < 120 || limit.X+limit.W > 520 || save.Y != cancel.Y || save.Y+save.H > 700 {
			t.Fatal("settings layout overflow", locale, limit, cancel, save)
		}
		key := localize(locale, "自动加载提交上限")
		if err := tt.Click(key); err != nil {
			t.Fatal(err)
		}
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type("123456789")
		if settingsForm(a).AutoHistoryLimit != 123456789 {
			t.Fatal("custom limit lost", settingsForm(a))
		}
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type("invalid")
		if err := tt.Click(localize(locale, "保存")); err != nil {
			t.Fatal(err)
		}
		if !a.settings.State.Open() || a.prefs.AutoHistoryLimit != 100000 {
			t.Fatal("invalid input saved")
		}
		if err := tt.Click(localize(locale, "加载上限预设")); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(localize(locale, "无限")); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click(localize(locale, "保存")); err != nil {
			t.Fatal(err)
		}
		a.load()
		if a.settings.State.Open() || a.prefs.AutoHistoryLimit != -1 {
			t.Fatal("preset did not save")
		}
	}
}
func TestNavigatorCompactRowsKeepSearchAndDisambiguation(t *testing.T) {
	a := navFixture()
	s := a.current()
	co := gitread.Commit{OID: strings.Repeat("b", 40), Message: "Fix reader", Author: "Alice"}
	s.pages.At(0).timeline = s.pages.At(0).timeline.WithCommits([]gitread.Commit{co})
	source := a.navigatorSources()
	var commit navCandidate
	for _, v := range source {
		if v.Kind == "commit" {
			commit = v
		}
	}
	if got := a.navigatorSubtitle(commit, s); got != "Alice" {
		t.Fatal(got)
	}
	rows, _ := rankNavigator(source, co.OID, "提交")
	if len(rows) != 1 {
		t.Fatal("complete hash no longer searchable")
	}
	other := &session{repo: &gitread.Repo{Common: "/other/repo/.git", Path: "/other/repo"}}
	if other.current() == nil {
		other.pages = workspacenav.Of(newPage(other.repo, "history", "history"))
	}
	if got := a.navigatorSubtitle(commit, other); !strings.Contains(got, s.repo.Path) {
		t.Fatal("cross repo context lost", got)
	}
	for _, v := range source {
		if v.Kind == "branch" && !strings.Contains(a.navigatorSubtitle(v, s), "已隐藏") {
			t.Fatal("hidden state lost")
		}
	}
	if navigator.ShowsKind("标签", "") || !navigator.ShowsKind("全部", "") || navigator.ShowsKind("全部", "> refresh") {
		t.Fatal("category redundancy")
	}
}
func TestPreviewCapabilitiesRetainVersionAndComparison(t *testing.T) {
	a := &App{prefs: defaults()}
	p := newPage(&gitread.Repo{}, "history", "history")
	p.installPageState(p.WithPath("readme.MD"))
	setBodySourceFixture(p, textCode(p.CurrentPath(), []byte("# Hello")))
	installMarkdownViewFixture(p)
	if !p.fileBody.CanPreview(p.CurrentPath(), p.md != nil) {
		t.Fatal("markdown preview removed")
	}
	p.installPageState(p.WithPath("main.go"))
	if p.fileBody.CanPreview(p.CurrentPath(), p.md != nil) {
		t.Fatal("plain code has rendered preview")
	}
	p.installPageState(p.WithCommit(gitread.Commit{OID: strings.Repeat("a", 40), Parents: []string{strings.Repeat("b", 40)}}))
	p.installPageState(p.WithComparison(gitread.Comparison{Old: p.ParentAt(0), New: p.CommitID()}))
	if strings.Contains(comparisonLabel(a, p), "→") {
		t.Fatal("ordinary parent repeated")
	}
	{
		updatedComparison := p.Comparison()
		updatedComparison.Old, updatedComparison.New = p.Comparison().New, p.Comparison().Old
		p.installPageState(p.WithComparison(updatedComparison))
	}
	if !strings.Contains(comparisonLabel(a, p), "→") {
		t.Fatal("reversed comparison hidden")
	}
	{
		updatedComparison := p.Comparison()
		updatedComparison.Old, updatedComparison.New = p.Comparison().New, p.Comparison().Old
		p.installPageState(p.WithComparison(updatedComparison))
	}
	p.installPageState(p.WithKind("compare"))
	if !strings.Contains(comparisonLabel(a, p), "→") {
		t.Fatal("comparison direction hidden")
	}
	p.installPageState(p.WithKind("history"))
	{
		updatedCommit := p.Commit()
		updatedCommit.Parents = append(p.Commit().Parents, strings.Repeat("c", 40))
		p.installPageState(p.WithCommit(updatedCommit))
	}
	if !strings.Contains(comparisonLabel(a, p), "→") {
		t.Fatal("merge base hidden")
	}
}

func TestReferenceScopeIsNotACondition(t *testing.T) {
	a := navFixture()
	s := a.current()
	p := s.pages.At(0)
	tt := ui.NewTester(func(c *ui.Context) {
		a.bindClipboard(c)
		ui.Column(c).Fill().Children(func() { a.historyView(c, s, p) })
	}, 500, 300)
	if tt.HasText("当前筛选条件") || tt.HasText("条件 · 2") {
		t.Fatal("scope alone used a condition row or count")
	}
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("路径与日期…"); err != nil {
		t.Fatal(err, tt.Menu(), tt.Texts(), a.error)
	}
	if !p.timeline.FiltersOpen() || len(s.current().timeline.Included()) != 1 || len(s.current().timeline.Hidden()) != 1 {
		t.Fatal("filter entry changed scope")
	}
	scope, _ := historyScope(s, "zh-Hans")
	if tt.HasText(scope) {
		t.Fatal("scope repeated beside a visible sidebar")
	}
	a.prefs.SidebarHidden = true
	tt.Frame()
	if err := tt.Click(scope); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("显示：other", "复制条件"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != "other" {
		t.Fatal("condition did not copy canonical ref")
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Path = "src"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Path = "src"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	tt.Frame()
	if err := tt.Click("路径：src"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("focused-path")
	if !p.timeline.FiltersOpen() || p.timeline.Draft().Filter().Path != "focused-path" {
		t.Fatal("condition did not focus actual path input", p.timeline.Draft().Filter().Path)
	}

}

func TestFilterChipsFocusEditableFields(t *testing.T) {
	for _, width := range []int{600, 1000} {
		a := navFixture()
		s := a.current()
		p := s.pages.At(0)
		p.timeline = p.timeline.WithQuery(gitread.Query{Kind: "作者", Text: "Alice", Path: "src", Since: "2026-01-01"})
		p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithKind("作者").WithText("Alice"))
		tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, width, 500)
		for _, field := range []struct {
			label string
			value func() string
		}{{"路径：src", func() string { return p.timeline.Draft().Filter().Path }}, {"起始：2026-01-01", func() string { return p.timeline.Draft().Filter().Since }}, {"作者：Alice", func() string { return p.timeline.Draft().Text() }}} {
			if err := tt.Click(field.label); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type("edited")
			if field.value() != "edited" {
				t.Fatal("chip focused wrong field", width, field.label, field.value())
			}
		}
	}
}
