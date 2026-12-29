package body

import (
	"slices"
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestReaderTargetsCheckTheRightDocumentSideAndToken(t *testing.T) {
	t0 := ReaderTarget{Scope: "page", Side: "source", Source: "version", Token: "live"}
	if t0.CheckSide() != nil || t0.CheckPage("version", true) != nil || t0.CheckProjection("live") != nil {
		t.Fatal("live reader refused")
	}
	if t0.CheckProjection("new") == nil || t0.CheckPage("other", true) == nil || t0.CheckPage("version", false) == nil {
		t.Fatal("accepted stale content")
	}
	if err := t0.CheckPage("other", false); err.Error() != "文件内容已变化，请重新查询" {
		t.Fatal("source check must precede visibility")
	}
	s := sourceForPlacement(t)
	if !s.ReaderVisible(pagekind.History, 1, "source", nil) || s.ReaderVisible(pagekind.History, 0, "source", nil) || !s.ReaderVisible(pagekind.Artifact, 0, "source", nil) || s.ReaderVisible(pagekind.History, 0, "hidden", nil) {
		t.Fatal("source side")
	}
	t0.Side = "old"
	if t0.CheckPage("version", false) == nil || s.ReaderVisible(pagekind.History, 0, "old", nil) {
		t.Fatal("invisible diff")
	}
	if key := t0.PageIdentity("run", "repository", "page", "version", "doc"); key != cmdkernel.Key([]any{"run", "page", "repository", "page", "version", "old", "doc"}) {
		t.Fatal("page identity")
	}
	for key, want := range map[string]string{"diagnostic": "日志正文已变化，请重新查询", "command-output": "命令结果已变化，请重新查询"} {
		t0.Scope = key
		if t0.CheckSide() == nil || t0.CheckSource("other").Error() != want {
			t.Fatal(key)
		}
		t0.Side = "source"
		if t0.CheckSide() != nil {
			t.Fatal("source", key)
		}
		id, lifetime := t0.TextIdentity("r", "scene", "s", "doc", "editor")
		next, kept := t0.TextIdentity("r", "scene", "s", "other", "editor")
		if id == next || lifetime != kept || lifetime != "r:"+key+":editor" {
			t.Fatal("edit and mount lifetimes collapsed")
		}
		t0.Side = "old"
	}
	c := gitread.Comparison{Old: "left", New: "right"}
	if ReaderSource("path", "rev", c, 1, 0) == ReaderSource("path", "rev", c, 1, 1) {
		t.Fatal("side lost")
	}
}
func TestReaderObservationOrderDetachedCursorAndDelivery(t *testing.T) {
	var got []string
	sources := ReaderSources{Page: true, Definition: true, Editing: "id", Output: true, Diagnostic: true}
	sources.Each(func(side string) bool { return side != "old" }, func(scope, source, side string) { got = append(got, scope+"/"+source+"/"+side) })
	if !slices.Equal(got, []string{"page//source", "page//new", "diagnostic//source", "definition/id/source", "command-output//source"}) {
		t.Fatal(got)
	}
	c := UIContentState{Sides: []UIContentSide{{Target: "old"}, {Target: "new", GoTo: UIContentGoTo{Target: &UIContentPosition{Line: 42}}}}}
	out, ok := c.Observed("page", "source", "new", "token")
	if !ok || out.Token != "token" || out.GoTo.Target == nil {
		t.Fatal(out)
	}
	out.GoTo.Target.Line = 5
	if c.Sides[1].GoTo.Target.Line != 42 {
		t.Fatal("shared goto")
	}
	if _, ok := c.Observed("page", "source", "absent", "token"); ok {
		t.Fatal("unknown side supplied content")
	}
	if _, ok := (*UIContentState)(nil).Observed("page", "source", "new", "token"); ok {
		t.Fatal("absent document")
	}
	if v, f := (ReaderUpdate{FocusText: true, Reveal: true}).PageDelivery(Viewport{version: 3}); v.Version() != 4 || v.Delivery().Kind != "reveal" || v.Delivery().Version != 4 || f != "body" {
		t.Fatal(v, f)
	}
	if v, f := (ReaderUpdate{Focus: "find"}).PageDelivery(Viewport{version: 6}); v.Version() != 7 || v.Delivery().Kind != "" || f != "find" {
		t.Fatal(v, f)
	}
	r := ReaderRequest{Mode: "find", Source: "original"}
	bound := r.Bound("s", "p", "resolved", "doc")
	if r.Source != "original" || bound.Address.Page != "p" || bound.Address.Mode != "find" || bound.Address.Source != "resolved" || bound.Identity != "doc" {
		t.Fatal("reader edit rebound incorrectly")
	}
}
