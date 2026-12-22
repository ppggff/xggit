// Package collaborationui renders detached collaboration values and proposes commands.
package collaborationui

import "xggit/internal/stdwidgets"

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
	"xggit/internal/viewui"
)

type Action struct {
	ID    string
	Input Input
}

// Input contains only an interaction with the rendered surface. The host
// supplies the source, page, composer, document and persistence identities.
type Input struct {
	Kind, Target, Title, Body, Status, Source string
	ExpectedRevision                          uint64
	Reading                                   *collaboration.DiscussionAnchor
	ItemChange                                *collaborationview.ReferenceEdit
}
type Model = collaborationview.Model

type todoListReading struct {
	list     ui.ListState
	reported float32
	revealed uint64
}

func Render(c *ui.Context, m Model, inputs ...*InputRuntime) []Action {
	inputRuntime := firstInput(inputs)
	inputRuntime.begin(m)
	actions := []Action{}
	emit := func(id string, r Input) {
		actions = append(actions, Action{id, r})
	}
	view := func(kind, target string) {
		emit("collaboration.view", Input{Kind: kind, Target: target})
	}
	c = c.Key(m.Scene)
	root := ui.Column(c).Fill().MinHeight(0)
	scrollKey := "scroll/" + m.Selected + "/" + m.ScrollKey
	scroll := ui.Local(root, scrollKey, func() ui.ScrollState { return ui.ScrollState{Y: m.Scroll} })
	reportedScroll := ui.Local(root, "reported/"+scrollKey, func() float32 { return m.Scroll })
	if *reportedScroll != m.Scroll {
		scroll.Y = m.Scroll
	}
	rows := m.Entries
	if rows == nil {
		for _, t := range m.Todos {
			rows = append(rows, collaboration.Entry{ID: t.ID, Kind: "todo", Tag: "普通 Todo", Title: t.Title,
				Body: t.Body, Status: t.Status, Revision: t.Revision, Archived: t.Archived, Anchor: t.Anchor, PublicNumber: t.PublicNumber,
				Created: t.Created, CreatedBy: t.Actor.Name, LastActivity: max(t.Created, t.Updated)})
		}
	}
	outside := m.SelectedEntry != nil
	if outside {
		for _, row := range rows {
			if row.ID == m.SelectedEntry.ID {
				outside = false
				break
			}
		}
	}
	listY := m.ListScroll
	var reveal uint64
	reading := m.DiscussionReading
	mode := ui.Local(root, "discussion-mode/"+m.PanelKey, func() discussionMode { return discussionUndecided })
	renderDetail := func() {
		if m.Publish == "todo.create" || m.Publish == "todo.update" {
			actions = append(actions, renderComposer(c, m, inputRuntime)...)
			return
		}
		if !m.Compact {
			ui.Column(c.Key("todo-detail-bar")).FillWidth().MinWidth(0).Shrink(0).Children(func() {
				todoTitleRow(c).Children(func() {
					if m.SelectedEntry != nil {
						entry := *m.SelectedEntry
						done := entry.Status == "done"
						if todoTitleCheckbox(c, &done, fmt.Sprintf(m.Text("完成：%s"), entry.Title), entry.Archived).Changed() {
							actions = append(actions, statusAction(entry, done))
						}
						match := m.SearchMatches[entry.ID]
						if copy, clicked := entryNumber(c, m, entry, todoNumberHighlight(m, entry, match)...); clicked {
							actions = append(actions, copy)
						}
						heading := entry.Title
						if entry.Kind == "comment" {
							heading = m.Text(entry.Tag)
						}
						ranges := match.Title
						if entry.Kind == "comment" {
							ranges = nil
							if heading == entry.Tag {
								ranges = match.Tag
							}
						}
						ui.RichText(c, viewui.HighlightedSpans(heading, ranges, m.MatchBackground, m.MatchText)...).
							Bold().SingleLine().Ellipsis("…").Grow(1).MinWidth(0).Tooltip(heading)
						if outside {
							ui.Text(c, m.Text("筛选外")).FontSize(10).TextColor(c.Theme().Warning).Shrink(0)
						}
						if todoSourceLink(c, m, entry.Anchor) {
							emit("comment.locate", Input{Target: entry.ID})
						}
						if entry.Kind == "todo" {
							ui.Text(c, m.Text(entry.Tag)).FontSize(10).TextColor(c.Theme().TextMuted).SingleLine().Shrink(0)
							if iconButton(c, "edit-todo", m.Text("编辑 Todo"), "edit", true).Clicked() {
								view("edit", "todo:"+entry.ID)
							}
							cmd, label := "todo.archive", m.Text("归档 Todo")
							if entry.Archived {
								cmd, label = "todo.restore", m.Text("恢复 Todo")
							}
							if iconButton(c, "archive-todo", label, "archive", true).Clicked() {
								emit(cmd, Input{Target: entry.ID, ExpectedRevision: entry.Revision})
							}
						}
					} else {
						ui.Text(c, m.Text("选择 Todo 或评论")).TextColor(c.Theme().TextMuted)
					}
				})
				ui.Box(c).FillWidth().Height(1).Shrink(0).Background(c.Theme().Border)
			})
		}
		prelude := func() bool {
			if m.Recovered && m.Publish != "" {
				ui.Column(c.Key("recovered-comment-frame")).FillWidth().MinWidth(0).Gap(3).Padding(6, 8).Border(1, c.Theme().Border).Radius(3).Children(func() {
					ui.Text(c, m.RecoveryLabel).FontSize(11).TextColor(c.Theme().TextMuted).Selectable().FillWidth()
					if m.RecoveryCurrent != "" {
						ui.Text(c, m.Text("最新正文")).FontSize(11).TextColor(c.Theme().TextMuted)
						ui.Text(c, m.RecoveryCurrent).Selectable().FillWidth()
					}
					actions = append(actions, renderComposer(c, m, inputRuntime)...)
				})
				return true
			}
			if m.Publish == "todo.create-from-thread" {
				actions = append(actions, renderComposer(c, m, inputRuntime)...)
				return true
			}

			return false
		}
		if m.VirtualDiscussion && *mode == discussionUndecided && m.Expanded {
			*mode = discussionComplete
			if m.DiscussionReading.RowKey != "" || m.Scroll == 0 && len(m.Comments) >= virtualDiscussionThreshold {
				*mode = discussionWindowed
			}
		}
		if *mode == discussionWindowed && !(m.Recovered && m.Publish != "") && m.Publish != "todo.create-from-thread" {
			var report []Action
			report, reading = renderWindowedDiscussion(c, root, m, inputRuntime, nil)
			actions = append(actions, report...)
			if m.WorkingHistory && m.HistoryOpen && m.Expanded {
				actions = append(actions, renderWorkingCommentHistory(c, m)...)
			}
			return
		}
		ui.Scroll(c.Key("discussion/"+m.Selected+"/"+m.ScrollKey)).TrackScroll(scroll).Grow(1).FillWidth().MinHeight(0).Padding(8, 10).Children(func() {
			if prelude() {
				return
			}
			r := commentRenderer{model: m}
			r.prelude(c, discussionPreludeBody(m))
			actions = append(actions, r.actions...)
			if hasTodoReferences(m) {
				actions = append(actions, renderReferenceHeader(c, m)...)
				for i := range m.TodoReferences {
					actions = append(actions, renderTodoReference(c, m, i)...)
				}
			}
			commentActions, _ := renderComments(c, m, inputRuntime)
			actions = append(actions, commentActions...)
			if m.WorkingHistory && m.HistoryOpen && m.Expanded {
				actions = append(actions, renderWorkingCommentHistory(c, m)...)
			}
		})
	}
	root.Children(func() {
		if m.Error != "" {
			ui.Text(c, m.Error).TextColor(c.Theme().Danger)
			return
		}
		if m.HeaderOnly() {
			r := commentRenderer{model: m, inputRuntime: inputRuntime}
			root.Padding(5, 10)
			r.header(c)
			actions = append(actions, r.actions...)
			return
		}
		if m.Compact {
			renderDetail()
			return
		}
		viewui.ToolbarRow(c.Key("todo-search-toolbar")).Children(func() {
			actions = append(actions, todoSearch(c, m, inputRuntime)...)
			ui.MenuButton(c.Key("todo-filter"), m.Text("筛选"), func(menu *ui.Menu) {
				menu.Submenu(m.Text("类型标签"), func(child *ui.Menu) {
					for _, option := range todoTypeFilters {
						if child.Item(m.Text(option.label)).Checked(m.Tag == option.value).Chosen() {
							view("tag", option.value)
						}
					}
				})
				menu.Submenu(m.Text("完成状态"), func(child *ui.Menu) {
					for _, option := range todoStatusFilters {
						if child.Item(m.Text(option.label)).Checked(m.Filter == option.value).Chosen() {
							emit("collaboration.view", Input{Kind: "filter", Title: m.Query, Status: option.value})
						}
					}
				})
				menu.Submenu(m.Text("分支 / Tag"), func(child *ui.Menu) {
					if child.Item(m.Text("全部引用")).Checked(m.Branch == "").Chosen() {
						view("branch", "")
					}
					for _, ref := range m.References {
						if child.Item(ref).Checked(m.Branch == ref).Chosen() {
							view("branch", ref)
						}
					}
				})
			}).Height(24).Padding(3, 5)
			if iconButton(c, "new-todo", m.Text("新建 Todo"), "plus", true).Clicked() {
				view("edit", "todo:new")
			}
			iconButton(c, "more", m.Text("Todo 管理"), "more", true).Size(24, 24).Menu(func(menu *ui.Menu) {
				if menu.Item(m.Text("新建组合 Todo")).Chosen() {
					view("edit", "todo:new-composite")
				}
				if menu.Item(m.Text("草稿")).Chosen() {
					view("edit", "drafts")
				}
			})
			ui.Text(c, fmt.Sprintf(m.Text("%d 条"), len(rows))).FontSize(10).TextColor(c.Theme().TextMuted)
		})
		hasTag := m.Tag != "" && m.Tag != "all"
		if hasTag || m.Branch != "" || m.Filter != "" || m.FilterNotice != "" {
			ui.Row(c.Key("todo-filter-chips")).FillWidth().MinWidth(0).Wrap().Gap(5).Padding(2, 6).Children(func() {
				if hasTag {
					if ui.Button(c.Key("todo-tag-filter-chip"), fmt.Sprintf(m.Text("类型：%s"), m.Text(todoFilterLabel(todoTypeFilters, m.Tag)))+" ×").Height(22).Clicked() {
						view("tag", "")
					}
				}
				if m.Branch != "" {
					branch := []rune(m.Branch)
					label := m.Branch
					if len(branch) > 24 {
						label = "…" + string(branch[len(branch)-24:])
					}
					if ui.Button(c.Key("todo-branch-filter-chip"), label+" ×").Label(fmt.Sprintf(m.Text("清除分支筛选：%s"), m.Branch)).Tooltip(m.Branch).MaxWidth(240).Height(22).Clicked() {
						view("branch", "")
					}
				}
				if m.Filter != "" {
					if ui.Button(c.Key("todo-status-filter-chip"), fmt.Sprintf(m.Text("状态：%s"), m.Text(todoFilterLabel(todoStatusFilters, m.Filter)))+" ×").Height(22).Clicked() {
						emit("collaboration.view", Input{Kind: "filter", Title: m.Query})
					}
				}
				if m.FilterNotice != "" {
					ui.Text(c, m.Text(m.FilterNotice)).FontSize(11).TextColor(c.Theme().TextMuted)
				}
			})
		}
		height := m.Split
		if height <= 0 {
			height = 230
		}
		draft := ui.Local(root, "split", func() float32 { return height })
		pending := ui.Local(root, "split-pending", func() bool { return false })
		if !*pending {
			*draft = height
		}
		renderList := func() {
			selected := -1
			matchRow := -1
			for i, e := range rows {
				if e.ID == m.Selected {
					selected = i
				}
				if e.ID == m.LocateTarget {
					matchRow = i
				}
			}
			numberWidth := todoNumberWidth(c, rows)
			headerHeight := c.Theme().Space(8)
			rowHeight := max(headerHeight, float32(18)+2*c.Theme().Space(1.5))
			state := ui.Local(root, "todo-table", func() todoListReading { return todoListReading{reported: -1} })
			list := &state.list
			if state.reported != m.ListScroll {
				row := int(m.ListScroll / rowHeight)
				stdwidgets.RestorePosition(list, stdwidgets.ListPosition{Row: row, Offset: float64(m.ListScroll - float32(row)*rowHeight)})
			}
			if m.LocateReveal != 0 && state.revealed != m.LocateReveal {
				if matchRow >= 0 {
					list.ScrollTo(matchRow, ui.Center)
				}
				state.revealed = m.LocateReveal
				reveal = m.LocateReveal
			}
			list.Selected = &selected
			list.Key = func(i int) any { return rows[i].ID }
			ui.Column(c).Fill().MinHeight(0).Clip().Children(func() {
				if len(rows) == 0 {
					ui.Row(c).FillWidth().Padding(8, 10).Gap(8).AlignItems(ui.Center).Children(func() {
						filtered := hasTag || m.Filter != "" || m.Branch != "" || m.Query != ""
						text := m.Text("暂无待处理事项，点 + 新建")
						if filtered {
							text = m.Text("没有符合当前筛选的 Todo")
						}
						ui.Text(c, text).TextColor(c.Theme().TextMuted).FontSize(12).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
						if filtered && !hasTag && m.Branch == "" && ui.Button(c.Key("clear-empty-filter"), m.Text("清除条件")).Tooltip(m.Text("清除搜索和状态筛选")).Clicked() {
							emit("collaboration.view", Input{Kind: "filter"})
						}
					})
				}
				// Clip MyGo's built-in header and its divider above the list viewport.
				var table ui.Element
				viewui.ListHover(c, m.NoRowHover).Grow(1).FillWidth().Clip().Children(func() {
					table = ui.Table(c.Key("todos"), list, todoColumns(), len(rows), func(i, col int) {
						e := rows[i]
						match := m.SearchMatches[e.ID]
						switch col {
						case 0:
							done := e.Status == "done"
							// Center in the space through the start of the title text, including the table's title-cell inset.
							checkbox := ui.Checkbox(c.Key(e.ID), &done, "").MarginStart(c.Theme().Space(2.5)).
								Label(fmt.Sprintf(m.Text("完成：%s"), e.Title)).Disabled(e.Archived)
							if checkbox.Changed() {
								actions = append(actions, statusAction(e, done))
							}
						case 1:
							ui.Row(c).Height(18).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
								if e.ID == m.LocateTarget {
									ui.Box(c.Key("current-match")).Absolute().Left(-6).Top(2).Width(3).Height(14).Radius(1).Background(c.Theme().Focus).PassThrough()
								}
								if numberWidth > 0 {
									ui.Row(c).Width(numberWidth).Shrink(0).Children(func() {
										if copy, clicked := entryNumber(c, m, e, todoNumberHighlight(m, e, match)...); clicked {
											actions = append(actions, copy)
										}
									})
								}
								title, ranges := e.Title, match.Title
								if match.Snippet != "" {
									title, ranges = match.Snippet, match.Excerpt
								}
								ui.RichText(c, viewui.HighlightedSpans(title, ranges, m.MatchBackground, m.MatchText)...).
									SingleLine().Ellipsis("…").Shrink(1).MinWidth(0).Tooltip(title).PassThrough()
							})
						default:
							if col == 2 && m.Text(e.Tag) == e.Tag && len(match.Tag) > 0 {
								todoMetadataCell(c, m, e, col, viewui.HighlightedSpans(e.Tag, match.Tag, m.MatchBackground, m.MatchText)...)
							} else {
								todoMetadataCell(c, m, e, col)
							}
						}
					}).FillWidth().Grow(1).Margin(-(headerHeight + 1), 0, 0, 0).Label(m.Text("Todo 列表"))
				})

				if table.Changed() && selected >= 0 && selected < len(rows) && rows[selected].ID != m.Selected {
					view("select", rows[selected].ID)
				}
			})
			pos := stdwidgets.SnapshotPosition(list)
			listY = float32(pos.Row)*rowHeight + float32(pos.Offset)
			state.reported = listY
		}
		if m.DetailsHidden {
			ui.Column(c.Key("todo-list-only")).Fill().MinHeight(0).Children(renderList)
			*pending = false
			return
		}
		// Constrain the displayed split during note editing, never the saved
		// user preference. Measure the pane after filter chips have wrapped.
		room := ui.Column(c.Key("todo-split-room")).Fill().MinHeight(0)
		if strings.HasPrefix(m.Draft.Kind, "item-note:") && room.Bounds().H > 0 {
			*draft = min(*draft, max(float32(40), room.Bounds().H-138))
		}
		var split ui.Element
		room.Children(func() {
			split = ui.SplitVertical(c, draft, renderList, renderDetail).Fill().Label("layout-resize/todo")
		})
		if split.Changed() {
			*pending = true
		}
		if *pending && !stdwidgets.PointerHeld(c) {
			emit("collaboration.view", Input{Kind: "split", Body: fmt.Sprint(max(float32(80), *draft))})
			*pending = false
		}
	})
	if reading != m.DiscussionReading {
		action := discussionScrollAction(reading, listY)
		action.Input.ExpectedRevision = reveal
		actions = append(actions, action)
	} else if scroll.Y != m.Scroll || listY != m.ListScroll || reveal != 0 {
		emit("collaboration.view", Input{Kind: "scroll", Body: fmt.Sprint(scroll.Y), Status: fmt.Sprint(listY), ExpectedRevision: reveal})
	}
	*reportedScroll = scroll.Y
	return actions
}

