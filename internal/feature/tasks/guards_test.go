package tasks

import (
	"reflect"
	"slices"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

func TestTaskGuardsKeepGenerationAndInvalidLocateDistinct(t *testing.T) {
	owner := cmdkernel.Guard{Owner: cmdkernel.Owner{PageID: "origin"}}
	source := func() cmdkernel.Guard { return owner }
	if g := DiscussionGuard(false, 2, nil); g.Owner.PageID != "" || len(g.Requests) > 0 {
		t.Fatal(g)
	}
	for lane, g := range map[string]cmdkernel.Guard{
		"collaboration-source": DiscussionGuard(true, 2, source),
		"commit-info":          ClipboardGuard(owner, 2),
		"auxiliary-job":        AuxiliaryGuard(nil, 2),
	} {
		if !slices.Equal(g.Requests, []cmdkernel.RequestFence{{Lane: lane, Generation: 2}}) {
			t.Fatal(lane, g)
		}
	}
	step := new(feature.Step)
	if !reflect.DeepEqual(AuxiliaryGuard(step, 4), step.TaskGuard(4)) {
		t.Fatal("overrode step guard")
	}
	yes, no := func() bool { return true }, func() bool { return false }
	empty := cmdkernel.Guard{}
	if g, handled := LocationGuard(owner, empty, 5, nil, nil, nil); !handled || !reflect.DeepEqual(g, empty) {
		t.Fatal("stale origin", g, handled)
	}
	if _, handled := LocationGuard(empty, empty, 5, no, nil, nil); handled {
		t.Fatal("other job consumed")
	}
	if g, handled := LocationGuard(empty, empty, 5, yes, func() cmdkernel.Guard { return empty }, nil); !handled || !reflect.DeepEqual(g, empty) {
		t.Fatal("lost missing page")
	}
	g, handled := LocationGuard(empty, empty, 5, yes, source, func() (uint64, uint64) { return 1, 3 })
	if !handled || g.Owner.PageID != "origin" || !slices.Equal(g.Requests, []cmdkernel.RequestFence{{Lane: "selection", Generation: 1}, {Lane: "history", Generation: 3}, {Lane: "job", Generation: 5}}) {
		t.Fatal(g, handled)
	}
}
