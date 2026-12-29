package collaborationui

import (
	"fmt"

	"strings"
	"xggit/internal/viewui"

	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"

	"github.com/egoist/mygo/ui"
)

func hasTodoReferences(m Model) bool {
	return m.SelectedTodo != nil && (m.SelectedTodo.Type == collaboration.TodoComposite || len(m.TodoReferences) != 0)
}

func renderReferenceHeader(c *ui.Context, m Model) []Action {
	var actions []Action
	todo := m.SelectedTodo
	ui.Row(c.Key("todo-reference-header")).FillWidth().MinWidth(0).Gap(6).Padding(3, 0).AlignItems(ui.Center).Children(func() {
		ui.Text(c, fmt.Sprintf(m.Text("引用（%d）"), len(m.TodoReferences))).Bold().Shrink(0)
		if !todo.Archived && len(m.TodoReferences) < collaboration.MaxTodoItems {
			opening := ui.Local(c.Root(), "reference-add/"+m.Scene+"/"+todo.ID, func() uint64 { return 0 })
			picker := ui.Local(c.Root(), "reference-picker/"+m.Scene+"/"+todo.ID, func() referencePicker { return referencePicker{} })
			ui.MenuButton(c.Key("add-todo-reference"), m.Text("添加引用"), func(menu *ui.Menu) {
				sameRevision := *opening == todo.Revision
				count := 0
				for _, entry := range m.Entries {
					if entry.ID == todo.ID || entry.PublicNumber == 0 {
						continue
					}
					kind, target := "todo", entry.ID
					if id, ok := strings.CutPrefix(entry.ID, "thread:"); ok {
						kind, target = "thread", id
					}
					if menu.Item(fmt.Sprintf("#%d · %s", entry.PublicNumber, entry.Title)).Chosen() && sameRevision {
						actions = append(actions, referenceUpdate(m, collaborationview.ReferenceEdit{Action: "add", Kind: kind, Target: target}))
					}
					count++
					if count == 8 {
						break
					}
				}
				if count > 0 {
					menu.Separator()
				}
				if menu.Item(m.Text("搜索全部可引用项…")).Chosen() && sameRevision {
					*picker = referencePicker{open: true, revision: todo.Revision}
				}
				*opening = todo.Revision
			}).Height(22).Padding(2, 5)
			if picker.open {
				actions = append(actions, picker.render(c, m)...)
			}
		}
	})
	return actions
}

// The chooser owns only ephemeral text and keyboard focus. The selected
// public object still goes through the revision-bound todo.update route.
type referencePicker struct {
	open            bool
	revision        uint64
	query, selected string
	list            ui.ListState
}

func (p *referencePicker) render(c *ui.Context, m Model) []Action {
	if m.SelectedTodo.Revision != p.revision {
		p.open = false
		return nil
	}
	var actions []Action
	c = c.Key("reference-picker/" + m.SelectedTodo.ID)
	ui.Modal(c, &p.open, func() {
		w, h := c.Size()
		ui.Column(c).Width(min(504, max(180, w-56))).Height(min(400, max(152, h-64))).Gap(7).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, m.Text("添加引用 · 当前仓库")).Bold().Grow(1)
				if ui.Button(c, m.Text("取消")).Clicked() {
					p.open = false
				}
			})
			edit := viewui.TextInput(c, "reference-query", m.Scene+"/"+m.SelectedTodo.ID, p.query, viewui.TextDecoration{})
			field := edit.Element.FillWidth().AutoFocus().Placeholder(m.Text("按编号或标题搜索…")).Label(m.Text("搜索全部可引用项"))
			if field.Changed() {
				p.query = edit.Value
				p.selected = ""
			}
			query := strings.ToLower(strings.TrimSpace(p.query))
			rows := make([]int, 0, len(m.ReferenceChoices))
			idx := -1
			for i, item := range m.ReferenceChoices {
				if query != "" {
					num := fmt.Sprint(item.Number)
					if strings.HasPrefix(query, "#") {
						if query != "#" && query != "#"+num {
							continue
						}
					} else if query != num && !strings.Contains(strings.ToLower(item.Title), query) {
						continue
					}
				}
				if item.ID == p.selected {
					idx = len(rows)
				}
				rows = append(rows, i)
			}
			if len(rows) == 0 {
				p.selected = ""
				ui.Text(c, m.Text("没有匹配的引用")).TextColor(c.Theme().TextMuted)
				return
			}
			previous := p.selected
			if idx < 0 {
				idx = 0
			}
			if !field.Composing() {
				if field.Shortcut(0, ui.KeyDown) {
					idx = min(idx+1, len(rows)-1)
				}
				if field.Shortcut(0, ui.KeyUp) {
					idx = max(0, idx-1)
				}
			}
			p.selected = m.ReferenceChoices[rows[idx]].ID
			if previous != p.selected {
				p.list.ScrollIntoView(idx)
			}
			submit := !field.Composing() && !field.Changed() && field.Submitted() && previous == p.selected
			choose := func(id string) {
				if !p.open {
					return
				}
				target, thread := strings.CutPrefix(id, "thread:")
				kind := "todo"
				if thread {
					kind = "thread"
				}
				actions = append(actions, referenceUpdate(m, collaborationview.ReferenceEdit{Action: "add", Kind: kind, Target: target}))
				p.open = false
			}
			if submit {
				choose(p.selected)
			}
			p.list.Key = func(i int) any { return m.ReferenceChoices[rows[i]].ID }
			ui.List(c, &p.list, len(rows), func(i int) {
				item := m.ReferenceChoices[rows[i]]
				text := fmt.Sprintf("#%d · %s", item.Number, item.Title)
				b := ui.ButtonBase(c.Key(item.ID)).Role(ui.RoleButton).Label(text).Tooltip(text).FillWidth().MinWidth(0).Padding(5, 7).Radius(3)
				color := c.Theme().Text
				if idx == i {
					b.Background(c.Theme().Accent)
					color = c.Theme().AccentText
				} else if b.Hovered() {
					b.Background(c.Theme().SurfaceHover)
				}
				b.Children(func() { ui.Text(c, text).TextColor(color).FillWidth().SingleLine().Ellipsis("…") })
				if b.Clicked() && !field.Composing() {
					choose(item.ID)
				}
			}).Grow(1).FillWidth().MinHeight(0)
			ui.Text(c, fmt.Sprintf(m.Text("%d 项 · ↑↓ 选择 · ↵ 添加"), len(rows))).FontSize(11).TextColor(c.Theme().TextMuted)
		})
	})
	return actions
}

