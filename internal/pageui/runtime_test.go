package pageui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/pageview"
)

func TestPageHeaderScrollsWhenTabsOverflow(t *testing.T) {
	r := New()
	tabs := make([]pageview.Tab, 16)
	for i := range tabs {
		id := fmt.Sprintf("page-%d", i)
		tabs[i] = pageview.Tab{ID: id, ActivateKey: id, Title: fmt.Sprintf("Page %02d with a descriptive title", i)}
	}
	first, last := tabs[0], tabs[len(tabs)-1]
	v := pageview.HeaderValues{Scene: "header", Token: "frame", TabsIdentity: "roster", ActiveID: last.ID,
		Close: pageview.Control{Key: "close", Label: "Close page"}}
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) {
		actions = append(actions, r.RenderHeader(c, pageview.NewHeader(v, tabs, nil)).Actions...)
	}, 1100, 100)
	visible := func(tab pageview.Tab) {
		t.Helper()
		box, ok := tt.Find(tab.Title)
		close, _ := tt.Find("Close page")
		if !ok || box.X < 0 || box.X+box.W > close.X {
			t.Fatalf("%s outside the scrollable tab bar: %v, close=%v", tab.ID, box, close)
		}
	}
	visible(last)
	tt.SetSize(860, 100)
	visible(last)
	tt.Scroll(200, 16, -5000, 0)
	tt.Frame()
	visible(first)
	if err := tt.Click(first.Title); err != nil {
		t.Fatal(err)
	}
	if want := (Action{Scene: v.Scene, Token: v.Token, Key: first.ActivateKey, Source: "button"}); len(actions) != 1 || actions[0] != want || len(tt.Menu()) != 0 {
		t.Fatalf("overflowing tab did not select its original page: %+v (menu %v)", actions, tt.Menu())
	}
	actions = nil
	v.ActiveID = first.ID
	tt.Frame()
	visible(first)
	v.ActiveID = last.ID
	tt.Frame()
	visible(last)
	if len(actions) != 0 {
		t.Fatalf("reveal replayed page selection: %+v", actions)
	}
}

func TestPageHeaderBalancesVisibleGaps(t *testing.T) {
	r := New()
	frame := pageview.NewHeader(pageview.HeaderValues{Scene: "header", ActiveID: "todo"},
		[]pageview.Tab{{ID: "todo", Title: "Todo"}}, nil)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Height(32).FillWidth().Label("Top toolbar")
		r.RenderHeader(c, frame)
		ui.Row(c).Padding(3, 5).Children(func() { ui.Button(c, "Search").Label("Lower toolbar control") })
	}, 500, 120)
	top, topOK := tt.Find("Top toolbar")
	tab, tabOK := tt.Find("Todo")
	search, searchOK := tt.Find("Lower toolbar control")
	above, below := tab.Y-top.Y-top.H, search.Y-tab.Y-tab.H
	if !topOK || !tabOK || !searchOK || above < 0 || below < 0 || above > 16 || below > 16 || above-below > 1 || below-above > 1 {
		t.Fatalf("uneven visible tab spacing: above=%g below=%g (top=%v tab=%v search=%v)", above, below, top, tab, search)
	}
}

func TestTagReadingVersionInstallsSameDocumentAndReleasesPose(t *testing.T) {
	r := New()
	frame := pageview.NewTag(pageview.TagValues{Scene: "scene", Token: "token", DocumentID: "document", Ready: true, ReadingVersion: 1, Info: pageview.TagInfo{Name: "tag", OID: "object", TargetType: "commit"}}, nil, nil)
	tt := ui.NewTester(func(c *ui.Context) { r.RenderTag(c, frame) }, 600, 300)
	p := r.tags["scene"]
	p.scroll.X, p.scroll.Y = 7, 22
	old, _ := r.TagSource("scene").Read()
	v := frame.Values()
	v.ReadingVersion = 2
	v.Reading = pageview.Reading{X: 3, Y: 4}
	frame = pageview.NewTag(v, nil, nil)
	tt.Frame()
	fresh, _ := r.TagSource("scene").Read()
	if old.Version != 1 || fresh.Version != 2 || p.version != 2 {
		t.Fatal("same-document installation did not advance", old, fresh)
	}
	r.ReleaseTags(nil)
	if _, ok := r.TagSource("scene").Read(); ok {
		t.Fatal("released scene kept pose")
	}
}

func TestPageHeaderDoubleClickUsesActiveTabAndPreservesGestureAcrossActivation(t *testing.T) {
	r := New()
	tabs := []pageview.Tab{
		{ID: "history", Title: "History", ActivateKey: "activate-history", TopKey: "top-history"},
		{ID: "todo", Title: "Todo", ActivateKey: "activate-todo", TopKey: "top-todo"},
	}
	v := pageview.HeaderValues{Scene: "history-scene", TabsScene: "stable-tabs", Token: "history-token", TabsIdentity: "roster", ActiveID: "history"}
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) {
		report := r.RenderHeader(c, pageview.NewHeader(v, tabs, nil))
		for _, action := range report.Actions {
			actions = append(actions, action)
			if action.Key == "activate-todo" {
				v.Scene, v.Token, v.ActiveID = "todo-scene", "todo-token", "todo"
			}
		}
	}, 1100, 100)
	if err := tt.Click("Todo"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Todo"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 2 || actions[0].Key != "activate-todo" || actions[1].Key != "top-todo" || actions[1].Scene != "todo-scene" || actions[1].Token != "todo-token" {
		t.Fatalf("gesture lost or misrouted: %+v", actions)
	}
}
