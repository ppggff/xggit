package detailview

import "testing"

func TestMetadataContainersAreDetachedInBothDirections(t *testing.T) {
	choices := []Choice{{Group: "mode", Control: Control{Label: "changes"}}}
	menus := []MenuItem{{Menu: "commit", Control: Control{Label: "copy"}}}
	parents := []Parent{{Label: "original parent"}}
	labels := []Label{{Key: "empty", Text: "choose"}}
	s := New(Values{OID: "original"}, choices, menus, parents, nil, labels)
	choices[0].Control.Label = "input mutation"
	menus[0].Control.Label = "input mutation"
	parents[0].Label = "input mutation"
	labels[0].Text = "input mutation"
	s.Choices("mode")[0].Label = "getter mutation"
	s.Menu("commit")[0].Control.Label = "getter mutation"
	s.Parents()[0].Label = "getter mutation"
	if s.Choices("mode")[0].Label != "changes" || s.Menu("commit")[0].Control.Label != "copy" || s.Parents()[0].Label != "original parent" || s.Text("empty") != "choose" {
		t.Fatal("projection shares writable metadata")
	}
}
