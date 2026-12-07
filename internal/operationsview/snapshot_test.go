package operationsview

import "testing"

func TestSnapshotClonesRowsTasksAndLabels(t *testing.T) {
	rows := []Row{{ID: "root", Tasks: []Task{{Key: "run/1", Label: "actual"}}}}
	labels := map[string]string{"x": "original"}
	s := New(Values{}, rows, nil, labels)
	rows[0].Tasks[0].Label = "changed"
	rows[0].ID = "changed"
	labels["x"] = "changed"
	s.Rows()[0].Tasks[0].Label = "getter changed"
	if got := s.Rows()[0]; got.ID != "root" || got.Tasks[0].Label != "actual" || s.Text("x") != "original" {
		t.Fatal("shared writable operation projection", got)
	}
}
