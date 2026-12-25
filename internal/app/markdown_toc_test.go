package app

import (
	"strings"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestMarkdownTOCUsesParsedHeadingsAndUniqueOffsets(t *testing.T) {
	source := "# **标题**\n\n```text\n# 代码不是标题\n```\n\n> # 引用标题\n\n第二节\n---\n\n## 重复\n\n## 重复\n"
	toc := parsedMarkdownTOC(source)
	if len(toc.Headings) != 4 || toc.Headings[0].Title != "标题" || toc.Headings[1].Title != "第二节" || toc.Headings[1].Level != 2 || toc.Headings[2].Start == toc.Headings[3].Start {
		t.Fatal(toc.Headings)
	}
}
func TestMarkdownTOCPopoverFiltersAndJumpsWithoutLosingHeadingFormat(t *testing.T) {
	source := "# 开头\n\n" + strings.Repeat("一段正文。\n\n", 90) + "## **末尾**\n\n最后一段。\n"
	toc := parsedMarkdownTOC(source)
	a := &App{prefs: defaults()}
	p := newPage(&gitread.Repo{Path: "/repo"}, "Markdown", "compare")
	p.toc, p.preview, p.currentPath = toc, 2, "README.md"
	a.sessions = workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})
	p.raw = []byte(source)
	installMarkdownViewFixture(p)
	scroll := &toc.scroll
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			a.markdownTOCButton(c, p)
			a.markdownPreview(c, p)
		})
	}, 600, 400)
	if scroll.Y != 0 {
		t.Fatal("initial scroll changed")
	}
	if err := tt.Click("文档目录"); err != nil {
		t.Fatal(err)
	}
	if !toc.open {
		t.Fatal("outline did not open")
	}
	if err := tt.Click("筛选标题"); err != nil {
		t.Fatal(err)
	}
	tt.Type("末尾")
	if _, ok := tt.Find("目录：开头"); ok {
		t.Fatal("filter did not narrow headings")
	}
	if err := tt.Click("目录：末尾"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if toc.open || toc.target != -1 || scroll.Y <= 500 {
		t.Fatal("jump did not close and scroll", toc.open, toc.target, scroll.Y)
	}
	if bounds, ok := tt.Find("末尾"); !ok || bounds.Y < 0 || bounds.Y+bounds.H > 400 {
		t.Fatal("target heading not visible", bounds)
	}
	if !tt.HasText("末尾") {
		t.Fatal("default heading renderer lost text")
	}
	if err := tt.Click("文档目录"); err != nil {
		t.Fatal(err)
	}
	if toc.filter != "末尾" {
		t.Fatal("reopening lost directory filter")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if toc.open {
		t.Fatal("Escape did not close the directory through its command")
	}

}
