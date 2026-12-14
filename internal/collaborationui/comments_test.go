package collaborationui

import (
	"math"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
)

func treeFixture() Model {
	return Model{Expanded: true, Compact: true, Scene: "test", Collapsed: map[string]bool{}, Threads: []collaboration.Thread{{ID: "t", Root: "r"}}, Comments: []collaboration.Comment{
		{ID: "r", Thread: "t", Body: "Root content"}, {ID: "a", Thread: "t", Parent: "r", Body: "Child A"}, {ID: "c", Thread: "t", Parent: "a", Body: "Grandchild C"}, {ID: "b", Thread: "t", Parent: "r", Body: "Sibling B"}}}
}
func TestDirectParentsAndFoldedSiblings(t *testing.T) {
	m := treeFixture()
	_, children := commentTree(m.Comments)
	if len(children["r"]) != 2 || children["r"][1] != "b" || children["a"][0] != "c" {
		t.Fatal(children)
	}
	tt := ui.NewTester(func(c *ui.Context) { Render(c, m) }, 700, 600)
	a, _ := tt.Find("Child A")
	b, _ := tt.Find("Sibling B")
	grand, _ := tt.Find("Grandchild C")
	if a.X != b.X || grand.X <= a.X {
		t.Fatal("incorrect visual hierarchy", a, b, grand)
	}
	m.Collapsed["a"] = true
	tt.Frame()
	if tt.HasText("Grandchild C") || !tt.HasText("Sibling B") {
		t.Fatal("fold affects wrong subtree")
	}
}

func TestWorkingOverviewLinksToOriginalDiscussion(t *testing.T) {
	m := treeFixture()
	m.Repository, m.Page = "repo", "working"
	const source = "未暂存 · src/file.go L12 · 新版"
	m.WorkingOrigins = map[string]string{"t": source}
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) { actions = append(actions, Render(c, m)...) }, 600, 420)
	if !tt.HasText("Root content") || !tt.HasText("Child A") {
		t.Fatal("overview hides the original discussion")
	}
	if _, ok := tt.Find("回复评论"); ok {
		t.Fatal("overview offers a reply in the wrong scope")
	}
	if err := tt.Click("跳转原位置 · " + source); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].ID != "comment.locate" || actions[0].Input.Target != "thread:t" {
		t.Fatal("origin did not route through the stable location command", actions)
	}
}

func TestHoverButtonsDoNotMoveCommentContent(t *testing.T) {
	m := treeFixture()
	tt := ui.NewTester(func(c *ui.Context) { Render(c, m) }, 700, 600)
	before, _ := tt.Find("Root content")
	tt.Move(before.X+5, before.Y+5)
	tt.Frame()
	after, _ := tt.Find("Root content")
	if before != after {
		t.Fatal("hover shifted content", before, after)
	}
}
func TestRetractedFoldNeverExposesBody(t *testing.T) {
	m := treeFixture()
	m.Comments[1].Retracted = true
	m.Collapsed["a"] = true
	tt := ui.NewTester(func(c *ui.Context) { Render(c, m) }, 700, 600)
	if tt.HasText("Child A") || !tt.HasText("评论已撤回") {
		t.Fatal("retracted body exposed")
	}
}

func TestReplyComposerFollowsDirectParent(t *testing.T) {
	m := treeFixture()
	m.Publish = "comment.reply"
	m.Draft = collaboration.Request{Target: "t", Parent: "a", DraftID: "p/reply-to:a", Body: "saved draft"}
	tt := ui.NewTester(func(c *ui.Context) { Render(c, m) }, 800, 800)
	parent, _ := tt.Find("Child A")
	editor, ok := tt.Find("讨论草稿")
	sibling, _ := tt.Find("Sibling B")
	if !ok || editor.Y <= parent.Y || editor.Y >= sibling.Y {
		t.Fatal("composer separated from target", parent, editor, sibling)
	}
	m.Threads[0].Resolved = true
	m.Comments[0].Actor.Name = "Root author"
	tt.Frame()
	badge, badgeOK := tt.Find("已解决")
	author, authorOK := tt.Find("Root author")
	if !badgeOK || !authorOK || badge.X <= author.X {
		t.Fatal("resolved marker should follow the author", badge, author)
	}
}
func TestTodoNativeTableCheckboxDoesNotSelectOtherRow(t *testing.T) {
	m := Model{Scene: "todo", Selected: "a", Todos: []collaboration.Todo{{ID: "a", Title: "first", Status: "open", Revision: 1}, {ID: "b", Title: "second", Status: "open", Revision: 1}}}
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) { actions = append(actions, Render(c, m)...) }, 800, 600)
	if _, ok := tt.Find("Todo 列表"); !ok {
		t.Fatal("not native table")
	}
	actions = nil
	if err := tt.Click("完成：second"); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range actions {
		if a.ID == "todo.status" && a.Input.Target == "b" && a.Input.Status == "done" {
			found = true
		}
		if a.ID == "collaboration.view" && a.Input.Kind == "select" {
			t.Fatal("checkbox changed selected Todo")
		}
	}
	if !found {
		t.Fatal("checkbox did not report stable command", actions)
	}
}

