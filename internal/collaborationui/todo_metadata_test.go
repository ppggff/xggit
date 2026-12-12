package collaborationui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/collaboration"
)

func TestTodoMetadataAndSelectionSourceBar(t *testing.T) {
	ordinary := collaboration.Entry{ID: "todo", Kind: "todo", Title: "Review notes", Body: "Todo description",
		Tag: "普通 Todo", CreatedBy: "Creator", LastReplyBy: "Reply author", Created: 1730119620000, LastActivity: 1730209620000}
	line := collaboration.Entry{ID: "thread:line", Kind: "comment", Title: "Line review", Body: "Line description",
		Tag: "Diff 行评论", Anchor: collaboration.Anchor{Kind: "line", OID: "123456789abc", Path: "internal/app/main.go", Side: "old", Line: 12, EndLine: 15}}
	m := Model{Scene: "todo-metadata", Page: "page", Repository: "repo", Split: 180,
		Selected: ordinary.ID, SelectedEntry: &ordinary, Entries: []collaboration.Entry{ordinary, line}}
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) { actions = append(actions, Render(c, m)...) }, 900, 550)
	find := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %q", label)
		}
		return r
	}
	table := find("Todo 列表")
	checkbox, title := find("完成：Line review"), find(line.Title)
	left, right := checkbox.X-table.X, title.X-checkbox.X-checkbox.W
	if left < 12 || left-right > 1 || right-left > 1 {
		t.Fatalf("checkbox whitespace should be balanced: left=%g right=%g (table=%v checkbox=%v title=%v)", left, right, table, checkbox, title)
	}
	for _, label := range []string{"标题", "创建时间", "最近更新", "创建者", "最后回复者"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("unexpected visible table heading %q", label)
		}
	}
	find("↩ Reply author")
	updated, _ := todoDate(ordinary.LastActivity, m.TodayMillis)
	find(updated)
	created, _ := todoDate(ordinary.Created, m.TodayMillis)
	if created != updated && tt.HasText(created) {
		t.Fatal("duplicate metadata column")
	}
	ordinaryBody := find(ordinary.Body)
	if _, ok := tt.Find("跳转原位置"); ok {
		t.Fatal("repository Todo should have no source row")
	}
	m.Selected, m.SelectedEntry = line.ID, &line
	tt.Frame()
	source := find("跳转原位置")
	find("↗ 提交 123456789")
	find(line.Anchor.Path)
	find("旧 L12–L15")
	lineBody := find(line.Body)
	if source.Y < table.Y+table.H || lineBody.Y <= source.Y || lineBody.Y != ordinaryBody.Y {
		t.Fatalf("line source should fit the existing bar: table=%v source=%v ordinary=%v line=%v", table, source, ordinaryBody, lineBody)
	}
	actions = nil
	if err := tt.Click("跳转原位置"); err != nil {
		t.Fatal(err)
	}
	located := false
	for _, action := range actions {
		if action.ID == "comment.locate" && action.Input.Target == line.ID {
			located = true
		}
	}
	if !located {
		t.Fatalf("source did not emit a page-bound locate command: %v", actions)
	}

	line.Anchor.Path = strings.Repeat("directory/", 12) + "app.go"
	narrow := ui.NewTester(func(c *ui.Context) { Render(c, m) }, 370, 450)
	link, linkOK := narrow.Find("跳转原位置")
	lines, linesOK := narrow.Find("旧 L12–L15")
	body, bodyOK := narrow.Find(line.Body)
	if !linkOK || !linesOK || !bodyOK || lines.X+lines.W > link.X+link.W || link.Y+link.H >= body.Y {
		t.Fatalf("narrow bar should retain its line range above the discussion: link=%v lines=%v body=%v", link, lines, body)
	}
}

func TestTodoCommentShowsBodyOnce(t *testing.T) {
	const body = "Review summary\nAdditional details"
	entry := collaboration.Entry{ID: "thread:review", Kind: "comment", Title: "Review summary", Body: body, Tag: "工作区评论"}
	m := Model{Scene: "todo-comment-details", PanelKey: "todo:thread:review", Selected: entry.ID, SelectedEntry: &entry,
		Entries: []collaboration.Entry{entry}, Expanded: true,
		Threads:  []collaboration.Thread{{ID: "review", Root: "root"}},
		Comments: []collaboration.Comment{{ID: "root", Thread: "review", Body: body}}}
	tt := ui.NewTester(func(c *ui.Context) { Render(c, m) }, 800, 560)
	countBody := func() int {
		count := 0
		for _, text := range tt.Texts() {
			if text == body {
				count++
			}
		}
		return count
	}
	if !tt.HasText(entry.Title) || !tt.HasText(entry.Tag) || countBody() != 1 {
		t.Fatal("review summary or detail content is incorrect", tt.Texts())
	}
	m.Expanded = false
	tt.Frame()
	if countBody() != 1 {
		t.Fatal("collapsing the discussion hid the full comment", tt.Texts())
	}
	m.Expanded = true
	entry.ID, entry.Kind, entry.Title, entry.Tag = "todo", "todo", "Follow up", "普通 Todo"
	m.Selected = entry.ID
	tt.Frame()
	if countBody() != 1 {
		t.Fatal("converted Todo repeated the linked body", tt.Texts())
	}
	entry.Body = "Separate Todo description"
	tt.Frame()
	if countBody() != 1 || !tt.HasText(entry.Body) {
		t.Fatal("independent Todo description was hidden", tt.Texts())
	}
}
