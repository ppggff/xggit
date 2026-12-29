package connectionform

import (
	"errors"
	"slices"
	"testing"

	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
)

func TestReportBindsSceneAndOnlyAdvancesCompletedEdits(t *testing.T) {
	v := connectionview.Values{PanelToken: "catalog", DraftToken: "draft", Scene: "scene"}
	model := connectionview.New(v, []connectionview.Field{{InputKey: "name"}, {}}, nil, nil, nil, nil, nil)
	stale := errors.New("stale")
	if _, err := Begin(model, func() error { return stale }); err != stale {
		t.Fatal(err)
	}
	if keys := InputKeys(model, []string{"query"}); !slices.Equal(keys, []string{"query", "name"}) {
		t.Fatal(keys)
	}
	if RecordReading(connectionview.Reading{}, nil) == nil || RecordReading(connectionview.Reading{}, func(connectionview.Reading) error { return stale }) != stale {
		t.Fatal("reading")
	}
	events, err := Begin(model, func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	original := Tokens{Panel: "catalog", Draft: "draft"}
	live := original
	tokens := func() Tokens { return live }
	action := connectionui.Action{Scene: v.Scene, PanelToken: v.PanelToken, DraftToken: v.DraftToken, Source: "button", Kind: connectionview.SelectRow, Value: "a"}
	for _, bad := range []func(*connectionui.Action){
		func(v *connectionui.Action) { v.Scene = "old" }, func(v *connectionui.Action) { v.PanelToken = "old" }, func(v *connectionui.Action) { v.DraftToken = "old" }, func(v *connectionui.Action) { v.Source = "unknown" },
	} {
		test := action
		bad(&test)
		if _, err := events.Next(test, nil, nil); err == nil {
			t.Fatalf("accepted %+v", test)
		}
	}
	for _, now := range []Tokens{{Panel: "old", Draft: "draft"}, {Panel: "catalog", Draft: "old"}} {
		if _, err := events.Next(action, func() Tokens { return now }, nil); err == nil {
			t.Fatal(now)
		}
	}
	cancel := action
	cancel.Kind = connectionview.CancelJob
	if next, err := events.Next(cancel, tokens, nil); err != nil || !next.Cancel || next.Job != "a" {
		t.Fatal(next, err)
	}
	if _, err := events.Next(action, tokens, func(Tokens, connectionui.Action) (Order, error) { return Order{}, stale }); err != stale {
		t.Fatal(err)
	}
	other := events
	if _, err := other.Next(action, tokens, func(Tokens, connectionui.Action) (Order, error) {
		return Order{Arguments: map[string]any{"bad": make(chan int)}}, nil
	}); err == nil {
		t.Fatal("encoding failure")
	}
	order := func(expected Tokens, a connectionui.Action) (Order, error) {
		if expected != live {
			t.Fatal(expected, live)
		}
		return Order{Command: "select", Arguments: map[string]any{"row": a.Value}, Continues: true}, nil
	}
	next, err := events.Next(action, tokens, order)
	if err != nil || next.Command != "select" || string(next.Arguments) != "{\"row\":\"a\"}" || next.Source != "button" {
		t.Fatal(next, err)
	}
	live.Draft = "updated"
	if events.Advance(next, "pending", nil) || events.Advance(Dispatch{}, "completed", nil) || !events.Advance(next, "completed", tokens) {
		t.Fatal("advance")
	}
	if _, err := events.Next(action, tokens, nil); err == nil {
		t.Fatal("old editor")
	}
	action.Kind, action.Value = connectionview.ActivateRow, "b"
	if _, err := events.Next(action, tokens, nil); err == nil {
		t.Fatal("different row")
	}
	action.Value = "a"
	if _, err := events.Next(action, tokens, order); err != nil {
		t.Fatal(err)
	}
}
