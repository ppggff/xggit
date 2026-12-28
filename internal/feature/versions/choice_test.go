package versions

import (
	"testing"
	"xggit/internal/cmdkernel"
)

func TestReadingTargetPreservesTheCapturedWindow(t *testing.T) {
	var target cmdkernel.Target
	SetReadingTarget(&target, "abc", "p", nil)
	if target.Revision != "abc" || target.Path != "p" || WindowFact.In(target) != nil {
		t.Fatal(target)
	}
	c := Choice{}
	SetReadingTarget(&target, "new", "file", &c)
	if target.Revision != "new" || target.Path != "file" || WindowFact.In(target) != &c.Window {
		t.Fatal(target)
	}
}
