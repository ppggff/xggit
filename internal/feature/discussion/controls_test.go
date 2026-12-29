package discussion

import (
	"slices"
	"testing"
	"time"

	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
	"xggit/internal/pagekind"
)

func TestEditorProposalsKeepDraftAndPanelIdentity(t *testing.T) {
	m := collaborationview.Model{Scene: "base", PanelKey: "panel", NewTarget: "create", ScrollKey: "list", Publish: "comment.create", Draft: collaboration.Request{DraftID: "d", Target: "frozen"}}
	stamp, c := MountEditor(State{}, &m)
	scene, serial := stamp.Scene(false, "", 3)
	if scene != "base/4" || serial != 4 {
		t.Fatal(scene, serial)
	}
	if old, n := stamp.Scene(true, scene, 9); old != scene || n != 9 {
		t.Fatal(old, n)
	}
	type action = collaborationview.Action
	type input = collaborationview.Input
	events := []action{{ID: "composer.publish", Input: input{Target: "wrong", Title: "after"}}, {ID: "collaboration.draft", Input: input{Body: "edit"}}, {ID: "composer.start"}}
	for a := range Actions(events) {
		if a.ID != "collaboration.draft" {
			t.Fatal(a)
		}
		break
	}
	var ids []string
	for a := range Actions(events) {
		id, r, ok := c.Command(stamp.Panel, a)
		if !ok || r.Repository != "" || r.Page != "" {
			t.Fatal(id, r, ok)
		}
		ids = append(ids, id)
		if Composer(a.ID) && (r.Target != "frozen" || r.DraftID != "d" || r.Body != a.Input.Body || r.Title != a.Input.Title) {
			t.Fatal(r)
		}
		if a.ID == "composer.start" && (r.Kind != "edit" || r.Target != "create") {
			t.Fatal(r)
		}
	}
	if !slices.Equal(ids, []string{"collaboration.draft", "comment.create", "collaboration.view"}) || c.Draft.Title != "" {
		t.Fatal(ids)
	}
	for _, bad := range []action{{ID: "composer.start"}, {ID: "composer.publish"}, {ID: "collaboration.view", Input: input{Kind: "invented"}}, {ID: "todo.update"}, {ID: "clipboard.copy", Input: input{Kind: "draft"}}, {ID: "settings.open"}} {
		if _, _, ok := (&Controls{}).Command("", bad); ok {
			t.Fatal(bad)
		}
	}
	for _, test := range []struct{ kind, target, source string }{{"scroll", "list", "panel"}, {"expand", "panel", ""}, {"edit", "drafts", ""}} {
		_, r, ok := c.Command(stamp.Panel, action{ID: "collaboration.view", Input: input{Kind: test.kind, Target: "drafts", Reading: &collaboration.DiscussionAnchor{}}})
		if !ok || r.Target != test.target || r.Source != test.source {
			t.Fatal(r)
		}
	}
	_, r, ok := c.Command("", action{ID: "todo.update", Input: input{ItemChange: &collaborationview.ReferenceEdit{ID: "ref", Action: "move"}}})
	if !ok || len(r.ItemChanges) != 1 || r.ItemChanges[0].ID != "ref" {
		t.Fatal(r)
	}
	for _, row := range []struct {
		id, kind string
		want     ControlTarget
	}{
		{"collaboration.view", "edit", ControlTarget{Settings: true, Target: "drafts"}},
		{"todo.item.open", "", ControlTarget{Page: true, Target: "drafts", Source: "todo", Revision: "23"}},
		{"comment.locate", "", ControlTarget{Page: true, Target: "drafts"}},
		{"clipboard.copy", "todo-number", ControlTarget{Page: true, Kind: "todo-number", Target: "drafts"}},
		{"thread.resolve", "", ControlTarget{}},
	} {
		id, r, ok := c.Command("", action{ID: row.id, Input: input{Kind: row.kind, Source: "todo", ExpectedRevision: 23, Target: "drafts"}})
		if !ok || Route(row.id, id, r) != row.want {
			t.Fatal(row, id, r, ok)
		}
	}
}
func TestDiscussionFrameDemandsAndLocalMidnight(t *testing.T) {
	now := time.Date(2026, 2, 3, 23, 4, 5, 6, time.FixedZone("offset", 19800))
	if LocalDayMillis(now) != time.Date(2026, 2, 3, 0, 0, 0, 0, now.Location()).UnixMilli() {
		t.Fatal(now)
	}
	in := RenderInput{Notes: Todo().WithView(View{Selected: "t", Branch: "main", Query: "query"}), Kind: pagekind.Todo}
	v := PanelContext{Page: "p", Repository: "s", Hidden: true}
	m := in.Panel(v, sameText)
	if m.Repository != "s" || m.Scene != "p/collaboration" || m.Selected != "t" || m.Query != "query" || !m.DetailsHidden || m.Error != "协作存储不可用" || !in.NeedsIndex(false) || in.NeedsIndex(true) {
		t.Fatal(m.Scene, m.Error)
	}
	in.Kind = pagekind.Working
	if !in.NeedsLocations(true) || in.NeedsLocations(false) {
		t.Fatal("working summary")
	}
	in.Inline = true
	v.Failure = "reason"
	if in.NeedsLocations(true) || in.Panel(v, sameText).Error != "reason" {
		t.Fatal("inline")
	}
}
