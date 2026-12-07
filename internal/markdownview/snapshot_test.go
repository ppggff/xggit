package markdownview

import "testing"

func TestSnapshotOwnsContainersAndReturnsValues(t *testing.T) {
	h := []Heading{{Title: "original", Position: 12, Level: 2}}
	d := []CodeBlock{{Index: 4, Key: "digest", Mode: "source"}}
	v := Values{Owner: Owner{Body: "body"}, Source: "# original", Filter: "draft", Target: -1}
	s := New(v, h, d)
	h[0].Title = "mutated"
	d[0].Mode = "graph"
	v.Filter = "mutated"
	first, _ := s.Heading(0)
	mode, _ := s.CodeBlock(4)
	values := s.Values()
	if first.Title != "original" || mode.Mode != "source" || values.Filter != "draft" {
		t.Fatal("projection shares constructor data")
	}
	first.Title = "mutated"
	mode.Mode = "graph"
	values.Filter = "mutated"
	first, _ = s.Heading(0)
	mode, _ = s.CodeBlock(4)
	if first.Title != "original" || mode.Mode != "source" || s.Values().Filter != "draft" {
		t.Fatal("accessor leaks writable projection data")
	}
	if _, ok := s.Heading(-1); ok {
		t.Fatal("negative index accepted")
	}
	if _, ok := s.Heading(1); ok {
		t.Fatal("invalid index accepted")
	}
	if _, ok := s.CodeBlock(9); ok {
		t.Fatal("unknown block accepted")
	}
}
