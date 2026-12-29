package workspace

// WorktreeFocus freezes the original selection and search position. A
// request that lost foreground continuity cannot displace a visible main
// checkout, even if the user switches away and back before delivery.
type WorktreeFocus struct {
	requested bool
	selection uint64
	match     int
}

func SwitchFocus(activate []bool, selection uint64, match int) WorktreeFocus {
	return WorktreeFocus{requested: len(activate) == 0 || activate[0], selection: selection, match: match}
}

type WorktreeArrival struct{ Activate, Blocked, Handoff bool }

func (f WorktreeFocus) Arrival(continuous, wasFront, isFront, samePage, main bool, current func() (uint64, int)) WorktreeArrival {
	activate := f.requested && continuous && wasFront && isFront && samePage
	if activate && current != nil {
		selected, match := current()
		activate = selected == f.selection && match == f.match
	}
	return WorktreeArrival{Activate: activate, Blocked: !activate && main && (wasFront || isFront), Handoff: activate || main}
}

// Loading a dormant main tab must not restore its pending selection in
// the background. A new empty checkout still needs its first history read.
func (v WorktreeArrival) Reads(pending, empty bool) (restore, load bool) {
	return pending && v.Activate, !pending && empty
}
