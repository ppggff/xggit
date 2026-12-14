package collaborationui

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"xggit/internal/collaboration"
	"xggit/internal/stdwidgets"
)

var commentIcons = map[string]*ui.SVG{
	"close":   ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><path d="m4 4 8 8m0-8-8 8" fill="none" stroke="currentColor" stroke-width="1.3"/></svg>`)),
	"search":  ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><circle cx="7" cy="7" r="4.5" fill="none" stroke="currentColor" stroke-width="1.3"/><path d="m10 10 4 4" stroke="currentColor" stroke-width="1.3"/></svg>`)),
	"send":    ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><path d="M2 7 14 2l-5 12-2-5-5-2zm5 2 7-7" fill="none" stroke="currentColor" stroke-width="1.3"/></svg>`)),
	"key":     ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><circle cx="5" cy="6" r="3" fill="none" stroke="currentColor" stroke-width="1.3"/><path d="m7 8 6 6m-3-3 2-2" fill="none" stroke="currentColor" stroke-width="1.3"/></svg>`)),
	"reply":   ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><path d="M6 3 2 7l4 4M2 7h7c3 0 4 2 4 6" fill="none" stroke="currentColor" stroke-width="1.3"/></svg>`)),
	"edit":    ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><path d="m3 10 7-7 3 3-7 7H3v-3zm5-5 3 3" fill="none" stroke="currentColor" stroke-width="1.3"/></svg>`)),
	"archive": ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><path d="M2 3h12v3H2zM3 6v8h10V6M6 9h4" fill="none" stroke="currentColor" stroke-width="1.3"/></svg>`)),
	"plus":    ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><path d="M8 2v12M2 8h12" fill="none" stroke="currentColor" stroke-width="1.3"/></svg>`)),
	"check":   ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><path d="m3 8 3 3 7-7" fill="none" stroke="currentColor" stroke-width="1.3"/></svg>`)),
	"more":    ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><g fill="currentColor"><circle cx="3" cy="8" r="1.2"/><circle cx="8" cy="8" r="1.2"/><circle cx="13" cy="8" r="1.2"/></g></svg>`)),
	"down":    ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><path d="m4 6 4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.3"/></svg>`)),
	"up":      ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><path d="m4 10 4-4 4 4" fill="none" stroke="currentColor" stroke-width="1.3"/></svg>`)),
	"right":   ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><path d="m6 4 4 4-4 4" fill="none" stroke="currentColor" stroke-width="1.3"/></svg>`)),
	"undo":    ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><path d="M3 2v5h5M3 7c1-5 10-5 10 1 0 4-4 6-7 4" fill="none" stroke="currentColor" stroke-width="1.3"/></svg>`)),
	"reopen":  ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16"><path d="M7 3H4a2 2 0 0 0-2 2v5a2 2 0 0 0 2 2h1v2l3-2h4a2 2 0 0 0 2-2V8M9 3h5m0 0v4m0-4-5 5" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"/></svg>`)),
}

func iconButton(c *ui.Context, key, label, icon string, visible bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Size(commentIconSize, commentIconSize).Shrink(0).Radius(3).Role(ui.RoleButton).Label(label).Tooltip(label)
	if !visible && !b.FocusVisible() {
		b.Opacity(0)
	}
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	return b.Children(func() { ui.Icon(c, commentIcons[icon]).Size(12, 12).TextColor(c.Theme().TextMuted) })
}

const (
	commentIconSize    float32 = 18
	commentThreadInset         = commentReplyIndent
	commentBodyInset           = commentIconSize + 2
	commentReplyIndent         = commentBodyInset
	// The down chevron is wider than it is tall. Offset its lower tip
	// relative to the left edge of the same glyph on the reply row.
	replyGuideGap float32 = 3
	replyGuideTop         = replyGuideGap - 1.5
)

func threadInset(m Model) float32 {
	if m.Compact {
		return commentThreadInset
	}
	return 0
}

type commentRenderer struct {
	model          Model
	inputRuntime   *InputRuntime
	actions        []Action
	composerPlaced bool
	comments       map[string]collaboration.Comment
	children       map[string][]string
	foldCounts     map[string]int
}

func (r *commentRenderer) emit(id string, q Input) {
	r.actions = append(r.actions, Action{id, q})
}
func (r *commentRenderer) edit(target string) {
	r.emit("collaboration.view", Input{Kind: "edit", Target: target})
}

// Topology uses persisted parent IDs, never the preceding visible row.
func commentTree(comments []collaboration.Comment) (map[string]collaboration.Comment, map[string][]string) {
	byID := map[string]collaboration.Comment{}
	children := map[string][]string{}
	for _, co := range comments {
		byID[co.ID] = co
	}
	for _, co := range comments {
		if parent, ok := byID[co.Parent]; ok && parent.Thread == co.Thread && parent.ID != co.ID {
			children[co.Parent] = append(children[co.Parent], co.ID)
		}
	}
	return byID, children
}
func renderComments(c *ui.Context, m Model, inputRuntime *InputRuntime) ([]Action, bool) {
	r := commentRenderer{model: m, inputRuntime: inputRuntime}
	if m.Expanded {
		r.comments, r.children = commentTree(m.Comments)
	}
	ui.Column(c.Key("comment-frame")).FillWidth().MinWidth(0).Gap(3).Padding(6, 8).Border(1, c.Theme().Border).Radius(3).Children(func() {
		r.header(c)
		if !m.Expanded {
			r.composerPlaced = true
			return
		}
		for _, th := range m.Threads {
			ui.Column(c.Key(th.ID)).FillWidth().MinWidth(0).Padding(1, 0, 1, threadInset(m)).Children(func() {
				r.node(c, th, th.Root, 0, map[string]bool{})
				for _, id := range th.TodoIDs {
					if id == m.Selected {
						continue
					}
					r.linkedTodo(c, id)
				}
			})
		}
		if !r.composerPlaced && m.Publish != "" && m.Publish != "todo.create" && m.Publish != "todo.update" && m.Publish != "todo.create-from-thread" {
			r.actions = append(r.actions, renderComposer(c, m, inputRuntime)...)
			r.composerPlaced = true
		}
		if len(m.Threads) == 0 && !(m.Compact && r.composerPlaced) {
			ui.Text(c, m.Text("暂无评论")).FontSize(11).TextColor(c.Theme().TextMuted)
		}
	})
	return r.actions, r.composerPlaced
}
func (r *commentRenderer) node(c *ui.Context, th collaboration.Thread, id string, depth int, seen map[string]bool) {
	co, ok := r.comments[id]
	if !ok || seen[id] || depth > 32 {
		return
	}
	seen[id] = true
	c = c.Key(id)
	folded := r.model.Collapsed[id]
	children := r.children[id]
	ui.Column(c).FillWidth().MinWidth(0).Children(func() {
		r.comment(c, th, co, children)

		if !folded {
			for i, child := range children {
				var continuation uint64
				if i < len(children)-1 {
					continuation = 1
				}
				ui.Row(c.Key("branch" + child)).FillWidth().MinWidth(0).Children(func() {
					ui.Box(c).Width(commentReplyIndent).Shrink(0).FillHeight().Draw(func(p *ui.Painter, rect ui.Rect) {
						drawReplyGuides(p, rect, c.Theme().Border, 1, continuation, 0, 0)
					})
					ui.Column(c).Grow(1).MinWidth(0).Children(func() { r.node(c, th, child, depth+1, seen) })
				})
			}
		}
	})
}
func (r *commentRenderer) prelude(c *ui.Context, body string) {
	m := r.model
	if !m.Compact && m.Label != "" {
		ui.Text(c, m.Label).TextColor(c.Theme().TextMuted).FillWidth()
	}
	if body != "" {
		ui.Text(c, body).Selectable().FillWidth().Padding(2, 0, 14, 0)
	}
}

func (r *commentRenderer) header(c *ui.Context) {
	m := r.model
	ui.Row(c).FillWidth().Gap(2).Children(func() {
		title := m.Text("评论")
		icon, label := "right", m.Text("展开评论组件")
		if m.Expanded {
			icon, label = "down", m.Text("收起评论组件")
		}
		if iconButton(c, "toggle-comments", label, icon, true).Clicked() {
			r.emit("collaboration.view", Input{Kind: "expand", Status: fmt.Sprint(!m.Expanded)})
		}
		if m.Compact && m.Label != "" {
			title = m.Label
		}
		if m.Compact && m.Expanded && m.Publish != "" && len(m.Threads) == 0 {
			ui.Text(c, title+" · "+m.Text("草稿")).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
			return
		}
		ui.Text(c, fmt.Sprintf(m.Text("%s · %d 个话题"), title, len(m.Threads))).
			FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
		if m.NewTarget != "" && iconButton(c, "new-topic", m.Text("新建话题"), "plus", true).Clicked() {
			r.emit("composer.start", Input{})
		}
		if m.WorkingHistory && m.Expanded {
			ui.Box(c).Grow(1)
			label := fmt.Sprintf(m.Text("历史评论 %d"), m.HistoryCount)
			if ui.Button(c.Key("working-comment-history"), label).Clicked() {
				r.emit("collaboration.view", Input{Kind: "history-toggle"})
			}
		}
	})
}

func (r *commentRenderer) linkedTodo(c *ui.Context, id string) {
	m := r.model
	title := m.TodoTitles[id]
	if title == "" {
		title = m.Text("关联事项")
	}
	ui.Row(c).Padding(2, 22).Children(func() {
		link := ui.ButtonBase(c.Key("linked"+id)).Role(ui.RoleButton).Label(fmt.Sprintf(m.Text("打开 Todo：%s"), title)).Tooltip(title).Padding(2, 4)
		link.Children(func() { ui.Text(c, "↗ "+short(title)).FontSize(11).TextColor(c.Theme().TextMuted) })
		if link.Clicked() {
			if m.Compact {
				r.emit("todo.open", Input{Target: id})
			} else {
				r.emit("collaboration.view", Input{Kind: "select", Target: id})
			}
		}
	})
}

func (r *commentRenderer) comment(c *ui.Context, th collaboration.Thread, co collaboration.Comment, children []string) {
	container := ui.Column(c).FillWidth().MinWidth(0)
	if !r.model.Collapsed[co.ID] && len(children) > 0 {
		container.Draw(func(p *ui.Painter, rect ui.Rect) {
			x := rect.X + commentIconSize/2
			var path ui.Path
			path.MoveTo(x, min(rect.Y+commentIconSize+replyGuideTop, rect.Y+rect.H))
			path.LineTo(x, rect.Y+rect.H)
			color := c.Theme().Border
			color.A = uint8(float32(color.A) * 0.9)
			p.StrokePath(&path, 1, color)
		})
	}
	container.Children(func() { r.commentContent(c, th, co, children) })
}

func (r *commentRenderer) commentContent(c *ui.Context, th collaboration.Thread, co collaboration.Comment, children []string) {
	m := r.model
	id := co.ID
	origin, readOnly := r.model.WorkingOrigins[th.ID]
	folded := r.model.Collapsed[id]
	row := ui.Column(c.Key("comment")).FillWidth().MinWidth(0).Gap(0)
	hover := row.Hovered() || row.FocusWithin()
	row.Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Gap(2).AlignItems(ui.Center).Children(func() {
			icon, label := "down", m.Text("折叠评论")
			if folded {
				icon, label = "right", m.Text("展开评论")
			}
			if iconButton(c, "fold", label, icon, true).Clicked() {
				r.emit("collaboration.view", Input{Kind: "collapse", Target: id, Status: fmt.Sprint(!folded)})
			}
			name := m.CommentAuthor(co)
			if co.Actor.Kind == "agent" {
				name = "AI · " + name
				if number := co.Actor.PublicNumber; number != 0 && co.Actor.Name != fmt.Sprintf("AI #%d", number) {
					name += fmt.Sprintf(" #%d", number)
				}
			}
			ui.Text(c, name).FontSize(11).Bold().TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(16).Shrink(1).Tooltip(name)

			date, full := todoDate(co.Created, m.TodayMillis)
			if m.Compact && len(date) > 5 {
				date = full[5:10]
			}
			if co.PublicNumber != 0 {
				title := fmt.Sprintf(m.Text("复制评论编号 %s"), fmt.Sprintf("#%d", co.PublicNumber))
				if date == "" {
					date = fmt.Sprintf("#%d", co.PublicNumber)
				}
				copyButton := ui.ButtonBase(c.Key("comment-number/"+id)).Role(ui.RoleButton).Label(title).Tooltip(strings.TrimSpace(title+"\n"+full)).Height(18).Padding(0, 2).AlignItems(ui.Center).Shrink(0)
				copyButton.Children(func() {
					stamp := ui.Text(c, date).FontSize(10).TextColor(c.Theme().TextMuted).SingleLine().PassThrough()
					if copyButton.FocusVisible() || copyButton.Hovered() {
						stamp.Underline().TextColor(c.Theme().Focus)
					}
				})
				if copyButton.Clicked() {
					r.emit("clipboard.copy", Input{Kind: "comment-number", Target: id})
				}
			} else if date != "" {
				ui.Text(c, date).FontSize(10).TextColor(c.Theme().TextMuted).SingleLine().Shrink(0).Tooltip(full)
			}
			if th.Resolved && id == th.Root {
				ui.Text(c, m.Text("已解决")).FontSize(10).TextColor(c.Theme().TextMuted).Padding(1, 5).Radius(3).Background(c.Theme().SurfaceHover).Border(1, c.Theme().Border)
			}
			if r.model.Compact && id == th.Root {
				if copy, clicked := numberButton(c, m, th.PublicNumber, "话题", "thread-number", th.ID, true); clicked {
					r.actions = append(r.actions, copy)
				}
			}

			if folded {
				summary := co.Body
				if co.Retracted {
					summary = m.Text("评论已撤回")
				}
				ui.Text(c, short(summary)).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
			}
			if len(children) > 0 && folded {
				count, cached := r.foldCounts[id]
				if !cached {
					count = r.descendants(id, map[string]bool{})
				}
				ui.Text(c, fmt.Sprintf(m.Text("%d 条回复"), count)).FontSize(11).TextColor(c.Theme().TextMuted)
			}
			if readOnly {
				return
			}
			if !th.Resolved && iconButton(c, "reply", m.Text("回复评论"), "reply", hover).Clicked() {
				target := "reply-to:" + id
				if id == th.Root {
					for _, d := range r.model.Drafts {
						if d.Page == r.model.Page && d.Kind == "reply:"+th.ID {
							target = d.Kind
							break
						}
					}
				}
				r.edit(target)
			}
			if !co.Retracted && iconButton(c, "edit", m.Text("编辑评论"), "edit", hover).Clicked() {
				r.edit("comment:" + id)
			}
			cmd := "comment.retract"
			label, icon = m.Text("撤回评论"), "archive"
			if co.Retracted {
				cmd, label, icon = "comment.restore", m.Text("恢复评论"), "undo"
			}
			if iconButton(c, "retract", label, icon, hover).Clicked() {
				r.emit(cmd, Input{Target: id, ExpectedRevision: co.Revision})
			}
			if id == th.Root {
				cmd, label, icon = "thread.resolve", m.Text("解决话题"), "check"
				if th.Resolved {
					cmd, label, icon = "thread.reopen", m.Text("重新打开话题"), "reopen"
				}
				if iconButton(c, "resolve", label, icon, hover).Clicked() {
					r.emit(cmd, Input{Target: th.ID, ExpectedRevision: th.Revision})
				}

			}
		})
		if readOnly && id == th.Root {
			label := fmt.Sprintf(m.Text("跳转原位置 · %s"), origin)
			link := ui.ButtonBase(c.Key("working-origin")).Role(ui.RoleButton).Label(label).Tooltip(origin).MinWidth(0).Padding(2, 22)
			link.Children(func() {
				ui.Text(c, "↗ "+origin).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(0)
			})
			if link.Clicked() {
				r.emit("comment.locate", Input{Target: "thread:" + th.ID})
			}
		}
		if !folded {
			body := co.Body
			if co.Retracted {
				body = m.Text("评论已撤回")
			}
			ui.Column(c).FillWidth().MinWidth(0).Padding(2, 10, 4, commentBodyInset).Children(func() {
				ui.Text(c, body).Selectable().FillWidth().MinWidth(0)
			})
		}
	})

	if matchesComposer(r.model, th, id) {
		ui.Column(c).FillWidth().Padding(2, 10, 2, commentBodyInset).Children(func() {
			editor := r.model
			editor.EditorLabel = fmt.Sprintf(m.Text("回复 · %s"), m.CommentAuthor(co))
			if editor.Publish == "comment.edit" {
				editor.EditorLabel = m.Text("编辑评论")
			}
			r.actions = append(r.actions, renderComposer(c, editor, r.inputRuntime)...)
		})
		r.composerPlaced = true
	}
}

func (r *commentRenderer) descendants(id string, seen map[string]bool) int {
	if seen[id] {
		return 0
	}
	seen[id] = true
	n := 0
	for _, child := range r.children[id] {
		n += 1 + r.descendants(child, seen)
	}
	return n
}

func discussionPreludeBody(m Model) string {
	if m.Compact || m.SelectedEntry == nil {
		return ""
	}
	entry := *m.SelectedEntry
	if !m.Expanded || entry.Body == "" {
		return entry.Body
	}
	// The selected comment or the linked root of a converted Todo can supply the body.
	for _, co := range m.Comments {
		if co.Parent != "" || m.Collapsed[co.ID] || entry.Kind == "comment" && entry.ID != "thread:"+co.Thread {
			continue
		}
		if co.Retracted && entry.Kind != "comment" || !co.Retracted && co.Body != entry.Body {
			continue
		}
		for _, th := range m.Threads {
			if th.Root == co.ID {
				return ""
			}
		}
	}
	return entry.Body
}

const (
	inlineDiscussionEstimatedHeight float32 = 52
	inlineDiscussionMaxHeight       float32 = 320
	discussionOuterInset            float32 = 8
)

// RenderInline uses the same comment component, measuring its natural content
// height so short discussions do not leave fixed blank blocks between code lines.
// Long discussions keep a bounded scroll area; only native geometry is local.
func RenderInline(c *ui.Context, m Model, inputs ...*InputRuntime) ([]Action, float32) {
	inputRuntime := firstInput(inputs)
	inputRuntime.begin(m)
	c = c.Key(m.Scene)
	root := ui.Column(c).Fill().MinHeight(0)
	height := ui.Local(root, "inline-height", func() float32 { return inlineDiscussionEstimatedHeight })
	// Existing pixel positions still restore with the renderer that produced
	// them. In a mounted annotation keep a single composer and list identity.
	windowed := ui.Local(root, "inline-windowed", func() bool {
		return m.VirtualDiscussion && m.Error == "" && (m.Scroll == 0 || m.DiscussionReading.RowKey != "")
	})
	if *windowed {
		reading := m.DiscussionReading
		var actions []Action
		root.Children(func() {
			actions, reading = renderWindowedDiscussion(c, root, m, inputRuntime, height)
		})
		if reading != m.DiscussionReading {
			actions = append(actions, discussionScrollAction(reading, m.ListScroll))
		}
		return actions, *height
	}
	scroll := ui.Local(root, "inline-scroll", func() ui.ScrollState { return ui.ScrollState{Y: m.Scroll} })
	if m.Expanded {
		stdwidgets.ContainVerticalScroll(root, scroll)
	}
	expanded := ui.Local(root, "inline-expanded", func() bool { return m.Expanded })
	if m.Expanded && !*expanded {
		scroll.Y = m.Scroll
	}
	*expanded = m.Expanded
	actions := []Action{}
	root.Children(func() {
		ui.Scroll(c).TrackScroll(scroll).Fill().Padding(discussionOuterInset, 10).Children(func() {
			ui.Column(c).FillWidth().MinWidth(0).Draw(func(_ *ui.Painter, rect ui.Rect) {
				h := min(inlineDiscussionMaxHeight, rect.H+2*discussionOuterInset)
				if h != *height {
					*height = h
					c.Invalidate()
				}
			}).Children(func() {
				if m.Error != "" {
					ui.Text(c, m.Error).TextColor(c.Theme().Danger)
				}
				a, _ := renderComments(c, m, inputRuntime)
				actions = append(actions, a...)
			})
		})
	})
	if m.Expanded && scroll.Y != m.Scroll {
		actions = append(actions, Action{"collaboration.view", Input{Kind: "scroll", Body: fmt.Sprint(scroll.Y), Status: fmt.Sprint(m.ListScroll)}})
	}
	return actions, *height
}

func DraftLabel(d collaboration.Draft) string {
	if d.Anchor.Kind != "" {
		return collaboration.AnchorTag(d.Anchor.Kind)
	}
	if strings.HasPrefix(d.Kind, "anchor:") {
		return "评论草稿"
	}
	if strings.HasPrefix(d.Kind, "reply") {
		return "回复草稿"
	}
	if strings.HasPrefix(d.Kind, "comment:") {
		return "编辑评论"
	}
	if strings.HasPrefix(d.Kind, "thread:commit:") {
		return "提交评论"
	}
	if strings.HasPrefix(d.Kind, "thread:todo:") {
		return "Todo 评论"
	}
	return "Todo 草稿"
}
