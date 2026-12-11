package shellview

import "testing"

func TestRepositoryToolbarAndMenusAreDetachedInBothDirections(t *testing.T) {
	repos := []Repository{{Key: "one", Title: "original"}}
	order := []Order{{ID: "settings"}}
	toolbar := []Toolbar{{ID: "settings", Control: Control{Key: "open-settings"}}}
	menu := []MenuItem{{Control: Control{Label: "settings"}}}
	openMenu := []MenuItem{{Control: Control{Label: "new repository"}}}
	labels := []Label{{Key: "title", Text: "original"}}
	h := NewHeader(HeaderValues{Active: "one"}, repos, order, toolbar, openMenu, menu, nil, labels)
	repos[0].Title = "changed"
	order[0].ID = "changed"
	toolbar[0].Control.Key = "changed"
	menu[0].Control.Label = "changed"
	openMenu[0].Control.Label = "changed"
	labels[0].Text = "changed"
	h.Repositories()[0].Title = "getter"
	h.Order()[0].ID = "getter"
	h.Menu()[0].Control.Label = "getter"
	h.OpenMenu()[0].Control.Label = "getter"
	if h.Repositories()[0].Title != "original" || h.Order()[0].ID != "settings" || h.Toolbar("settings").Key != "open-settings" || h.Menu()[0].Control.Label != "settings" || h.OpenMenu()[0].Control.Label != "new repository" || h.Text("title") != "original" {
		t.Fatal("shell metadata shares writable container")
	}
}
