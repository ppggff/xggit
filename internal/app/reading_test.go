package app

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"xggit/internal/feature/blame"
	"xggit/internal/feature/history"
	"xggit/internal/filelist"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"

	"xggit/internal/gitread"
)

func TestSettingsDraftNotPersistedUntilApply(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := &App{prefs: defaults()}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.Font = "changed-font" })
	editForm(a, func(f *preferences.Form) { f.FontSize = 19 })
	editForm(a, func(f *preferences.Form) { f.TabSize = 8 })
	editForm(a, func(f *preferences.Form) { f.Wrap = true })
	showSettings(a, false) // Esc/Cancel dismisses without applying.
	a.save()               // Includes normal application-exit saving.
	data, err := os.ReadFile(prefPath())
	if err != nil {
		t.Fatal(err)
	}
	var saved prefs
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Font != "monospace" || saved.FontSize != 13 || saved.Wrap {
		t.Fatal("dismissed draft leaked into saved preferences")
	}
	installSettingsViewFixture(a)
	if settingsForm(a).Font != "monospace" {
		t.Fatal("reopening retained dismissed draft")
	}
	editForm(a, func(f *preferences.Form) { f.FontSize = 19 })
	a.prefs.Files = 333 // Applying reading settings must retain unrelated changes.
	a.applySettings()
	a.save()
	a.load()
	if a.prefs.FontSize != 19 || a.prefs.Files != 333 {
		t.Fatal("apply failed or overwrote unrelated preferences")
	}
}
func TestCompressedTreeRetainsFileIdentity(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	p.files = p.files.WithFiles([]gitread.File{{Path: "src/backend/kv/a.go", Status: "M"}, {Path: "src/backend/kv/b.go", Status: "D"}, {Path: "docs/manual/readme.md"}}, p.Mode() == 1)
	p.files = p.files.Arranged(p.Mode() == 1, true)
	if !reflect.DeepEqual(p.files.Tree().Roots(), []string{"src/backend/kv", "docs/manual"}) {
		t.Fatal(p.files.Tree().Roots())
	}
	if p.files.Tree().Label(p.files.Tree().Roots()[0]) != "src/backend/kv" || p.files.Tree().Label("src/backend/kv/a.go") != "a.go" {
		t.Fatal(p.files.Tree().Label("src/backend/kv/a.go"))
	}
	if f, _ := p.files.Listed("src/backend/kv/b.go"); f.Status != "D" {
		t.Fatal("lost original file identity")
	}
	p.files = p.files.WithOptions(filelist.LayoutChange(true, false).Apply(p.files.Options()))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	if len(p.files.Tree().Roots()) != 3 || p.files.HasFolders() || p.files.Tree().Label("src/backend/kv/a.go") != "src/backend/kv/a.go" {
		t.Fatal("flat list changed identity")
	}
	p.files = p.files.WithOptions(filelist.LayoutChange(false, false).Apply(p.files.Options()))
	p.files = p.files.WithOptions(p.files.Options().WithFilter("a.go"))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	if len(p.files.Tree().Roots()) != 1 || p.files.Tree().Roots()[0] != "src/backend/kv" || p.files.Tree().FileCount() != 1 {
		t.Fatal("filter broke compression")
	}
}
func TestRemoveAppliedConditionPreservesActionAndOtherScopes(t *testing.T) {
	s := &session{}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().sidebar = s.current().sidebar.WithFilter("backup")
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{"refs/heads/topic": true})
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{"refs/heads/old": true})
	s.current().timeline = s.current().timeline.WithReferenceMode("selected")
	p := s.current()
	p.timeline = p.timeline.WithQuery(gitread.Query{Kind: "作者", Text: "Alice", Path: "src", Since: "2025-01-01"})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithKind("提交 ID / 引用").WithText("abc123"))
	conditions := p.timeline.PageFilters(p.Kind(), english.Text(nil))
	if len(conditions) != 5 {
		t.Fatal(conditions)
	}
	next := history.WithoutConditions(p.timeline.Query(), p.Kind() == pagekind.File, "text")
	if next.Text != "" || p.timeline.Query().Text != "Alice" || p.timeline.Draft().Text() != "abc123" || next.Path != "src" {
		t.Fatal("cleared action or unrelated query")
	}
	if same := history.WithoutConditions(next, p.Kind() == pagekind.File, "include:refs/heads/topic"); !reflect.DeepEqual(same, next) {
		t.Fatal("cleared unrelated scope")
	}
	next = history.WithoutConditions(next, p.Kind() == pagekind.File, "path")
	if next.Path != "" || next.Since == "" {
		t.Fatal("path removal leaked")
	}
}