func TestNewTodoFormLayoutAndActions(t *testing.T) {
	entry := collaboration.Entry{ID: "existing", Kind: "todo", Title: "Existing Todo", Tag: "普通 Todo", Body: "Existing description"}
	m := Model{Scene: "new-todo", Page: "p", Repository: "repo", Selected: entry.ID, SelectedEntry: &entry,
		Draft: collaboration.Request{DraftID: "p/todo:new", Title: "preserved draft", Body: "body"}}
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) {
		for _, action := range Render(c, m) {
			actions = append(actions, action)
			if action.ID == "collaboration.draft" {
				m.Draft.Title, m.Draft.Body = action.Input.Title, action.Input.Body
			}
		}
	}, 480, 600)
	viewTitle, titleVisible := tt.Find(entry.Title)
	viewBody, viewBodyVisible := tt.Find(entry.Body)
	viewCheckbox, viewCheckboxVisible := tt.Find("完成：" + entry.Title)
	if !titleVisible || !viewBodyVisible || !viewCheckboxVisible {
		t.Fatal("existing Todo detail is hidden")
	}
	m.Publish = "todo.create"
	tt.Frame()
	title, ok := tt.Find("Todo 标题")
	if !ok {
		t.Fatal("Todo editor hidden by collapsed comment frame")
	}
	body, bodyOK := tt.Find("Todo 正文")
	create, createOK := tt.Find("创建 Todo")
	checkbox, checkboxOK := tt.Find("完成：新建 Todo")
	titleCenter, createCenter := title.Y+title.H/2, create.Y+create.H/2
	if !bodyOK || !createOK || !checkboxOK || checkbox != viewCheckbox || body.H < 120 || math.Abs(float64(titleCenter-createCenter)) > 1 || create.X < title.X+title.W ||
		body.Y < title.Y+title.H || title.X != viewTitle.X || body.X != viewBody.X || math.Abs(float64(body.Y-viewBody.Y)) > 1 {
		t.Fatalf("new Todo should share the detail layout: read=%v %v %v edit=%v %v %v create=%v", viewTitle, viewBody, viewCheckbox, title, body, checkbox, create)
	}
	actions = nil
	if err := tt.Click("完成：新建 Todo"); err != nil || len(actions) != 0 {
		t.Fatalf("completion of an unsaved Todo should only display the default: %v %+v", err, actions)
	}
	if err := tt.Click("创建 Todo"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].ID != "composer.publish" || actions[0].Input.Title != m.Draft.Title ||
		actions[0].Input.Body != m.Draft.Body {
		t.Fatalf("creation did not submit the bound draft: %+v", actions)
	}
	actions = nil
	if err := tt.Click("收起"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].ID != "collaboration.view" || actions[0].Input.Kind != "edit" || actions[0].Input.Target != "" {
		t.Fatalf("collapse did not use the existing edit command: %+v", actions)
	}
	if err := tt.Click("Todo 正文"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("edited description")
	if err := tt.Click("Todo 标题"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("edited title")
	actions = nil
	tt.Key(ui.Cmd, ui.KeyEnter)
	if len(actions) != 1 || actions[0].ID != "composer.publish" || actions[0].Input.Title != "edited title" || actions[0].Input.Body != "edited description" {
		t.Fatalf("shortcut did not submit both fields from the same draft: %+v", actions)
	}
}

func TestInlineHeightTracksContentAndCollapse(t *testing.T) {
	for _, mode := range []string{"complete", "windowed"} {
		t.Run(mode, func(t *testing.T) {
			m := treeFixture()
			m.VirtualDiscussion = mode == "windowed"
			height := inlineDiscussionEstimatedHeight
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Height(height).FillWidth().Label("annotation slot").Children(func() {
					_, height = RenderInline(c, m)
				})
			}, 500, 380)
			for range 4 {
				tt.Frame()
			}
			if height <= inlineDiscussionEstimatedHeight || height > inlineDiscussionMaxHeight {
				t.Fatal("invalid measured discussion", height)
			}
			m.Expanded = false
			for range 4 {
				tt.Frame()
			}
			slot, hasSlot := tt.Find("annotation slot")
			header, hasHeader := tt.Find("展开评论组件")
			top := header.Y - slot.Y
			bottom := slot.Y + slot.H - header.Y - header.H
			if !hasSlot || !hasHeader || slot.H >= inlineDiscussionEstimatedHeight ||
				top < discussionOuterInset || bottom < discussionOuterInset || math.Abs(float64(top-bottom)) > 1 {
				t.Fatalf("collapsed annotation must fit and have symmetric spacing: slot=%v header=%v gaps=%v/%v", slot, header, top, bottom)
			}
		})
	}
}

