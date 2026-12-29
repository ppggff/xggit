package undo

import (
	"reflect"
	"slices"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/workspacesnapshot"
)

type sampleFilter []string

func (f sampleFilter) Clone() sampleFilter { return slices.Clone(f) }

type sampleCodec struct{}

func (sampleCodec) EncodeFilter(v sampleFilter) workspacesnapshot.AppFilterState {
	return workspacesnapshot.AppFilterState{Context: slices.Clone(v)}
}
func (sampleCodec) DecodeFilter(v workspacesnapshot.AppFilterState) sampleFilter {
	return slices.Clone(v.Context)
}
func (sampleCodec) EncodePage(v *[]string) *workspacesnapshot.AppSavedPage {
	if v == nil {
		return nil
	}
	return &workspacesnapshot.AppSavedPage{Selected: slices.Clone(*v)}
}
func (sampleCodec) DecodePage(v *workspacesnapshot.AppSavedPage) *[]string {
	if v == nil {
		return nil
	}
	out := slices.Clone(v.Selected)
	return &out
}
func (sampleCodec) DetachedPage(v []string) []string { return slices.Clone(v) }

type sampleCandidate = Candidate[sampleFilter, []string, sampleCodec]
type checkedRule struct{ rule }

func (checkedRule) ValidEntry(c sampleCandidate, run bool) bool { return c.PageID != "" || !run }
func TestStoredEntryCodecAndOwnership(t *testing.T) {
	closed := []string{"s"}
	v := sampleCandidate{Stored: Stored[sampleFilter, []string]{Kind: "edit", ID: "original", PageID: "tab", Closed: &closed, Before: sampleFilter{"a"}, After: sampleFilter{"b"}}}
	key := Key(v)
	v.Origin = &Reference{Version: 1, CommandID: "apply", ExecutionID: "exec", Effect: "edit.applied", Sequence: 1, Token: cmdkernel.StateToken{Run: "run"}, PayloadKey: key}
	v.Group = &Group{Root: "a", Revision: 2, Definition: "user.one", Name: "n", Count: 2}
	entries := SaveEntries([]sampleCandidate{v})
	if Key(v) != key || SaveEntries([]sampleCandidate{}) != nil {
		t.Fatal("metadata in payload")
	}
	wire := EncodeStack[sampleCodec](entries)
	got := DecodeStack[sampleCodec, sampleFilter, []string](wire)
	if !reflect.DeepEqual(got, entries) {
		t.Fatal("record changed", got)
	}
	wire[0].Before.Context[0] = "x"
	wire[0].Closed.Selected[0] = "x"
	wire[0].Origin.Sequence = 2
	if got[0].Before[0] != "a" || (*got[0].Closed)[0] != "s" || got[0].Origin.Sequence != 1 || !reflect.DeepEqual(got, entries) {
		t.Fatal("wire alias")
	}
	catalog, err := Register([]checkedRule{{rule{"edit", "edit.applied"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if catalog.Origin("edit") != "edit.applied" || catalog.Origin("other") != "" {
		t.Fatal("registry")
	}
	bad := v.Record()
	bad.StarIndex = -1
	decoded := LoadEntries[sampleCodec](append(entries, bad), catalog.Lookup)
	if len(decoded) != 1 {
		t.Fatal(decoded)
	}
	s := FromStacks(decoded, nil)
	(*v.Closed)[0] = "outside"
	v.Before[0] = "outside"
	v.Origin.Sequence = 99
	top, action, reason := Ready(s, false, false, catalog.Lookup)
	if reason != "" || action.Kind() != "edit" || Key(top) != key || top.Origin.Sequence != 1 || (*top.Closed)[0] != "s" {
		t.Fatal(top, reason)
	}
	if _, _, reason := Ready(s, false, true, catalog.Lookup); reason == "" {
		t.Fatal("busy")
	}
	top.PageID = ""
	if _, _, reason := Ready(FromStacks([]sampleCandidate{top}, nil), false, false, catalog.Lookup); reason == "" {
		t.Fatal("invalid live page")
	}
}

func TestPendingFavoriteMoveSharesIDButNoUnpublishedReceipt(t *testing.T) {
	c := sampleCandidate{Stored: Stored[sampleFilter, []string]{Kind: "favorite", Latest: &Reference{}}}
	u, r, reserved := c.PendingMove([]Stored[sampleFilter, []string]{c.Record()}, nil, false, "", func() string { return "reservation" })
	if len(u) != 0 || len(r) != 1 || reserved != "reservation" || r[0].ID != reserved || r[0].Latest != nil || c.Latest == nil || c.ID != "" {
		t.Fatal("undo recovery")
	}
	u, r, id := c.PendingMove(u, r, true, reserved, nil)
	if len(u) != 1 || len(r) != 0 || id != reserved || u[0].ID != reserved || u[0].Latest != nil {
		t.Fatal("redo recovery")
	}
}