func TestSettingsDialogCancelEscapeAndSave(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := &App{prefs: defaults()}
	installSettingsViewFixture(a)
	tt := ui.NewTester(a.settingsView, 520, 700)
	editForm(a, func(f *preferences.Form) { f.FontSize = 20 })
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if a.settings.State.Open() || a.prefs.FontSize != 13 {
		t.Fatal("escape applied draft or left dialog open")
	}
	installSettingsViewFixture(a)
	tt.Frame()
	editForm(a, func(f *preferences.Form) { f.FontSize = 21 })
	tt.Frame()
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if a.settings.State.Open() || a.prefs.FontSize != 13 {
		t.Fatal("cancel applied draft")
	}
	installSettingsViewFixture(a)
	tt.Frame()
	editForm(a, func(f *preferences.Form) { f.FontSize = 22 })
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if a.settings.State.Open() || a.prefs.FontSize != 22 {
		t.Fatal("save failed")
	}
	a.load()
	if a.prefs.FontSize != 22 {
		t.Fatal("save did not persist reading settings")
	}
}

func TestFileArrangementMenuKeepsSourceIdentity(t *testing.T) {
	a := &App{prefs: defaults()}
	p := newPage(&gitread.Repo{}, "history", "history")
	p.files = p.files.WithFiles([]gitread.File{{Path: "src/deep/a.go"}, {Path: "src/deep/b.go"}}, p.Mode() == 1)
	p.installPageState(p.WithPath("src/deep/a.go"))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	a.sessions = workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 300, 400)
	if err := tt.Click("排列"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("路径列表"); err != nil {
		t.Fatal(err)
	}
	if !p.files.Options().Flat() || len(p.files.Tree().Roots()) != 2 || p.CurrentPath() != "src/deep/a.go" {
		t.Fatal("arrangement changed file identity")
	}
	if err := tt.Click("排列"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("目录树"); err != nil {
		t.Fatal(err)
	}
	if p.files.Options().Flat() || len(p.files.Tree().Roots()) != 1 || p.files.Tree().Roots()[0] != "src/deep" {
		t.Fatal("tree was not restored")
	}
}

func TestBlameNarrowHeaderAndMetadata(t *testing.T) {
	a := &App{prefs: defaults()}
	p := newPage(&gitread.Repo{}, "blame", "blame")
	p.installPageState(p.WithPath("src/very-long-directory/历史文件/a.go"))
	p.installPageState(p.WithRevision("1234567890abcdef"))
	lines := []gitread.BlameLine{{Line: 1, OID: "1234567890abcdef", Author: "Alice", Text: "package demo"}}
	p.showBlame(blame.Target{Revision: p.SourceRevision(), Path: p.CurrentPath(), Row: -1}, blame.ContentOf(p.CurrentPath(), lines))
	s := &session{repo: p.repo, pages: workspacenav.Of(p)}
	a.sessions = workspacenav.Of(s)
	tt := ui.NewTester(func(c *ui.Context) { a.blameView(c, s, p) }, 450, 500)
	tt.Frame()
	if tt.HasText("作者") {
		t.Fatal("narrow blame retained the author column")
	}
	for _, label := range []string{"定位归因", "Blame · a.go @ 123456789"} {
		rect, ok := tt.Find(label)
		if !ok || rect.X < 0 || rect.X+rect.W > 450 {
			t.Fatalf("%s outside narrow content: %+v", label, rect)
		}
	}
}
