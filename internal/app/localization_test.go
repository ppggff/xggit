package app

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/colors"
	"xggit/internal/gitread"
	"xggit/internal/preferences"

	"github.com/egoist/mygo/ui"
)

func TestEnglishCatalogCoversExplicitKeys(t *testing.T) {
	paths, _ := filepath.Glob("*.go")
	paths = append(paths, "../uitext/catalog.go", "../feature/body/markdown_view.go", "../feature/detail/frame.go", "../feature/detail/controls.go", "../feature/detail/commit_text.go", "../feature/detail/message_view.go", "../feature/compare/controls.go", "../feature/history/applied.go", "../feature/sidebar/presentation.go", "../pagekind/title.go")
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			name := ""
			switch f := call.Fun.(type) {
			case *ast.Ident:
				name = f.Name
			case *ast.SelectorExpr:
				name = f.Sel.Name
			}
			if name != "tr" && name != "t" && !(name == "text" && path == "../pagekind/title.go") {
				return true
			}
			for _, arg := range call.Args {
				lit, ok := arg.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				key, _ := strconv.Unquote(lit.Value)
				if strings.ContainsFunc(key, func(r rune) bool { return unicode.Is(unicode.Han, r) }) && english[key] == "" {
					t.Errorf("%s missing %q", path, key)
				}
			}
			return true
		})
	}
}
func TestLanguageSettingsPreserveNavigationAndPersist(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := navFixture()
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.Language = "en" })
	if a.prefs.Language == "en" {
		t.Fatal("draft changed live language")
	}
	s := a.current()
	before := s.pages.At(0).timeline.Draft().Kind()
	a.applySettings()
	a.save()
	restored := &App{}
	restored.load()
	if restored.prefs.Language != "en" || s.pages.At(0).timeline.Draft().Kind() != before || !s.current().timeline.Included()["other"] {
		t.Fatal("language lost or navigation changed")
	}
	if a.pageTitle(s.pages.At(0)) != "History" {
		t.Fatal("history title")
	}
	p := newPage(s.repo, "筛选外 · 历史", "revision")
	if a.pageTitle(p) != "Outside scope · 历史" {
		t.Fatal("ref suffix translated", a.pageTitle(p))
	}
	data, _ := os.ReadFile(prefPath())
	var saved prefs
	if json.Unmarshal(data, &saved) != nil || saved.Language != "en" {
		t.Fatal("language not serialized")
	}
}

func TestEnglishNavigationAndRepositoryData(t *testing.T) {
	a := navFixture()
	// Test translated command matching with refresh available; availability ranking is covered separately.
	a.uiPost = func(func()) {}
	a.prefs.Language = "en"
	s := a.current()
	s.refs[0].Name = "refs/heads/历史"
	src := a.navigatorSources()
	for _, query := range []string{"> refresh", "> 刷新"} {
		rows, _ := rankNavigator(src, query, "全部")
		if len(rows) == 0 || rows[0].Item.Command != "refresh" || rows[0].Item.Title != "Refresh page" {
			t.Fatal(query, rows)
		}
	}
	found := false
	for _, v := range src {
		if v.Target == s.refs[0].Name {
			found = true
			if v.Title != "历史" {
				t.Fatal("branch translated", v.Title)
			}
		}
	}
	if !found {
		t.Fatal("missing ref")
	}
	if got := english.History("en").Date(gitread.Commit{Author: "作者", Time: 100}.WithIdentity(gitread.CommitIdentity{CommitTime: 100}), time.Unix(3700, 0)); !strings.Contains(got, "1 hour ago") {
		t.Fatal(got)
	}
	if got := english.History("en").Person(gitread.Commit{Author: "作者"}.WithIdentity(gitread.CommitIdentity{Email: "a@b"})); !strings.Contains(got, "Author: 作者 <a@b>") {
		t.Fatal(got)
	}
	for _, theme := range []string{"", "gitweb"} {
		a.colors = colors.New(theme, nil)
		auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
		tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.paletteView(c) }, 500, 500)
		tt.SetLocale("en")
		if !tt.HasText("Repository") && !tt.HasText("History") {
			t.Fatal(tt.Texts())
		}
		a.navigator = a.navigator.WithOpen(false)
	}
}