func discussionScrollAction(reading collaboration.DiscussionPosition, listY float32) Action {
	return Action{"collaboration.view", Input{
		Kind: "scroll",
		Body: fmt.Sprint(reading.Offset), Status: fmt.Sprint(listY),
		Reading: &collaboration.DiscussionAnchor{RowKey: reading.RowKey, Ordinal: reading.Ordinal},
	}}
}

func statusAction(e collaboration.Entry, done bool) Action {
	cmd, target, status := "todo.status", e.ID, "open"
	if done {
		status = "done"
	}
	if e.Kind == "comment" {
		target = strings.TrimPrefix(e.ID, "thread:")
		cmd = "thread.reopen"
		if done {
			cmd = "thread.resolve"
		}
	}
	return Action{cmd, Input{Target: target, Status: status, ExpectedRevision: e.Revision}}
}

type todoFilterOption struct{ value, label string }

var todoTypeFilters = []todoFilterOption{
	{"", "全部类型"}, {"todo", "所有 Todo"}, {"composite", "组合 Todo"}, {"comment", "所有评论"},
	{"todo-comment", "Todo 评论"}, {"commit", "提交评论"}, {"comparison", "比较评论"},
	{"working", "工作区评论"}, {"line", "Diff 行评论"}, {"repo", "仓库评论"},
}
var todoStatusFilters = []todoFilterOption{
	{"", "未完成"}, {"done", "已完成 / 已解决"}, {"all", "全部状态"}, {"archived", "已归档"},
}

