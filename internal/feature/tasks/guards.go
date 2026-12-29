package tasks

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// A new read replaces the request fences, never the live owner.
func singleRead(g cmdkernel.Guard, lane string, generation uint64) cmdkernel.Guard {
	g.Requests = []cmdkernel.RequestFence{{Lane: lane, Generation: generation}}
	return g
}

func DiscussionGuard(source bool, generation uint64, owner func() cmdkernel.Guard) cmdkernel.Guard {
	if !source {
		return cmdkernel.Guard{}
	}
	return singleRead(owner(), "collaboration-source", generation)
}
func ClipboardGuard(owner cmdkernel.Guard, generation uint64) cmdkernel.Guard {
	return singleRead(owner, "commit-info", generation)
}
func AuxiliaryGuard(step *feature.Step, generation uint64) cmdkernel.Guard {
	if step != nil {
		return step.TaskGuard(generation)
	}
	return singleRead(cmdkernel.Guard{}, "auxiliary-job", generation)
}

// A stale locate is handled with an invalid guard. Only a different job
// on a still-current origin can fall through to the regular history read.
func LocationGuard(original, live cmdkernel.Guard, generation uint64, sameJob func() bool, owner func() cmdkernel.Guard, revisions func() (uint64, uint64)) (cmdkernel.Guard, bool) {
	if !original.Matches(live) {
		return cmdkernel.Guard{}, true
	}
	if !sameJob() {
		return cmdkernel.Guard{}, false
	}
	g := owner()
	if g.Owner.PageID != "" {
		selection, history := revisions()
		g.Requests = []cmdkernel.RequestFence{{Lane: "selection", Generation: selection}, {Lane: "history", Generation: history}, {Lane: "job", Generation: generation}}
	}
	return g, true
}