func TestEnglishReadingSurfacesAtCompactWidth(t *testing.T) {
	for _, theme := range []string{"", "gitweb"} {
		a := navFixture()
		a.prefs.Language = "en"
		a.prefs.Theme = theme
		a.colors = colors.New(theme, nil)
		tt := ui.NewTester(a.view, 800, 650)
		tt.SetLocale("en")
		for _, label := range []string{"History", "Search", "Application menu", "Commit"} {
			if !tt.HasText(label) {
				t.Fatalf("%s missing %s: %v", theme, label, tt.Texts())
			}
		}
		installSettingsViewFixture(a)
		tt.Frame()
		if !tt.HasText("Save") || !tt.HasText("Language / 语言") {
			t.Fatal(tt.Texts())
		}
	}
}

func TestEnglishCommitAndInlineComments(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	s := a.current()
	wait(collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "toggle"}))
	line, err := discussionContent(p).Line("new", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	const userText = "评论已撤回"
	actor := collaboration.Actor{ID: "fixture", Name: "代码审阅", Kind: "user"}
	state := a.collaboration.store.Snapshot()
	state.Threads["commit-thread"] = collaboration.Thread{
		ID: "commit-thread", Space: a.collaborationSpace(s), Root: "commit-comment",
		Anchor: collaborationAnchor(p), Revision: 1, Resolved: true,
	}
	state.Comments["commit-comment"] = collaboration.Comment{
		ID: "commit-comment", Thread: "commit-thread", Actor: actor, Revision: 1, Retracted: true,
	}
	state.Threads["line-thread"] = collaboration.Thread{
		ID: "line-thread", Space: a.collaborationSpace(s), Root: "line-comment", Anchor: line, Revision: 1,
	}
	state.Comments["line-comment"] = collaboration.Comment{
		ID: "line-comment", Thread: "line-thread", Body: userText, Actor: collaboration.Actor{ID: "local-user", Kind: "user", Name: "你"}, Revision: 1,
	}
	if err := a.collaboration.store.Commit(state.Revision, state); err != nil {
		t.Fatal(err)
	}
	panel := anchorEditor(line)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "expand", Target: panel, Status: "true"})
	before := a.collaboration.store.Snapshot()
	commit := ui.NewTester(func(c *ui.Context) { a.collaborationView(c, s, p, true) }, 850, 480)
	diff := ui.NewTester(func(c *ui.Context) { a.fileView(c, s, p) }, 1000, 720)
	assertLabels := func(tt *ui.Tester, labels ...string) {
		t.Helper()
		for _, label := range labels {
			if _, ok := tt.Find(label); !ok {
				t.Errorf("missing %q: %v", label, tt.Texts())
			}
		}
	}

	a.prefs.Language = "en"
	commit.SetLocale("en")
	diff.SetLocale("en")
	assertLabels(commit, "Commit comments · Threads: 1", "Resolved", "Comment retracted", "Restore comment", actor.Name)
	assertLabels(diff, "New L1 · Threads: 1", "Comment list", "You", userText)

	a.prefs.Language = "zh-Hans"
	commit.SetLocale("zh-Hans")
	diff.SetLocale("zh-Hans")
	assertLabels(commit, "提交评论 · 1 个话题", "已解决", "评论已撤回", "恢复评论", actor.Name)
	assertLabels(diff, "新 L1 · 1 个话题", "评论列表", "你", userText)
	if after := a.collaboration.store.Snapshot(); !reflect.DeepEqual(after, before) || !p.notes.Open() || !p.notes.Expanded(panel) {
		t.Fatal("changing the locale changed comments or panel visibility")
	}
}
