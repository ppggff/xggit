package connectionview

import "testing"

func TestEveryProjectionContainerIsDetached(t *testing.T) {
	fields := []Field{{Name: "host", Choices: []Choice{{Value: "original"}}}}
	menus := []Menu{{Choices: []Choice{{Value: "source"}}}}
	rows := []Row{{ID: "row"}}
	buttons := []Button{{Label: "save"}}
	labels := map[string]string{"k": "label"}
	icons := []Icon{{Name: "plus"}}
	snapshot := New(Values{Target: "target"}, fields, rows, buttons, menus, labels, icons)
	fields[0].Choices[0].Value = "mutated"
	fields[0].Name = "mutated"
	menus[0].Choices[0].Value = "mutated"
	rows[0].ID = "mutated"
	buttons[0].Label = "mutated"
	labels["k"] = "mutated"
	icons[0].Name = "mutated"
	snapshot.Fields()[0].Choices[0].Value = "mutated again"
	snapshot.Menus()[0].Choices[0].Value = "mutated again"
	snapshot.Rows()[0].ID = "mutated again"
	snapshot.Buttons()[0].Label = "mutated again"
	if snapshot.Fields()[0].Name != "host" || snapshot.Fields()[0].Choices[0].Value != "original" || snapshot.Menus()[0].Choices[0].Value != "source" || snapshot.Rows()[0].ID != "row" || snapshot.Buttons()[0].Label != "save" || snapshot.Text("k") != "label" || snapshot.Icon("plus").Name != "plus" {
		t.Fatal("projection lent a writable container")
	}
}
