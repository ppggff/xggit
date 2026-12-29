package feature

import (
	"testing"
	"xggit/internal/cmdkernel"
)

func TestCompanionUsesOneTargetAndNestedRelease(t *testing.T) {
	var step *Step
	order := ""
	target := cmdkernel.Target{Reference: "outer"}
	first := step.Companion(target, func() { order += "empty " })
	first.Release()
	step = &Step{Start: Start{Target: cmdkernel.Target{Reference: "inner"}, Guard: cmdkernel.Guard{SourceEpoch: 2}, Release: func() { order += "nested " }}}
	outer := step.Companion(target, func() { order += "outer" })
	if outer.Guard.SourceEpoch != 2 || outer.Target.Reference != "outer" || outer.Binding != nil {
		t.Fatal(outer)
	}
	outer.Release()
	if order != "empty nested outer" {
		t.Fatal(order)
	}
}
