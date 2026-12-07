package historyread

import (
	"reflect"
	"testing"
	"xggit/internal/gitread"
)

func TestPrepareInputsMigratesIndependentFiltersAndOwnsValues(t *testing.T) {
	current := Inputs{Text: "unsent", Kind: "提交", Path: "src", Since: "2025-01-01", Until: "2025-02-01", Filters: []gitread.HistoryFilter{{Path: "existing"}}, Draft: gitread.HistoryFilter{Path: "draft"}}
	before := current.Clone()
	next, err := PrepareInputs(current, InputChange{Mode: "add", Filter: gitread.HistoryFilter{Path: " docs ", Since: "2025-06-01"}})
	want := []gitread.HistoryFilter{{Path: "existing"}, {Path: "src", Since: "2025-01-01", Until: "2025-02-01"}, {Path: "docs", Since: "2025-06-01"}}
	if err != nil || !reflect.DeepEqual(next.Filters, want) || next.Path != "" || next.Since != "" || next.Draft != (gitread.HistoryFilter{}) || !reflect.DeepEqual(current, before) {
		t.Fatal(err, next, current)
	}
	duplicate, err := PrepareInputs(next, InputChange{Mode: "add", Filter: want[2]})
	if err != nil || len(duplicate.Filters) != 3 {
		t.Fatal(err, duplicate)
	}
	next.Filters[0].Path = "changed"
	if current.Filters[0].Path != "existing" || duplicate.Filters[0].Path != "existing" {
		t.Fatal("shared filter backing array")
	}
	if _, err = PrepareInputs(current, InputChange{Mode: "add", Filter: gitread.HistoryFilter{Path: " "}}); err == nil {
		t.Fatal("empty unrestricted term")
	}
	file, err := PrepareInputs(Inputs{Path: "tracked.go", Since: "yesterday"}, InputChange{Mode: "add", File: true, Filter: gitread.HistoryFilter{Path: "doc"}})
	if err != nil || file.Path != "tracked.go" || file.Filters[0].Path != "" {
		t.Fatal(err, file)
	}
}
func TestPrepareSearchAndClearDoNotExecuteOrChangeOtherInputs(t *testing.T) {
	original := Inputs{Text: "draft", Kind: "作者", Regexp: true, Filters: []gitread.HistoryFilter{{Path: "src"}}, Path: "old", Draft: gitread.HistoryFilter{Since: "draft"}}
	next, err := PrepareInputs(original, InputChange{Mode: "search", Text: "", TextSet: true})
	if err != nil || next.Text != "" || next.Kind != "作者" || !next.Regexp || next.Path != "old" || len(next.Filters) != 1 {
		t.Fatal(err, next)
	}
	clear, err := PrepareInputs(next, InputChange{Mode: "clear"})
	if err != nil || clear.Text != "" || clear.Kind != "提交" || clear.Regexp || clear.Filters != nil || clear.Path != "" || clear.Draft != (gitread.HistoryFilter{}) {
		t.Fatal(err, clear)
	}
	if _, err := PrepareInputs(original, InputChange{Mode: "unknown"}); err == nil {
		t.Fatal("unknown semantic operation accepted")
	}
}
