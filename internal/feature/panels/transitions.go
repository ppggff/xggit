package panels

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Each summary is detached from the window that will be installed by the
// host. Preserve the order of the transitions in the caller's one commit.
func transition(kind string, before, after feature.PanelSummary) cmdkernel.Effect {
	return cmdkernel.Effect{Kind: kind, Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&after)}}}
}

func RequestCancellation(panel string, generation uint64) cmdkernel.Effect {
	before := feature.PanelSummary{Panel: panel, TaskGeneration: generation}
	after := before
	after.TaskCancellationRequested = true
	return transition("panel.task.cancel.requested", before, after)
}

func DeferVersionFocus() cmdkernel.Effect {
	before := feature.PanelSummary{Panel: "version-files", Visible: true}
	after := before
	after.FocusRequested = true
	return transition("panel.focus.deferred", before, after)
}

// Opening an already visible window refreshes it. When a form was staged
// first, the receipt starts at the post-form summary supplied by the host.
func Show(before, after feature.PanelSummary) (cmdkernel.Effect, bool) {
	if before == after {
		return cmdkernel.Effect{}, false
	}
	kind := "panel.opened"
	if before.Visible {
		kind = "panel.refreshed"
	}
	return transition(kind, before, after), true
}

// Yield is the implicit dismissal caused by another panel opening. The
// catalog supplies its own result because dismissal may change its draft.
func Yield(before feature.PanelSummary, catalog *feature.PanelSummary) (cmdkernel.Effect, bool) {
	after := before
	after.Visible, after.DetailVisible = false, false
	switch before.Panel {
	case "catalog":
		if catalog != nil {
			after = *catalog
		}
	case "commands", "command-library", "activity", "operations":
		if before.Visible {
			after.Session++
		}
	case "diagnostics":
		if before.Visible || before.DetailVisible {
			after.Session++
		}
	}
	if before == after {
		return cmdkernel.Effect{}, false
	}
	return transition("panel.closed", before, after), true
}
