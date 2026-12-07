package settingsview

import "testing"

func TestFieldsAndOptionsAreDetachedAtEveryBoundary(t *testing.T) {
	options := []Choice{{Value: "original", Label: "Original"}}
	fields := []Field{{Name: "theme", Value: "original", Options: options}}
	labels := map[string]string{"key": "Original"}
	snapshot := New(Values{Scene: "scene"}, fields, labels)
	fields[0].Name = "mutated"
	options[0].Value = "mutated"
	labels["key"] = "mutated"
	copy := snapshot.Fields()
	if copy[0].Name != "theme" || copy[0].Options[0].Value != "original" || snapshot.Text("key") != "Original" {
		t.Fatal("constructor shares caller state")
	}
	copy[0].Value = "mutated"
	copy[0].Options[0].Value = "mutated"
	if snapshot.Fields()[0].Value != "original" || snapshot.Fields()[0].Options[0].Value != "original" {
		t.Fatal("getter shares container")
	}
}
