package collaborationui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
)

func hasTodoReferences(m Model) bool {
	return m.SelectedTodo != nil && (m.SelectedTodo.Type == collaboration.TodoComposite || len(m.TodoReferences) != 0)
}

func renderReferenceHeader(c *ui.Context, m Model) []Action {
	var actions []Action
	todo := m.SelectedTodo
	ui.Row(c.Key("todo-reference-header")).FillWidth().MinWidth(0).Gap(6).Padding(3, 0).AlignItems(ui.Center).Children(func() {
		ui.Text(c, fmt.Sprintf(m.Text("引用（%d）"), len(m.TodoReferences))).Bold().Grow(1).MinWidth(0)
		if !todo.Archived && len(m.TodoReferences) < collaboration.MaxTodoItems {
			opening := ui.Local(c.Root(), "reference-add/"+m.Scene+"/"+todo.ID, func() uint64 { return 0 })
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
					if count == 24 {
						break
					}
				}
				if count == 0 {
					menu.Item(m.Text("当前列表没有可添加的条目")).Disabled(true)
				}
				*opening = todo.Revision
			}).Height(22).Padding(2, 5)
		}
	})
	return actions
}

func renderTodoReference(c *ui.Context, m Model, index int) []Action {
	item := m.TodoReferences[index]
	todo := m.SelectedTodo
	var actions []Action
	c = c.Key("todo-reference/" + item.ID)
	ui.Column(c).FillWidth().MinWidth(0).Gap(2).Padding(4, 0).Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Gap(5).AlignItems(ui.Center).Children(func() {
			title := item.Title
			if item.Status == "unavailable" {
				title = m.Text("原目标不可用")
			} else if item.TargetNumber != 0 {
				title = fmt.Sprintf("#%d · %s", item.TargetNumber, title)
			}
			if ui.Button(c.Key("open-reference"), fmt.Sprintf("#%d  %s", item.Number, title)).
				Label(fmt.Sprintf(m.Text("打开引用 #%d · %s"), item.Number, title)).Tooltip(title).
				Grow(1).MinWidth(0).Height(22).Padding(2, 5).Disabled(item.Status == "unavailable").Clicked() {
				actions = append(actions, Action{"todo.item.open", Input{Target: item.ID, Source: todo.ID, ExpectedRevision: todo.Revision}})
			}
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
						actions = append(actions, Action{"collaboration.view", Input{Kind: "edit", Target: "item-note:" + todo.ID + ":" + item.ID}})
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
	return Action{"todo.update", Input{Target: m.SelectedTodo.ID, ExpectedRevision: m.SelectedTodo.Revision, ItemChange: &edit}}
}
