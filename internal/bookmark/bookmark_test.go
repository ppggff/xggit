package bookmark

import "testing"

func TestIndexIgnoresTheLabel(t *testing.T) {
	file := Bookmark{Kind: "file", Target: "HEAD", Label: "a.go", Path: "a.go"}
	list := []Bookmark{{Kind: "blame", Target: "HEAD", Path: "a.go"}, {Kind: "file", Target: "HEAD", Path: "b.go"}, {Kind: "file", Target: "main", Path: "a.go"}, file}
	other := file
	other.Label = "renamed"
	if Index(list, other) != 3 || Index(list[:3], file) != -1 || Index(nil, file) != -1 {
		t.Fatal(Index(list, other), Index(list[:3], file))
	}
}

func TestVisitDeduplicatesByKeyAndCapsHistory(t *testing.T) {
	before := []Bookmark{{Kind: "file", Target: "a", Path: "p", Label: "old"}, {Kind: "file", Target: "a", Path: "q"}}
	latest := before[0]
	latest.Label = "new"
	got := Visit(before, latest)
	if len(got) != 2 || got[0] != latest || got[1] != before[1] || before[0].Label != "old" {
		t.Fatal(before, got)
	}
	if got := Visit(make([]Bookmark, 40), latest); len(got) != 30 || got[0] != latest {
		t.Fatal(got)
	}
}
