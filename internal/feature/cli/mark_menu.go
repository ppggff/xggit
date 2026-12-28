package cli

import (
	"fmt"
	"xggit/internal/collaboration"
	"xggit/internal/pageview"
)

// MarkTodoChoices returns only the public facts needed by a popup.
// Published order and the first twenty eligible entries are significant.
func MarkTodoChoices(state collaboration.State, space string) []collaboration.Todo {
	var choices []collaboration.Todo
	for _, entry := range collaboration.Entries(state, space) {
		t := state.Todos[entry.ID]
		if t.ID != "" && t.PublicNumber != 0 && !t.Archived && len(t.Items) < collaboration.MaxTodoItems {
			choices = append(choices, collaboration.Todo{ID: t.ID, Title: t.Title, Revision: t.Revision, PublicNumber: t.PublicNumber})
			if len(choices) == 20 {
				break
			}
		}
	}
	return choices
}

type MarkMenuContext struct{ Repository, Page, View, Token string }

func (v MarkMenuContext) Menus(groups []MarkGroup, choices []collaboration.Todo, clearButton func(label, target, revision string) pageview.Control, bind func(key string, request collaboration.Request)) []pageview.MarkMenu {
	marks := []pageview.MarkMenu{}
	for _, g := range groups {
		clear := clearButton(fmt.Sprintf("清除 %s 的标记 #%d", g.Actor.Name, g.Number), fmt.Sprint(g.Number), fmt.Sprint(g.Revision))
		mark := pageview.MarkMenu{Clear: clear}
		for _, item := range g.Items {
			title := fmt.Sprintf("#%d · %s", item.Number, g.Actor.Name)
			if item.Label != "" {
				title += " · " + item.Label
			}
			mark.Descriptions = append(mark.Descriptions, title)
			if saves := v.saveMenu(choices, item.Number, bind); len(saves.Choices) != 0 {
				mark.Saves = append(mark.Saves, saves)
			}
		}
		marks = append(marks, mark)
	}
	return marks
}
func (v MarkMenuContext) saveMenu(choices []collaboration.Todo, number uint64, bind func(key string, request collaboration.Request)) pageview.MarkSaveMenu {
	menu := pageview.MarkSaveMenu{Label: fmt.Sprintf("将 #%d 加入 Todo", number)}

	for _, todo := range choices {
		key := fmt.Sprintf("save-mark:%d:%s:%d", number, todo.ID, todo.Revision)
		request := collaboration.Request{Repository: v.Repository, Page: v.Page, Target: todo.ID,
			ExpectedRevision: todo.Revision, MarkNumber: number, ViewToken: v.View, RequestID: collaboration.Hash(v.Token + key)}
		bind(key, request)
		menu.Choices = append(menu.Choices, pageview.Control{Key: key, Label: fmt.Sprintf("#%d · %s", todo.PublicNumber, todo.Title)})
	}
	return menu
}