func TestInlineCommentBodyAndReplyGuideGeometry(t *testing.T) {
	for _, mode := range []string{"complete", "windowed"} {
		t.Run(mode, func(t *testing.T) {
			m := treeFixture()
			m.VirtualDiscussion = mode == "windowed"
			m.Comments = m.Comments[:2]
			m.Comments[0].Actor = collaboration.Actor{ID: "parent", Name: "Parent author"}
			m.Comments[1].Actor = collaboration.Actor{ID: "reply", Name: "Reply author"}
			height := inlineDiscussionEstimatedHeight
			theme := ui.DarkTheme()
			theme.Border = ui.Hex("#ff00ff")
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(theme)
				ui.Column(c).Height(height).FillWidth().Children(func() {
					_, height = RenderInline(c, m)
				})
			}, 500, 360)
			tt.SetScale(2)
			for range 4 {
				tt.Frame()
			}
			parent, hasParent := tt.Find("Parent author")
			reply, hasReply := tt.Find("Reply author")
			title, hasTitle := tt.Find("评论 · 1 个话题")
			parentBody, hasParentBody := tt.Find("Root content")
			replyBody, hasReplyBody := tt.Find("Child A")
			if !hasParent || !hasReply || !hasTitle || !hasParentBody || !hasReplyBody ||
				parent.X-title.X != commentReplyIndent || parentBody.X != parent.X ||
				replyBody.X != reply.X || reply.X-parent.X != commentReplyIndent {
				t.Fatalf("body and reply indentation: title=%v parent=%v %v reply=%v %v", title, parent, parentBody, reply, replyBody)
			}
			img := tt.Image()
			// Each connector ends within the indent, centered on the reply's
			// disclosure button. Its last-child vertical segment stops there.
			replyToggleX := reply.X - commentIconSize - 2
			y := int(2 * (reply.Y + reply.H/2))
			isGuide := func(x, y int) bool {
				color := img.RGBAAt(x, y)
				return int(color.R)-int(color.G) > 55 && int(color.B)-int(color.G) > 55
			}
			end := int(2 * (replyToggleX - 5))
			if !isGuide(end, y-1) && !isGuide(end, y) && !isGuide(end, y+1) {
				t.Fatal("reply connector does not meet the header center", reply, replyToggleX)
			}
			gutter := int(2 * (replyToggleX - commentReplyIndent + commentIconSize/2))
			// Measure the visible gap from each chevron to its guide at 2x.
			parentY := int(2 * (parent.Y + parent.H/2))
			tip, start := parentY, parentY
			for i := parentY; i < parentY+28; i++ {
				if isGuide(gutter, i) || isGuide(gutter-1, i) {
					start = i
					break
				}
				if img.RGBAAt(gutter, i).G > 75 {
					tip = i
				}
			}
			stop, edge := end, end
			for i := end; i < end+30; i++ {
				for j := y - 6; j <= y+6; j++ {
					if isGuide(i, j) {
						stop = i
					} else if img.RGBAAt(i, j).G > 75 && edge == end {
						edge = i
					}
				}
			}
			if tip <= parentY || start <= tip || edge <= stop || math.Abs(float64((start-tip)-(edge-stop))) > 1 {
				t.Fatalf("unequal visible guide gaps: top=%d right=%d", start-tip-1, edge-stop-1)
			}
			bodyY := int(2 * (parentBody.Y + parentBody.H/2))
			if !isGuide(gutter, bodyY) && !isGuide(gutter-1, bodyY) {
				t.Fatal("reply connector missing beside parent body")
			}
			if isGuide(gutter, y+8) || isGuide(gutter-1, y+8) {
				t.Fatal("last reply connector extends below the header")
			}
		})
	}
}

