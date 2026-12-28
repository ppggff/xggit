package operations

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/operation"
	"xggit/internal/searchread"
)

func TestRecordLimitsDoNotMutateLiveInputs(t *testing.T) {
	s := Snapshot[string]{Version: 1, Complete: true}
	original := gitread.Query{Filters: make([]gitread.HistoryFilter, 129), Exact: make([]string, 257), Tips: make([]string, 257)}
	q := s.BoundedQuery(original.LimitLists)
	if s.Complete || q.Filters != nil || q.Exact != nil || q.Tips != nil || len(original.Tips) != 257 {
		t.Fatal("query limit")
	}
	s.Complete = true
	if got := s.References(3, func() map[string]bool { return map[string]bool{"z": true, "b": false, "a": true} }); !slices.Equal(got, []string{"a", "z"}) {
		t.Fatal(got)
	}
	if s.References(257, nil) != nil || s.Complete {
		t.Fatal("copied oversized refs")
	}
	s.Complete = true
	s.SetFavorites([]bookmark.Bookmark{{Label: "saved"}})
	if len(s.Stars) != 1 || !s.Complete {
		t.Fatal(s)
	}
	s.SetFavorites(make([]bookmark.Bookmark, 129))
	if s.Complete || len(s.Stars) != 1 {
		t.Fatal("favorite limit")
	}
	s.Complete = true
	ids := make([]string, 257)
	ids[0] = "first"
	if a := s.Selection(256, slices.Values(ids[:256])); len(a) != 256 || !s.Complete {
		t.Fatal("lost selection")
	}
	if a := s.Selection(257, nil); a != nil || s.Complete {
		t.Fatal("kept partial selection")
	}
	s.Complete = true
	dirs := s.Folders(slices.Values(ids))
	if s.Complete || len(dirs) != 256 || dirs[0] != "first" {
		t.Fatal("directory prefix")
	}
	s.Complete = true
	x, y := strings.Repeat("x", 4096), strings.Repeat("y", 4097)
	s.LimitText(&x, &y)
	if s.Complete || len(y) != 4096 || len(x) != 4096 {
		t.Fatal("text limit")
	}
	s.Complete = true
	subset := make([]searchread.Target, 257)
	selected, dirs := ids, ids
	folds := map[string]bool{}
	for i := range 257 {
		folds[strconv.Itoa(i)] = true
	}
	s.LimitPage(&subset, &selected, &dirs, &folds)
	if s.Complete || subset != nil || dirs != nil || selected != nil || folds != nil {
		t.Fatal("kept oversized restored values")
	}
	s.Complete = true
	var check Snapshot[string]
	if json.Unmarshal(s.Encode(), &check) != nil || !check.Complete || check.Version != 1 {
		t.Fatal("encoded state")
	}
	page := strings.Repeat("p", operation.MaxStateBytes)
	s.Page = &page
	if got := string(s.Encode()); got != `{"Version":1,"Complete":false}` {
		t.Fatal("fallback size", len(got))
	}
}

func TestRetainedFormUsesDeclaredFieldsInOrder(t *testing.T) {
	d := feature.CommandSpec{ID: "test", Parameters: []feature.Parameter{{Name: "x", Type: "string"}, {Name: "absent"}, {Name: "y", Type: "number"}}}
	id, fields, err := Form(d, json.RawMessage(`{"extra":true,"y":7,"x":"name"}`))
	if err != nil || id != d.ID || len(fields) != 2 || fields[0].Name != "x" || fields[0].Value != "name" || fields[1].Value != "7" {
		t.Fatal(id, fields, err)
	}
	for _, text := range []string{"{", `{"x":7}`} {
		if id, f, e := Form(d, json.RawMessage(text)); e == nil || id != "" || f != nil {
			t.Fatal(text)
		}
	}
}
