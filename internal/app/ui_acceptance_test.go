package app

import (
	"fmt"
	"strings"
	"testing"
	"xggit/internal/colors"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestRepositoryOverflowKeepsAppActionsInsideWindow(t *testing.T) {
	for _, width := range []int{757, 1000, 1380} {
		a := navFixture()
		a.colors = colors.New("", nil)
		for i := 0; i < 8; i++ {
			path := fmt.Sprintf("/repo-%d-with-a-long-descriptive-name", i)
			repo := &gitread.Repo{Path: path, Common: path + "/.git"}
			a.sessions.Append(&session{repo: repo, pages: workspacenav.Of(newPage(repo, "history", "history"))})
		}
		tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.titleBarView(c, float32(width)) }, width, 100)
		tt.SetTitleBar(ui.TitleBar{Left: 69, Height: 32})
		for _, label := range []string{"打开", "快速跳转", "应用菜单"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 69 || r.X+r.W > float32(width) {
				t.Fatalf("width=%d %s outside header: %v found=%v", width, label, r, ok)
			}
		}
		if width < 1380 {
			if err := tt.Click("repo"); err != nil {
				t.Fatal(err)
			}
			if len(tt.Menu()) < a.sessions.Len() {
				t.Fatalf("width=%d missing compact repository menu: %v", width, tt.Menu())
			}
			continue
		}
		first, found := tt.Find("repo")
		if !found {
			t.Fatal("wide header did not show the selected repository")
		}
		tt.Scroll(first.X+first.W/2, first.Y+first.H/2, 5000, 0)
		const last = "repo-7-with-a-long-descriptive-name"
		r, ok := tt.Find(last)
		close, _ := tt.Find("打开")
		if !ok || r.X < 69 || r.X+r.W > close.X {
			t.Fatalf("scrolling did not reveal the last repository: %v, close=%v", r, close)
		}
		if err := tt.Click(last); err != nil {
			t.Fatal(err)
		}
		if a.sessions.Index() != a.sessions.Len()-1 || len(tt.Menu()) != 0 {
			t.Fatalf("wide repo tab did not directly activate its repository: selected=%d menu=%v", a.sessions.Index(), tt.Menu())
		}
	}
}
func TestSettingsActionsStayInsideShortWindow(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		for _, height := range []int{360, 480, 650} {
			a := &App{prefs: defaults()}
			installSettingsViewFixture(a)
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(colors.Theme("")); a.settingsView(c) }, 757, height)
			tt.SetLocale(locale)
			labels := []string{"保存", "取消"}
			if locale == "en" {
				labels = []string{"Save", "Cancel"}
			}
			area, _ := tt.Find(map[bool]string{true: "Reading settings options", false: "阅读设置选项"}[locale == "en"])
			preset, _ := tt.Find(map[bool]string{true: "History limit presets", false: "加载上限预设"}[locale == "en"])
			if preset.X+preset.W > area.X+area.W-8 {
				t.Fatal("settings input overlaps scrollbar gutter", preset, area)
			}
			for _, label := range labels {
				r, ok := tt.Find(label)
				if !ok || r.Y < 0 || r.Y+r.H > float32(height) {
					t.Fatalf("%s height=%d %s inaccessible: %v", locale, height, label, r)
				}
			}
		}
	}
}

func TestNarrowFileListPrioritizesNames(t *testing.T) {
	a := &App{prefs: defaults()}
	p := newPage(&gitread.Repo{}, "history", "history")
	a.sessions = workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})
	p.files = p.files.WithFiles([]gitread.File{{Path: "build-functions.sh", Status: "M", Stats: &gitread.LineStats{Added: 4, Deleted: 4}}}, p.Mode() == 1)
	p.files = p.files.Arranged(p.Mode() == 1, true)
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 180, 300)
	tt.Frame()
	if tt.HasText("行数") {
		t.Fatal("narrow list kept count column")
	}
	r, ok := tt.Find("build-functions.sh")
	if !ok || r.W < 65 {
		t.Fatal("name still crowded", r)
	}
	tt.SetSize(300, 300)
	tt.Frame()
	if tt.HasText("行数") || !tt.HasText("+4") || !tt.HasText("−4") {
		t.Fatal("wider list did not restore inline counts")
	}
}

func TestReadingLayoutMatrixKeepsControlsReachable(t *testing.T) {
	for _, theme := range []string{"", "gitweb"} {
		for _, locale := range []string{"zh-Hans", "en"} {
			for _, font := range []float32{11, 18, 30} {
				for _, width := range []int{757, 1380} {
					for _, height := range []int{380, 700} {
						a := navFixture()
						a.colors = colors.New(theme, nil)
						a.prefs.FontSize = font
						a.prefs.Language = locale
						s := a.current()
						p := s.current()
						for i := 0; i < 50; i++ {
							co := gitread.Commit{OID: fmt.Sprintf("%040x", i+1), Message: fmt.Sprintf("History subject %d", i)}
							if i < 49 {
								co.Parents = []string{fmt.Sprintf("%040x", i+2)}
							}
							p.timeline = p.timeline.WithCommits(append(p.timeline.Commits(), co))
						}
						p.timeline = p.timeline.WithGraph(graph.Build(p.timeline.Commits(), nil))
						p.installPageState(p.WithCommit(p.timeline.Commits()[0]))
						p.timeline = p.timeline.Adding(p.CommitID())
						p.timeline = p.timeline.WithRow(0)
						p.installPageState(p.WithComparison(gitread.Comparison{Old: p.timeline.ID(1), New: p.CommitID()}))
						p.files = p.files.WithFiles([]gitread.File{{Path: "src/long-directory/source_file.go", Status: "M", Stats: &gitread.LineStats{Added: 4, Deleted: 4}}}, p.Mode() == 1)
						p.files = p.files.Arranged(p.Mode() == 1, true)
						setFileIdentity(p, p.files.Files()[0])
						setBodySourceFixture(p, textCode(p.CurrentPath(), []byte("package demo\n"+strings.Repeat("// a readable source line\n", 40))))
						p.installPageState(p.WithPreview(1))
						installFileBodyFixture(p)
						tt := ui.NewTester(a.view, width, height)
						tt.SetLocale(locale)
						tt.SetTitleBar(ui.TitleBar{Left: 69, Height: 32})
						tt.Frame()
						if a.prefs.History != 290 {
							t.Fatal("resize rewrote preferred history height", a.prefs.History)
						}
						labels := []string{"历史搜索", "刷新", "文件操作", "应用菜单"}
						if locale == "en" {
							labels = []string{"History search", "Refresh", "File actions", "Application menu"}
						}
						for _, label := range labels {
							r, ok := tt.Find(label)
							if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(width)+1 || r.Y+r.H > float32(height) {
								t.Fatalf("theme=%s locale=%s font=%v width=%d %s %v found=%v", theme, locale, font, width, label, r, ok)
							}
						}
					}
				}
			}
		}
	}
}
