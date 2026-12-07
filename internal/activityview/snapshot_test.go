package activityview

import "testing"

func TestSnapshotContainersNeverShareBusinessInputOrReturnedCopies(t *testing.T) {
	jobs := []Job{{Key: "job", Title: "original", Cancel: true}}
	recent := []Recent{{ID: "recent", Title: "original"}}
	icons := []Icon{{Name: "check"}}
	labels := map[string]string{"original": "Original"}
	s := New(Values{Identity: "frame"}, jobs, recent, icons, labels)
	jobs[0].Title = "mutated"
	recent[0].Title = "mutated"
	icons[0].Name = "mutated"
	labels["original"] = "mutated"
	if s.Jobs()[0].Title != "original" || s.Recents()[0].Title != "original" || s.Icon("check").Name != "check" || s.Text("original") != "Original" {
		t.Fatal("constructor shares containers")
	}
	j, r := s.Jobs(), s.Recents()
	j[0].Key = "mutated"
	r[0].ID = "mutated"
	if s.Jobs()[0].Key != "job" || s.Recents()[0].ID != "recent" {
		t.Fatal("returned containers alias projection")
	}
}
