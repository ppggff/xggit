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
