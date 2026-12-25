package app

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"xggit/internal/blameread"
	"xggit/internal/blamestate"
	"xggit/internal/filelist"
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
	p.files = []gitread.File{{Path: "src/backend/kv/a.go", Status: "M"}, {Path: "src/backend/kv/b.go", Status: "D"}, {Path: "docs/manual/readme.md"}}
	p.buildTree()
	if !reflect.DeepEqual(p.roots, []string{"src/backend/kv", "docs/manual"}) {
		t.Fatal(p.roots)
	}
	if p.treeLabels[p.roots[0]] != "src/backend/kv" || p.treeLabels["src/backend/kv/a.go"] != "a.go" {
		t.Fatal(p.treeLabels)
	}
	if p.fileMap["src/backend/kv/b.go"].Status != "D" {
		t.Fatal("lost original file identity")
	}
	p.fileOptions = filelist.LayoutChange(true, false).Apply(p.fileOptions)
	p.buildTree()
	if len(p.roots) != 3 || len(p.children) != 0 || p.treeLabels["src/backend/kv/a.go"] != "src/backend/kv/a.go" {
		t.Fatal("flat list changed identity")
	}
	p.fileOptions = filelist.LayoutChange(false, false).Apply(p.fileOptions)
	p.fileOptions = p.fileOptions.WithFilter("a.go")
	p.buildTree()
	if len(p.roots) != 1 || p.roots[0] != "src/backend/kv" || len(p.fileMap) != 1 {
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
	s.current().included = map[string]bool{"refs/heads/topic": true}
	s.current().hidden = map[string]bool{"refs/heads/old": true}
	s.current().referenceMode = "selected"
	p := s.current()
	p.query = gitread.Query{Kind: "作者", Text: "Alice", Path: "src", Since: "2025-01-01"}
	p.draft = p.draft.WithKind("提交 ID / 引用").WithText("abc123")
	conditions := historyConditions(s, p)
	if len(conditions) != 5 {
		t.Fatal(conditions)
	}
	next := withoutHistoryConditions(p, p.query, "text")
	if next.Text != "" || p.query.Text != "Alice" || p.draft.Text() != "abc123" || next.Path != "src" {
		t.Fatal("cleared action or unrelated query")
	}
	if same := withoutHistoryConditions(p, next, "include:refs/heads/topic"); !reflect.DeepEqual(same, next) {
		t.Fatal("cleared unrelated scope")
	}
	next = withoutHistoryConditions(p, next, "path")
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
	p.files = []gitread.File{{Path: "src/deep/a.go"}, {Path: "src/deep/b.go"}}
	p.currentPath = "src/deep/a.go"
	p.buildTree()
	a.sessions = workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 300, 400)
	if err := tt.Click("排列"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("路径列表"); err != nil {
		t.Fatal(err)
	}
	if !p.fileOptions.Flat() || len(p.roots) != 2 || p.currentPath != "src/deep/a.go" {
		t.Fatal("arrangement changed file identity")
	}
	if err := tt.Click("排列"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("目录树"); err != nil {
		t.Fatal(err)
	}
	if p.fileOptions.Flat() || len(p.roots) != 1 || p.roots[0] != "src/deep" {
		t.Fatal("tree was not restored")
	}
}

func TestBlameNarrowHeaderAndMetadata(t *testing.T) {
	a := &App{prefs: defaults()}
	p := newPage(&gitread.Repo{}, "blame", "blame")
	p.currentPath = "src/very-long-directory/历史文件/a.go"
	p.sourceRev = "1234567890abcdef"
	lines := []gitread.BlameLine{{Line: 1, OID: "1234567890abcdef", Author: "Alice", Text: "package demo"}}
	p.showBlame(blamestate.Target{Revision: p.sourceRev, Path: p.currentPath, Row: -1}, blamestate.Content{Lines: lines, Tokens: blameread.Tokens(p.currentPath, lines)})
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