func TestWindowedInlineHeightAndInput(t *testing.T) {
	m := longDiscussion(2, 1)
	var height float32
	input := &InputRuntime{}
	tt := ui.NewTester(func(c *ui.Context) {
		// Mimic Diff's absolute annotation at the previous measured height.
		ui.Column(c).Height(max(52, height)).FillWidth().Children(func() {
			var actions []Action
			actions, height = RenderInline(c, m, input)
			applyDiscussionReport(&m, actions)
		})
	}, 510, 420)
	for range 4 {
		tt.Frame()
	}
	short := height
	if short <= 52 || short > 150 {
		t.Fatal("short annotation did not fit its content", short)
	}
	large := longDiscussion(1000, 4)
	m.Comments, m.Threads = large.Comments, large.Threads
	m.DiscussionGeneration++
	for range 4 {
		tt.Frame()
	}
	if height != 320 || tt.HasText("Comment 0700") || len(tt.Texts()) > 120 {
		t.Fatal("long annotation is not bounded", height, len(tt.Texts()))
	}
	m.Publish, m.Editing = "comment.reply", "reply-to:root"
	m.Draft = collaboration.Request{Target: "thread", Parent: "root", DraftID: "p/reply-to:root", Body: "draft"}
	tt.Frame()
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Command("selectAll")
	tt.Compose("候选", 2)
	tt.Scroll(200, 260, 0, 5800)
	tt.Frame()
	if m.DiscussionReading.Ordinal < 50 {
		t.Fatal("long annotation did not scroll to its own reading position", m.DiscussionReading)
	}
	tt.SetSize(345, 420)
	if capture, ok := input.ReadInput(); !ok || !capture.Composing || height != 320 {
		t.Fatal("resize or offscreen layout dropped composing editor", ok, capture.Composing, height)
	}
	tt.Type("保留的草稿")
	tt.Frame()
	if m.Draft.Body != "保留的草稿" {
		t.Fatal("offscreen draft was not delivered", m.Draft.Body)
	}
	m.Collapsed = map[string]bool{"root": true}
	m.Publish, m.Editing = "", ""
	for range 4 {
		tt.Frame()
	}
	if height >= short || height < 52 {
		t.Fatal("folded thread did not return to natural height", short, height)
	}
	m.Expanded = false
	for range 4 {
		tt.Frame()
	}
	if height >= inlineDiscussionEstimatedHeight {
		t.Fatal("collapsed annotation retained the expanded minimum height", height)
	}
}

func TestInlineLegacyPixelPositionSurvivesCollapse(t *testing.T) {
	m := longDiscussion(60, 1)
	m.Scroll = 710
	var outerScroll float32
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().HandleInput(func(event ui.InputEvent) bool {
			if event.Kind == ui.InputScroll {
				outerScroll += event.DY
				return true
			}
			return false
		}).Children(func() {
			actions, _ := RenderInline(c, m)
			for _, a := range actions {
				if a.Input.Kind != "scroll" {
					continue
				}
				if a.Input.Reading != nil {
					t.Fatal("legacy pixel position was replaced by an estimated row")
				}
				y, err := strconv.ParseFloat(a.Input.Body, 32)
				if err != nil {
					t.Fatal(err)
				}
				m.Scroll = float32(y)
			}
		})
	}, 520, 320)
	tt.Frame()
	label := "Comment 0024 "
	first, ok := tt.Find(label)
	if !ok || m.Scroll != 710 {
		t.Fatal("legacy position not installed", first, ok, m.Scroll)
	}
	m.Expanded = false
	tt.Frame()
	if m.Scroll != 710 {
		t.Fatal("collapse overwrote the legacy position", m.Scroll)
	}
	m.Expanded = true
	tt.Frame()
	if after, ok := tt.Find(label); !ok || after != first || m.Scroll != 710 {
		t.Fatal("reopen failed to restore the original position", first, after, m.Scroll)
	}
	tt.Scroll(250, 150, 0, 40)
	tt.Frame()
	if m.Scroll != 750 || outerScroll != 0 {
		t.Fatal("legacy discussion did not consume its own scroll", m.Scroll, outerScroll)
	}
}

