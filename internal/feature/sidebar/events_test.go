package sidebar

import (
	"math"
	"testing"
	"xggit/internal/navigationview"
)

func TestSidebarNativeEventsUseOnlyTheCurrentProjection(t *testing.T) {
	v := navigationview.Reading{Version: 2}
	if ok, err := AcceptPosition(v, 2); err != nil || !ok {
		t.Fatal(err)
	}
	v.Position.Offset = -1
	if ok, err := AcceptPosition(v, 2); err != nil || ok {
		t.Fatal("transient inset")
	}
	v.Position.Offset = math.NaN()
	if _, err := AcceptPosition(v, 2); err == nil {
		t.Fatal("NaN")
	}
	e := Event{Kind: navigationview.Preference, Name: "query", Value: "dev", Scene: "s", Token: "original", Source: "button"}
	run := func(e Event) (Step, error) { return e.Interpret("s", "original", "current") }
	step, err := run(e)
	if err != nil || !step.Continue("completed") || step.Continue("accepted") || step.ID != "sidebar.configure" || *step.Input.Query != "dev" {
		t.Fatal(step, err)
	}
	for _, name := range []string{"mode", "sort"} {
		e.Name = name
		if z, err := run(e); err != nil || z.Continue("completed") || z.Input.Mode+z.Input.Sort != "dev" {
			t.Fatal(z, err)
		}
	}
	e.Name = "invalid"
	if _, err := run(e); err == nil {
		t.Fatal("preference")
	}
	e.Kind = navigationview.Navigate
	e.Target = "row"
	e.Direction = "activate"
	if z, err := run(e); err != nil || z.ID != "sidebar.navigate" || z.Input.Target != "row" || z.Input.ProjectionToken != "current" || z.Input.Repository != "" || z.Input.Page != "" {
		t.Fatal(z, err)
	}
	e.Kind = navigationview.Expand
	e.Enabled = true
	if z, err := run(e); err != nil || z.ID != "tree.expand" || !*z.Input.Expanded || z.Input.Tree != "sidebar" || z.Input.ProjectionToken != "current" {
		t.Fatal(z, err)
	}
	e.Kind = navigationview.SidebarMenu
	if z, err := run(e); err != nil || !z.Choose || z.ID != "" {
		t.Fatal(z, err)
	}
	for _, alter := range []func(*Event){func(e *Event) { e.Token = "current" }, func(e *Event) { e.Scene = "stale" }, func(e *Event) { e.Kind = 255 }, func(e *Event) { e.Source = "cli" }} {
		x := e
		alter(&x)
		if _, err := run(x); err == nil {
			t.Fatal(x)
		}
	}
}
