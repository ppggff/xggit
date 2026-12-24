package operations

import (
	"encoding/json"
	"testing"

	"xggit/internal/stdwidgets"
)

func TestSavedHistoryKeepsItsFormAndStartsAnotherSession(t *testing.T) {
	saved := SavedHistory{Operations: true, ActionsList: stdwidgets.ListPosition{Row: 3, Offset: 4}, ActionFilter: "tag", ActionExpanded: "one", ActionResult: "仅异常", ActionRepoOnly: true}
	raw, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, "file", string(raw), `{"Operations":true,"ActionsList":{"Row":3,"Offset":4,"Following":false},"ActionFilter":"tag","ActionExpanded":"one","ActionResult":"仅异常","ActionRepoOnly":true}`)
	s := Restore(saved)
	if !s.Open() || s.Query() != "tag" || s.Expanded() != "one" || s.Result() != abnormal || s.Scope() != "repository" {
		t.Error("restored", s)
	}
	expect(t, "saved again", s.Save(), saved)
	again := s.restored(saved)
	if again.Session() == s.Session() || again.version == s.version {
		t.Error("a restored window goes on with the old session", s, again)
	}
}

// A file that names no result, or one that is not known, lists everything. It
// is written back without one.
func TestHistoryWithoutAResultListsEverything(t *testing.T) {
	for _, name := range []string{"", "其他"} {
		s := Restore(SavedHistory{ActionResult: name})
		expect(t, "result", s.Result(), allResults)
		expect(t, "saved", s.Save().ActionResult, "")
	}
	for _, r := range results {
		expect(t, r.name, Restore(SavedHistory{ActionResult: r.name}).Save().ActionResult, r.name)
	}
	expect(t, "scope", State{}.Scope(), "all")
}

// The receipt of a command says what the window was asked to show, not where
// the user has scrolled.
func TestHistoryPanelIsNamedByItsConditions(t *testing.T) {
	s := State{}.WithOpen(true, 7)
	v := s.withExpanded("one").PanelSummary()
	if v.Panel != "operations" || !v.Visible || v.Session != 7 || v.Selected != "one" || v.Key == s.key() {
		t.Error(v)
	}
	expect(t, "scrolled", s.withPosition(stdwidgets.ListPosition{Row: 2}).key(), s.key())
	expect(t, "all results", State{result: allResults}.key(), State{}.key())
	for _, other := range []State{{query: "a"}, {here: true}, {result: running}, {expanded: "a"}} {
		if other.key() == (State{}).key() {
			t.Error("another view has the same key", other)
		}
	}
	if s.expanded != "" || s.position.Row != 0 {
		t.Error("a change reached the state it was made from")
	}
}
