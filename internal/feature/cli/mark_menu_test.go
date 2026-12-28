package cli

import (
	"fmt"
	"testing"
	"xggit/internal/collaboration"
	"xggit/internal/pageview"
)

func TestMarkMenuKeepsOnlyPublicChoicesAndBindsTheirRevision(t *testing.T) {
	state := collaboration.State{Todos: map[string]collaboration.Todo{}}
	for i := 1; i <= 25; i++ {
		id := fmt.Sprintf("id-%02d", i)
		todo := collaboration.Todo{ID: id, Title: "title", Body: "hidden", Space: "s", PublicNumber: uint64(i), Revision: uint64(i + 50), Updated: int64(i)}
		switch i {
		case 25:
			todo.Space = "other"
		case 24:
			todo.Archived = true
		case 23:
			todo.PublicNumber = 0
		case 22:
			todo.Items = make([]collaboration.TodoItem, collaboration.MaxTodoItems)
		}
		state.Todos[id] = todo
	}
	options := MarkTodoChoices(state, "s")
	if len(options) != 20 || options[0].ID != "id-21" || options[19].ID != "id-02" || options[0].Body != "" || options[0].Space != "" {
		t.Fatal(options)
	}
	v := MarkMenuContext{Repository: "r", Page: "p", View: "view", Token: "frame"}
	groups := []MarkGroup{{Number: 16, Revision: 22, Actor: collaboration.Actor{Name: "甲"}, Items: []MarkItem{{Number: 17, Label: "标记"}, {Number: 18}}}}
	clear := func(label, target, revision string) pageview.Control {
		return pageview.Control{Key: target + "@" + revision, Label: label}
	}
	saved := map[string]collaboration.Request{}
	menus := v.Menus(groups, options, clear, func(key string, r collaboration.Request) { saved[key] = r })
	if len(menus) != 1 || menus[0].Clear.Key != "16@22" || len(saved) != 40 || len(menus[0].Saves) != 2 || len(menus[0].Saves[0].Choices) != 20 || menus[0].Descriptions[0] != "#17 · 甲 · 标记" || menus[0].Descriptions[1] != "#18 · 甲" {
		t.Fatal(menus)
	}
	key := "save-mark:17:id-21:71"
	r := saved[key]
	if r.Target != "id-21" || r.MarkNumber != 17 || r.ExpectedRevision != 71 || r.Repository != "r" || r.Page != "p" || r.ViewToken != "view" || r.RequestID != collaboration.Hash("frame"+key) || menus[0].Saves[0].Choices[0].Label != "#21 · title" {
		t.Fatal(r)
	}
	if no := v.Menus(groups, nil, clear, nil); len(no[0].Saves) != 0 || no[0].Clear != menus[0].Clear {
		t.Error("clear should remain without destinations")
	}
}
