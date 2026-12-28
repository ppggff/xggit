package history

import (
	"testing"
)

func TestLegacyTraversalHasSeparateActiveAndMainInputs(t *testing.T) {
	v := Traversal{Included: map[string]bool{"branch": true}, Folds: map[string]bool{"commit": true}, Text: "needle", Kind: "message", QueryPath: "file", Since: "last week"}
	old := State{}.WithHidden(map[string]bool{"existing": true})
	active := old.RestoreReferences(v)
	main := old.RestoreTraversal(v)
	v.Included["branch"] = false
	v.Folds["commit"] = false
	if !active.Included()["branch"] || !active.Hidden()["existing"] || active.Query().Path != "" || main.Included()["branch"] || !main.Folds()["commit"] || main.Query().Path != "file" || main.Query().Since != "last week" || main.Draft().Text() != "needle" {
		t.Fatal(active, main)
	}
	both := active.RestoreTraversal(Traversal{Until: "now"}).RestoreReferences(Traversal{Hidden: map[string]bool{}})
	if !both.Included()["branch"] || both.Hidden()["existing"] || both.Query().Until != "now" {
		t.Fatal(both)
	}
}