func todoFilterLabel(options []todoFilterOption, value string) string {
	for _, option := range options {
		if option.value == value {
			return option.label
		}
	}
	return value
}
func short(s string) string {
	r := []rune(s)
	if len(r) > 42 {
		return string(r[:42]) + "…"
	}
	return s
}
func todoTitleRow(c *ui.Context) ui.Element {
	return ui.Row(c.Key("todo-title-bar")).FillWidth().MinWidth(0).MinHeight(24).Shrink(0).
		Padding(3, 8).Gap(6).AlignItems(ui.Center).Background(c.Theme().Surface)
}

func todoTitleCheckbox(c *ui.Context, checked *bool, label string, disabled bool) ui.Element {
	return ui.Checkbox(c.Key("title-checkbox"), checked, "").Label(label).Disabled(disabled)
}

// Both layouts capture title and body before submitting any draft or publish proposal.
func renderComposer(c *ui.Context, m Model, inputRuntime *InputRuntime) []Action {
	if m.Publish == "" {
		return nil
	}
	actions := []Action{}
	emit := func(id string, r Input) {
		actions = append(actions, Action{id, r})
	}
	view := func(kind, target string) {
		emit("collaboration.view", Input{Kind: kind, Target: target})
	}
	inputError := ui.Local(c.Root(), "input-error/"+m.Draft.DraftID, func() string { return "" })
	composer := ui.Column(c.Key("composer/"+m.Draft.DraftID)).FillWidth().Gap(3).Padding(4, 0)
	noteEditor := strings.HasPrefix(m.Draft.Kind, "item-note:")
	inlineTodo := !noteEditor && (m.Publish == "todo.create" || m.Publish == "todo.update")
	if inlineTodo || noteEditor {
		composer.Fill().MinWidth(0).MinHeight(0).Gap(0).Padding(0)
	}
	composer.Children(func() {
		d := m.Draft
		changed, retry, composing := false, false, false
		var collapse, publish ui.Element
		feedback := func(c *ui.Context) {
			if m.LocationUnavailable {
				ui.Text(c, m.Text("请回到工作区重新选择位置。原草稿可在这里编辑和复制。")).TextColor(c.Theme().TextMuted)
			} else if m.Conflict {
				ui.Text(c, m.Text("原记录已更新；草稿未被覆盖。请对照上方最新正文后再决定。")).TextColor(c.Theme().Danger)
				if ui.Button(c, m.Text("保留我的正文，使用最新版本重试")).Clicked() {
					view("rebase", "")
				}
			}
			if m.Unsaved {
				ui.Text(c, m.Text("草稿尚未落盘，内容已保留。请重试保存。")).TextColor(c.Theme().Danger)
				retry = ui.Button(c, m.Text("重试保存草稿")).Clicked()
			}
		}
		title := func(c *ui.Context) {
			in := viewui.TextInput(c, "title", m.Scene+"/"+d.DraftID, d.Title, viewui.TextDecoration{})
			in.Element.Label(m.Text("Todo 标题")).Placeholder(m.Text("事项标题"))
			if inlineTodo {
				if m.Publish == "todo.create" {
					ui.Text(c, m.Text("新建中")).FontSize(10).TextColor(c.Theme().TextMuted).Shrink(0)
				}
				in.Element.Grow(1).MinWidth(0).Height(18).Padding(0).
					Border(0, c.Theme().Border).Background(c.Theme().Surface).FontWeight(600)
			} else {
				in.Element.FillWidth()
			}
			composing = in.Element.Composing()
			if inputRuntime != nil {
				inputRuntime.title = in.Observation
				inputRuntime.hasTitle = true
			}
			if in.Element.Changed() {
				d.Title = in.Value
				changed = true
			}
		}
		body := func(c *ui.Context) {
			value := d.Body
			ctx := c.Key("body/" + d.DraftID)
			in, value, observation := stdwidgets.TextField(ctx, "discussion/"+m.Scene+"/"+d.DraftID, value, true)
			in.FillWidth()
			if inlineTodo {
				in.Label(m.Text("Todo 正文")).Placeholder(m.Text("填写事项说明…")).Grow(1).MinHeight(32).Padding(2, 0)
			} else if noteEditor {
				in.Label(m.Text("引用说明")).Placeholder(m.Text("填写引用说明…")).Grow(1).MinHeight(24).Padding(5, 7).Background(c.Theme().Surface).Radius(4).Border(1, c.Theme().Border)
				if in.Focused() {
					in.Border(1, c.Theme().Focus)
				}
			} else {
				height := float32(52)
				if m.Compact {
					// Match the wrapped body without changing the native input or its scroll state.
					height = 64
					if w := in.Bounds().W - 10; w > 0 && value != "" {
						_, measured := c.MeasureText(w, ui.Span{Text: value, Size: c.Theme().FontSize})
						height = min(136, max(height, measured+12))
					}
				}
				in.Label(m.Text("讨论草稿")).Placeholder(m.Text("输入内容…")).Height(height).Padding(2, 4)
			}
			if inputRuntime != nil {
				inputRuntime.body = observation
			}
			if in.Changed() {
				d.Body = value
				changed = true
			}
			composing = composing || in.Composing()
		}
		mention := func(c *ui.Context) {
			if len(m.MentionAuthors) == 0 {
				return
			}
			ui.MenuButton(c.Key("mention-author"), "@", func(menu *ui.Menu) {
				for _, author := range m.MentionAuthors {
					if menu.Item(fmt.Sprintf("%s · #%d", author.Name, author.Number)).Chosen() && !composing {
						separator := " "
						if d.Body == "" || strings.HasSuffix(d.Body, " ") || strings.HasSuffix(d.Body, "\n") {
							separator = ""
						}
						d.Body += fmt.Sprintf("%s@#%d ", separator, author.Number)
						changed = true
					}
				}
			}).Label(m.Text("提及 AI 作者")).Disabled(composing).Height(22).Padding(0, 5)
		}
		if inlineTodo {
			entry := m.SelectedEntry
			if entry != nil && entry.ID != d.Target {
				entry = nil
			}
			todoTitleRow(c).Children(func() {
				done, titleLabel := false, d.Title
				if entry != nil {
					done, titleLabel = entry.Status == "done", entry.Title
				} else if m.Publish == "todo.create" {
					titleLabel = m.Text("新建 Todo")
				}
				todoTitleCheckbox(c, &done, fmt.Sprintf(m.Text("完成：%s"), titleLabel), true)
				title(c)
				tag := "普通 Todo"
				if d.TodoType == collaboration.TodoComposite {
					tag = "组合 Todo"
				}
				if entry != nil {
					if todoSourceLink(c, m, entry.Anchor) {
						emit("comment.locate", Input{Target: entry.ID})
					}
					tag = entry.Tag
				}
				ui.Text(c, m.Text(tag)).FontSize(10).TextColor(c.Theme().TextMuted).SingleLine().Shrink(0)
				collapse = ui.Button(c.Key("collapse-editor"), m.Text("收起")).Height(18).Shrink(0).Padding(1, 6).
					Tooltip(m.Text("收起并保留草稿 · Esc"))
				label, tooltip := m.Text("保存"), m.Text("保存 Todo · ⌘↵")
				if m.Publish == "todo.create" {
					label, tooltip = m.Text("创建 Todo"), m.Text("创建 Todo · ⌘↵")
				}
				publish = ui.PrimaryButton(c.Key("publish"), label).Height(18).Shrink(0).Padding(1, 6).Tooltip(tooltip)
			})
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(c.Theme().Border)
			ui.Column(c.Key("todo-draft-description")).FillWidth().Grow(1).MinHeight(0).Padding(8, 10).Gap(4).Children(func() {
				if m.Recovered {
					ui.Text(c, m.RecoveryLabel).FontSize(11).TextColor(c.Theme().TextMuted).Selectable().FillWidth()
				}
				current := m.RecoveryCurrent
				if m.Conflict && entry != nil {
					current = strings.TrimSpace(entry.Title + "\n" + entry.Body)
				}
				if m.Conflict && current != "" {
					ui.Text(c, m.Text("最新标题与正文")).FontSize(11).TextColor(c.Theme().TextMuted)
					ui.Text(c, current).Selectable().FillWidth()
				}
				feedback(c)
				body(c)
				if len(m.MentionAuthors) != 0 {
					ui.Row(c).FillWidth().Children(func() { mention(c) })
				}
			})
		} else if noteEditor {
			heading := m.Text("编辑引用说明")
			for _, ref := range m.TodoReferences {
				if d.Kind == "item-note:"+d.Target+":"+ref.ID {
					heading += fmt.Sprintf(" · "+m.Text("引用 #%d"), ref.Number)
					if ref.TargetNumber != 0 {
						heading += fmt.Sprintf(" → #%d", ref.TargetNumber)
					}
					heading += " · " + ref.Title
					break
				}
			}
			ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(5).Padding(4, 44, 4, 10).Shrink(0).Children(func() {
				ui.Text(c, heading).Bold().MinWidth(0).Grow(1).SingleLine().Ellipsis("…").Tooltip(heading)
				collapse = ui.Button(c.Key("collapse-editor"), m.Text("收起")).Label(m.Text("收起（保留草稿）")).Tooltip(m.Text("收起并保留草稿 · Esc")).Height(22).Shrink(0)
				publish = ui.PrimaryButton(c.Key("publish"), m.Text("保存说明")).Tooltip(m.Text("保存说明 · ⌘↵")).Height(22).Shrink(0)
			})
			ui.Column(c).FillWidth().MinHeight(0).Grow(1).Padding(2, 44, 5, 10).Gap(4).Children(func() {
				feedback(c)
				body(c)
				count, limit := len(d.Body), collaboration.MaxTodoItemNote
				text := fmt.Sprintf(m.Text("%d / %d 字节"), count, limit)
				color := c.Theme().TextMuted
				if count > limit {
					color = c.Theme().Danger
					text = fmt.Sprintf(m.Text("超出 %d 字节，缩短后可保存"), count-limit) + " · " + text
				}
				ui.Text(c, text).FontSize(11).TextColor(color).Shrink(0).SingleLine().Ellipsis("…").Tooltip(text)
			})
		} else {
			feedback(c)
			if m.Publish == "todo.create-from-thread" {
				title(c)
			}
			box := ui.Column(c.Key("reply-box")).FillWidth().MinWidth(0).Gap(1).Padding(4, 6).
				Radius(c.Theme().Radius).Border(1, c.Theme().Border).Background(c.Theme().Surface)
			if box.FocusWithin() {
				box.Border(1, c.Theme().Focus)
			}
			box.Children(func() {
				body(c)
				ui.Row(c).FillWidth().Gap(4).Justify(ui.End).Children(func() {
					mention(c)
					collapse = iconButton(c, "collapse-editor", m.Text("收起（保留草稿）"), "close", true).Tooltip(m.Text("收起（保留草稿） · Esc"))
					publish = iconButton(c, "publish", m.Text("发布评论或保存 Todo"), "send", true).Tooltip(m.Text("发布评论或保存 Todo · ⌘↵"))
				})
			})
		}
		valid := len(d.Title) <= 512 && len(d.Body) <= 32768
		if changed || retry {
			if valid {
				*inputError = ""
				emit("collaboration.draft", Input{Title: d.Title, Body: d.Body})
			} else {
				*inputError = "本次输入超过限制（标题 512 字节、正文 32 KiB），未接受此次修改，原草稿保持。"
			}
		}
		// Return remains a line break; active IME candidates stay in the native input.
		collapseKey := composer.Shortcut(0, ui.KeyEscape)
		publishKey := composer.Shortcut(ui.Cmd, ui.KeyEnter)
		canPublish := valid && !m.LocationUnavailable && (!noteEditor || len(d.Body) <= collaboration.MaxTodoItemNote)
		publish.Disabled(!canPublish)
		if collapse.Clicked() || !composing && collapseKey {
			view("edit", "")
		} else if canPublish && (publish.Clicked() || !composing && publishKey) {
			emit("composer.publish", Input{Title: d.Title, Body: d.Body})
		}
		if *inputError != "" {
			ui.Text(c, m.Text(*inputError)).TextColor(c.Theme().Danger)
		}
	})
	return actions
}
