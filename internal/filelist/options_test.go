package filelist

import (
	"encoding/json"
	"testing"

	"xggit/internal/workspacesnapshot"
)

func options(filter string, whole, flat bool, sort string, folders bool) Options {
	return Restore(filter, workspacesnapshot.AppFilesLayout{WholeTree: whole, FlatFiles: flat},
		workspacesnapshot.AppFilesOrder{FileSort: sort, FilesFoldersFirst: folders})
}

func TestSavedValuesRoundTrip(t *testing.T) {
	for _, filter := range []string{"", " 你好/a B "} {
		for _, whole := range []bool{false, true} {
			for _, flat := range []bool{false, true} {
				for _, sort := range []string{"", SortName, SortNameDescending} {
					for _, folders := range []bool{false, true} {
						o := options(filter, whole, flat, sort, folders)
						f, layout, order := o.Saved()
						if f != filter || layout.WholeTree != whole || layout.FlatFiles != flat || order.FileSort != sort || order.FilesFoldersFirst != folders {
							t.Fatalf("saved %q %+v %+v", f, layout, order)
						}
						if Restore(f, layout, order) != o {
							t.Fatalf("restore changed %+v", o)
						}
					}
				}
			}
		}
	}
}

func TestUnknownSortRestoresAsDefault(t *testing.T) {
	for _, sort := range []string{SortDefault, "newer-build", "NAME"} {
		o := options("", false, false, sort, false)
		if o != (Options{}) || o.Order().Sort != SortDefault {
			t.Fatalf("%q restored as %+v", sort, o)
		}
		if _, _, order := o.Saved(); order.FileSort != "" {
			t.Fatalf("%q was saved again as %q", sort, order.FileSort)
		}
	}
}

// State tokens encode Options, so every value has to reach the encoding.
func TestEncodingDistinguishesEveryValue(t *testing.T) {
	seen := map[string]Options{}
	for _, filter := range []string{"", "a"} {
		for _, whole := range []bool{false, true} {
			for _, flat := range []bool{false, true} {
				for _, sort := range []string{"", SortName, SortNameDescending} {
					for _, folders := range []bool{false, true} {
						o := options(filter, whole, flat, sort, folders)
						raw, err := json.Marshal(o)
						if err != nil {
							t.Fatal(err)
						}
						if other, ok := seen[string(raw)]; ok {
							t.Fatalf("%+v and %+v both encode as %s", o, other, raw)
						}
						seen[string(raw)] = o
					}
				}
			}
		}
	}
}

func TestChanges(t *testing.T) {
	tests := []struct {
		name         string
		before, want Options
		change       func(Options) Change
	}{
		{"filter keeps scope", options("", true, false, SortName, true), options("a", true, false, SortName, true), func(o Options) Change { return o.FilterChange("a", true) }},
		{"clear leaves all paths", options("a", true, false, "", false), options("", false, false, "", false), func(o Options) Change { return o.FilterChange("", true) }},
		{"clear keeps flat list", options("a", true, true, "", false), options("", true, true, "", false), func(o Options) Change { return o.FilterChange("", true) }},
		{"clear outside a tree", options("a", true, false, "", false), options("", true, false, "", false), func(o Options) Change { return o.FilterChange("", false) }},
		{"loaded ends flat list", options("a", true, true, "", false), options("a", false, false, "", false), func(Options) Change { return ScopeChange(false) }},
		{"all keeps flat list", options("a", false, true, "", false), options("a", true, true, "", false), func(Options) Change { return ScopeChange(true) }},
		{"scope sets text", options("a", false, false, "", false), options("", true, false, "", false), func(Options) Change { return ScopeChange(true).WithFilter("") }},
		{"list needs all paths", options("a", false, false, "", true), options("a", true, true, "", true), func(Options) Change { return LayoutChange(true, true) }},
		{"list of changes", options("", false, false, "", false), options("", false, true, "", false), func(Options) Change { return LayoutChange(true, false) }},
		{"tree keeps all paths", options("", true, true, "", false), options("", true, false, "", false), func(Options) Change { return LayoutChange(false, true) }},
		{"order only", options("a", true, true, "", false), options("a", true, true, SortNameDescending, true), func(Options) Change { return OrderChange(Order{Sort: SortNameDescending, FoldersFirst: true}) }},
		{"default order", options("a", true, false, SortName, true), options("a", true, false, "", false), func(Options) Change { return OrderChange(Order{Sort: SortDefault}) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.change(tt.before).Apply(tt.before); got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

// The read for "all paths" can end after more typing; its result must not bring
// back the text that started it.
func TestSplitFilterKeepsLaterText(t *testing.T) {
	start := options("", false, false, SortName, false)
	filter, rest, ok := ScopeChange(true).WithFilter("first").SplitFilter()
	if !ok {
		t.Fatal("filter was not split")
	}
	typed := filter.Apply(start)
	if typed != options("first", false, false, SortName, false) {
		t.Fatalf("prefix changed more than the text: %+v", typed)
	}
	if got := rest.Apply(typed.WithFilter("later")); got != options("later", true, false, SortName, false) {
		t.Fatalf("late result replaced the text: %+v", got)
	}
	if _, _, ok := rest.SplitFilter(); ok {
		t.Fatal("text was left in the rest")
	}
}

func TestSummary(t *testing.T) {
	raw, err := json.Marshal(options("a", true, true, "", true).Summary(true))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"sort":"default","foldersFirst":true,"filter":"a","scope":"all","layout":"list"}`; string(raw) != want {
		t.Fatalf("got %s", raw)
	}
	if v := options("", true, false, "", false).Summary(false); v.Scope != "changes" || v.Layout != "tree" {
		t.Fatalf("change list described as %+v", v)
	}
}

func TestViewReplacementKeepsOrder(t *testing.T) {
	o := options("a", true, true, SortName, true).WithView("", workspacesnapshot.AppFilesLayout{})
	if o != options("", false, false, SortName, true) {
		t.Fatalf("got %+v", o)
	}
}

func TestFlatListHasNoFolderOrder(t *testing.T) {
	if options("", false, true, "", true).FoldersFirst() || !options("", false, false, "", true).FoldersFirst() {
		t.Fatal("folders-first must apply only to a tree")
	}
}

func TestSortChoicesAreDetachedFromCommandAndStorage(t *testing.T) {
	choices, values := SortChoices(), SortValues()
	if len(choices) != len(values) || len(values) == 0 {
		t.Fatal("empty or inconsistent choices")
	}
	seen := map[string]bool{}
	for i, v := range values {
		option, ok := LookupSort(v)
		if !ok || v == "" || seen[v] || option.Value != v || choices[i].Value != v || choices[i].Label == "" || (option.Field == InputOrder) != (v == SortDefault) {
			t.Fatalf("invalid declared option %q", v)
		}
		seen[v] = true
		choices[i].Value, values[i] = "other", "other"
		if got := OrderChange(Order{Sort: v}).Apply(Options{}).Order().Sort; got != v || SortValues()[i] != v {
			t.Fatalf("lost or aliased %q", v)
		}
	}
}
