package app

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"xggit/internal/gitread"
)

func TestEnglishCatalogCoversExplicitKeys(t *testing.T) {
	paths, _ := filepath.Glob("*.go")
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
			if name != "tr" && name != "t" {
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
	a.settingsDraft.Language = "en"
	if a.prefs.Language == "en" {
		t.Fatal("draft changed live language")
	}
	s := a.current()
	before := s.pages.At(0).queryKind
	a.applySettings()
	a.save()
	restored := &App{}
	restored.load()
	if restored.prefs.Language != "en" || s.pages.At(0).queryKind != before || !s.current().included["other"] {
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
	if got := dateTooltip(gitread.Commit{Author: "作者", Time: 100, CommitTime: 100}, time.Unix(3700, 0), "en"); !strings.Contains(got, "1 hour ago") {
		t.Fatal(got)
	}
	if got := personTooltip(gitread.Commit{Author: "作者", Email: "a@b"}, "en"); !strings.Contains(got, "Author: 作者 <a@b>") {
		t.Fatal(got)
	}
	for _, theme := range []string{"", "gitweb"} {
		a.theme = appTheme(theme)
		auxiliaryRun(t, a, "navigation.open", uiCommandArgs{})
		tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); a.paletteView(c) }, 500, 500)
		tt.SetLocale("en")
		if !tt.HasText("Repository") && !tt.HasText("History") {
			t.Fatal(tt.Texts())
		}
		a.palette = false
	}
}

func TestEnglishReadingSurfacesAtCompactWidth(t *testing.T) {
	for _, theme := range []string{"", "gitweb"} {
		a := navFixture()
		a.prefs.Language = "en"
		a.prefs.Theme = theme
		a.theme = appTheme(theme)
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
