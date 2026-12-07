package updatesview

import "testing"

func TestSnapshotOwnsLinesLabelsAndButtons(t *testing.T) {
	lines := []Line{{Section: Errors, Text: "original failure"}}
	labels := map[string]string{"x": "original label"}
	s := New(Values{Check: Button{Kind: Check, Key: "original target"}}, lines, labels)
	lines[0].Text = "changed input"
	labels["x"] = "changed label"
	s.Lines()[0].Text = "changed output"
	v := s.Values()
	v.Check.Key = "changed target"
	if s.Lines()[0].Text != "original failure" || s.Text("x") != "original label" || s.Values().Check.Key != "original target" {
		t.Fatal("update snapshot shares writable state")
	}
}
