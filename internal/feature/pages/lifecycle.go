package pages

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
)

// RequestFacts contains only the values captured by the owners. Catalog
// preparation replaces the basic target. Fixed-file and history facts
// then augment that target in the same order for all read commands.
type RequestFacts struct {
	Artifact               string
	Message, Source, Write *cmdkernel.Target
}

func (v RequestFacts) Target(owner cmdkernel.Owner, state *feature.LifecycleSummary, presentation *feature.PresentationSummary) cmdkernel.Target {
	if v.Write != nil || v.Source != nil {
		base := v.Write
		if base == nil {
			base = v.Source
		}
		out := *base
		feature.LifecycleFact.Set(&out, state)
		return out
	}
	out := cmdkernel.Target{Owner: owner, Revision: v.Artifact, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(state), feature.PresentationFact.Of(presentation)}}
	if v.Message != nil {
		feature.PanelFact.Set(&out, feature.PanelFact.In(*v.Message))
		out.Revision = v.Message.Revision
	}
	return out
}

// Reading describes the page fields that affect a lifecycle receipt.
type Reading struct {
	ID, Revision, Path, ComparisonRevision, QueryPath, Related string
	Kind                                                       pagekind.Kind
	Included                                                   int
}

func (v Reading) Describe(out feature.LifecycleSummary) feature.LifecycleSummary {
	out.PageID, out.PageKind = v.ID, string(v.Kind)
	out.Revision, out.Path = v.Revision, v.Path
	if v.Related != "" && out.Phase == "created" {
		out.Revision = v.Related
		out.References = v.Included
	}
	if out.Revision == "" {
		out.Revision = v.ComparisonRevision
	}
	if out.Path == "" {
		out.Path = v.QueryPath
	}
	if v.Kind == pagekind.Working {
		out.Revision = "WORKTREE"
	}
	return out
}

func MayPublish(lifecycle, undo, matching bool) bool { return lifecycle || undo || matching }

// SelectionFence does not own the result list. Compute its token only
// when the captured reading had such a list and the selection still agrees.
type SelectionFence struct {
	Guard    cmdkernel.Guard
	Revision uint64
	Result   string
}

func (f SelectionFence) Matches(revision uint64, result func() string) bool {
	return revision == f.Revision && (f.Result == "" || f.Result == result())
}

type FocusJobs struct{ Locate, Work, Recent uint64 }

func (f FocusJobs) MayActivate(requested bool, current func() bool, live func() FocusJobs) bool {
	return requested && current() && live() == f
}

// Opening selects the operation shown in history. A message takes priority
// over a side route; source and file opens are application controls.
type Opening struct{ Catalog, File, Message, Side bool }

func (v Opening) Invocation(history string, sideAction func() string) (string, bool) {
	if v.Side {
		history = sideAction()
	}
	if v.Message {
		history = "open-message"
	}
	return history, v.Catalog || v.File || v.Message
}