func renderTodoReference(c *ui.Context, m Model, index int) []Action {
	item := m.TodoReferences[index]
	todo := m.SelectedTodo
	var actions []Action
	c = c.Key("todo-reference/" + item.ID)
	ui.Column(c).FillWidth().MinWidth(0).Gap(3).Padding(5, 34, 5, 0).Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Gap(5).AlignItems(ui.Center).Children(func() {
			title := item.Title
			if item.Status == "unavailable" {
				title = m.Text("原目标不可用")
			} else if item.TargetNumber != 0 {
				title = fmt.Sprintf("#%d · %s", item.TargetNumber, title)
			}
			link := ui.ButtonBase(c.Key("open-reference")).Role(ui.RoleButton).Label(fmt.Sprintf(m.Text("打开引用 #%d · %s"), item.Number, title)).Tooltip(title).Grow(1).MinWidth(0).Height(22).Disabled(item.Status == "unavailable")
			if link.Hovered() {
				link.Background(c.Theme().SurfaceHover)
			}
			link.Children(func() {
				ui.Text(c, title).Bold().FillWidth().MinWidth(0).SingleLine().Ellipsis("…")
			})
			if link.Clicked() {
				actions = append(actions, Action{ID: "todo.item.open", Input: Input{Target: item.ID, Source: todo.ID, ExpectedRevision: todo.Revision}})
			}
			ui.Text(c, fmt.Sprintf(m.Text("引用 #%d"), item.Number)).FontSize(10).TextColor(c.Theme().TextMuted).Shrink(0)
			if !todo.Archived {
				label := fmt.Sprintf(m.Text("引用 #%d 操作"), item.Number)
				opening := ui.Local(c.Root(), "reference-edit/"+m.Scene+"/"+item.ID, func() uint64 { return 0 })
				ui.MenuButton(c.Key("reference-menu"), "⋯", func(menu *ui.Menu) {
					sameRevision := *opening == todo.Revision
					if menu.Item(m.Text("上移")).Disabled(index == 0).Chosen() && sameRevision {
						actions = append(actions, referenceUpdate(m, collaborationview.ReferenceEdit{Action: "move", ID: item.ID, Position: index}))
					}
					if menu.Item(m.Text("下移")).Disabled(index+1 == len(m.TodoReferences)).Chosen() && sameRevision {
						actions = append(actions, referenceUpdate(m, collaborationview.ReferenceEdit{Action: "move", ID: item.ID, Position: index + 2}))
					}
					if menu.Item(m.Text("编辑说明")).Chosen() && sameRevision {
						actions = append(actions, Action{ID: "collaboration.view", Input: Input{Kind: "edit", Target: "item-note:" + todo.ID + ":" + item.ID}})
					}
					if menu.Item(m.Text("移除引用")).Chosen() && sameRevision {
						actions = append(actions, referenceUpdate(m, collaborationview.ReferenceEdit{Action: "remove", ID: item.ID}))
					}
					*opening = todo.Revision
				}).Label(label).Height(22).Padding(2, 5)
			}
		})
		if item.Note != "" {
			ui.Text(c, item.Note).FillWidth().MinWidth(0).Selectable().FontSize(11)
		}
		if item.Status == "needs_check" {
			ui.Text(c, m.Text("打开时核对工作区版本")).FontSize(10).TextColor(c.Theme().TextMuted)
		}
		if item.Excerpt != "" {
			ui.Text(c, m.Text("分享时原文")).FontSize(10).TextColor(c.Theme().TextMuted)
			ui.Text(c, item.Excerpt).FillWidth().MinWidth(0).Selectable().FontSize(11)
		}
	})
	return actions
}

func referenceUpdate(m Model, edit collaborationview.ReferenceEdit) Action {
	return Action{ID: "todo.update", Input: Input{Target: m.SelectedTodo.ID, ExpectedRevision: m.SelectedTodo.Revision, ItemChange: &edit}}
}
