package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/search"
	"xggit/internal/searchread"
	"xggit/internal/searchterm"
	"xggit/internal/workspacenav"

	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func TestSearchContextRejectsChangedFile(t *testing.T) {
	hit := gitread.Match{Line: 2, Text: "target"}
	if lines, err := searchread.ContextLines([]byte("before\ntarget\nafter\n"), hit); err != nil || len(lines) != 3 {
		t.Fatal(lines, err)
	}
	for _, data := range []string{"before\nchanged\n", "short"} {
		if _, err := searchread.ContextLines([]byte(data), hit); err == nil {
			t.Fatal("stale content accepted")
		}
	}
}
func TestHistoryDisplayHighlightUsesAppliedQuery(t *testing.T) {
	p := newPage(nil, "", "history")
	p.timeline = p.timeline.WithQuery(gitread.Query{Kind: "提交信息", Text: "a.b"})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("other").WithRegexp(true))
	ranges := func(text, field string) [][]int {
		if r := p.historyMatchers.Field(p.timeline, field); r != nil {
			return r.FindAllStringIndex(text, -1)
		}
		return nil
	}
	if len(ranges("A.B axb", "subject")) != 1 || len(ranges("a.b", "author")) != 0 {
		t.Fatal("draft or wrong field")
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Regexp = true
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	if len(ranges("A.B axb", "subject")) != 2 {
		t.Fatal("POSIX ERE display")
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Kind = "代码变更"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	if len(ranges("a.b", "subject")) != 0 {
		t.Fatal("pickaxe decorated unrelated subject")
	}
	if searchterm.Matcher("[", true) != nil {
		t.Fatal("invalid expression")
	}
}
func TestSavedRenderedPreviewRestoredAfterRealFileLoad(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false"}, args...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.test", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.test")
		if b, e := c.CombinedOutput(); e != nil {
			t.Fatalf("%v %s", e, b)
		}
	}
	git("init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Heading\n\n**text**\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "preview")
	r, err := gitread.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	saved := savedPage{CurrentPath: "README.md", SourceRev: r.Head, Mode: 1, Preview: 2, Comparison: gitread.Comparison{New: r.Head}}
	for _, wrong := range []bool{false, true} {
		p := newPage(r, "file", "compare")
		applyPageInputs(p, saved)
		if wrong {
			p.detail.Next().Reading.CurrentPath = "other.md"
		}
		f := gitread.File{Path: "README.md"}
		apply, err := readFile(context.Background(), r, p.Comparison(), p.Mode(), p.Side(), p.Scope(), f)
		if err != nil {
			t.Fatal(err)
		}
		setFileIdentity(p, f)
		(&App{}).installFileContent(p, apply)
		want := 2
		if wrong {
			want = 1
		}
		if p.Preview() != want || p.detail.Next().Reading != nil || p.md == nil || !strings.Contains(p.fileBody.Text(), "Heading") {
			t.Fatalf("preview=%d want %d", p.Preview(), want)
		}
	}
	p := newPage(r, "", "")
	p.detail.PendingDetail = p.detail.KeepReading(&savedPage{Preview: 2})
	applyPageInputs(p, savedPage{})
	if p.detail.Next().Reading != nil {
		t.Fatal("old restore intent leaked")
	}
	// Unsupported rendered files retain the readable fallback.
	p = &page{pageState: pageState{State: pages.State{}.WithPreview(1).WithPath("file.txt")}}
	p.detail.PendingDetail = p.detail.KeepReading(&savedPage{CurrentPath: "file.txt", Preview: 2})
	restoreReadingPreview(p)
	if p.Preview() != 1 {
		t.Fatal("unavailable renderer selected")
	}
}

func TestSearchResultAndContextBothRemainVisible(t *testing.T) {
	a := &App{prefs: defaults()}
	p := newPage(&gitread.Repo{}, "search", "search")
	p.installPageState(p.WithRevision(strings.Repeat("a", 40)))
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("target"))
	showMatches(p, search.Query{Text: "target"}, gitread.Match{Path: "a.go", Line: 2, Text: "target", Ranges: []gitread.MatchRange{{Start: 0, End: 6}}})
	showNearby(p, "before", "target", "after")
	s := &session{repo: p.repo, pages: workspacenav.Of(p)}
	a.sessions = workspacenav.Of(s)
	tt := ui.NewTester(func(c *ui.Context) { a.matchesView(c, s, p) }, 1000, 600)
	row, ok := tt.Find("target")
	context, found := tt.Find("a.go:2")
	count, counted := tt.Find("1 个文件 · 1 行匹配")
	if !ok || !found || !counted || row.H < 12 || context.Y < 200 || context.Y >= 550 || count.Y > 600 {
		t.Fatal("search split lost results or context", row, context, count)
	}
}

func TestReplacingSearchResultsRejectsOldContextCompletion(t *testing.T) {
	p := newPage(nil, "", "")
	hit := gitread.Match{Path: "a.go", Line: 1, Text: "hit"}
	showMatches(p, search.Query{Text: "old"}, hit)
	wanted, _ := p.search.Unread("rev")
	p.search = p.search.Asking(wanted)
	if !p.search.Asks(wanted) {
		t.Fatal("the file was not asked for")
	}
	p.fillResults(nil, foundMatches(search.Query{Text: "new"}, hit))
	if p.search.Asks(wanted) || p.search.Ready() || p.Title() != "搜索 · new" {
		t.Fatal("stale completion", p.Title())
	}
}