func TestComposerRetrySavesCurrentDraftOnce(t *testing.T) {
	m := Model{Scene: "retry", Publish: "comment.reply", Unsaved: true, Draft: collaboration.Request{DraftID: "d", Body: "latest"}}
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) { actions = append(actions, renderComposer(c, m, nil)...) }, 600, 400)
	if err := tt.Click("重试保存草稿"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].ID != "collaboration.draft" || actions[0].Input.Body != "latest" {
		t.Fatalf("bad retry: %+v", actions)
	}
}

func TestComposerShortcutsKeepDraftAndRespectFocusAndIME(t *testing.T) {
	m := Model{Scene: "shortcuts", Publish: "comment.reply", Draft: collaboration.Request{DraftID: "d", Body: "draft"}}
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Button(c, "外部控件")
		for _, action := range renderComposer(c, m, nil) {
			actions = append(actions, action)
			if action.ID == "collaboration.draft" {
				m.Draft.Title, m.Draft.Body = action.Input.Title, action.Input.Body
			}
		}
	}, 540, 300)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("讨论草稿")
	tt.Key(0, ui.KeyEnter)
	if len(actions) != 1 || actions[0].ID != "collaboration.draft" || actions[0].Input.Body != "draft\n" {
		t.Fatalf("Return should enter a new line: %+v", actions)
	}
	actions = nil
	tt.Compose("候选", 2)
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Key(0, ui.KeyEscape)
	if len(actions) != 0 {
		t.Fatalf("shortcut consumed the composing draft: %+v", actions)
	}
	tt.Compose("", 0)
	click("外部控件")
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Key(0, ui.KeyEscape)
	if len(actions) != 0 {
		t.Fatalf("shortcut escaped the composer: %+v", actions)
	}
	click("讨论草稿")
	tt.Key(ui.Cmd, ui.KeyEnter)
	if len(actions) != 1 || actions[0].ID != "composer.publish" || actions[0].Input.Body != "draft\n" {
		t.Fatalf("modified Return did not submit the same draft: %+v", actions)
	}
	actions = nil
	tt.Key(0, ui.KeyEscape)
	if len(actions) != 1 || actions[0].ID != "collaboration.view" || actions[0].Input.Kind != "edit" || actions[0].Input.Target != "" {
		t.Fatalf("Escape did not report collapse: %+v", actions)
	}
}

func TestTodoManagementIconKeepsExistingMenuRoutes(t *testing.T) {
	m := Model{Scene: "todo-management"}
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) { actions = append(actions, Render(c, m)...) }, 700, 500)
	for label, target := range map[string]string{"草稿": "drafts", "AI 授权": "grants"} {
		actions = nil
		if err := tt.Click("Todo 管理"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(label); err != nil {
			t.Fatal(err)
		}
		if len(actions) != 1 || actions[0].ID != "collaboration.view" || actions[0].Input.Kind != "edit" || actions[0].Input.Target != target {
			t.Fatalf("%s changed its menu route: %+v", label, actions)
		}
	}
}

func TestWorkingHistoryUsesExplicitDeleteConfirmation(t *testing.T) {
	m := Model{Scene: "working-history", Repository: "repo", Page: "page", Compact: true, Expanded: true, WorkingHistory: true, HistoryCount: 1}
	m.History = []collaborationview.HistoricalThread{{ID: "topic", Title: "Old discussion", Revision: 3, Replies: 1, DeleteAllowed: true}}
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) { actions = append(actions, Render(c, m)...) }, 760, 500)
	click := func(label string) {
		t.Helper()
		actions = nil
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	check := func(id, kind, target string) {
		t.Helper()
		if len(actions) != 1 || actions[0].ID != id || actions[0].Input.Kind != kind || actions[0].Input.Target != target {
			t.Fatalf("unexpected actions: %+v", actions)
		}
	}
	click("历史评论 1")
	check("collaboration.view", "history-toggle", "")
	m.HistoryOpen = true
	tt.Frame()
	click("Old discussion")
	check("collaboration.view", "history-thread", "topic")
	click("历史话题操作")
	if err := tt.ChooseMenuItem("删除历史话题"); err != nil {
		t.Fatal(err)
	}
	check("collaboration.view", "history-confirm", "topic")
	m.History[0].Confirm = true
	tt.Frame()
	click("取消")
	check("collaboration.view", "history-cancel", "")
	click("确认删除")
	check("thread.delete", "", "topic")
	if actions[0].Input.ExpectedRevision != 3 {
		t.Fatal("confirmation missing revision")
	}
}
