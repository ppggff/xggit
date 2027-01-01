package feature

import (
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

// EffectPlan is declared on the command. The result family supplies the
// explanation shown to the user, never authority for a particular mutation.
// Shared transitions come from the feature that can perform them.
type EffectPlan struct {
	direct  []string
	tasks   []string
	related []cmdkernel.Related
}

// Publishes describes the effects a preparation can commit directly.
func Publishes(kinds ...string) EffectPlan {
	return EffectPlan{direct: slices.Clone(kinds)}
}

// BeforeWrite checks the whole operation before its first irreversible
// stage. The same plan contributes its direct outcomes to registration.
// Each publication still verifies its actual kind and live owner. Separate
// coordinators must use their own source, after the primary commit.
func (p EffectPlan) BeforeWrite(e *cmdexec.Execution) error {
	return e.Kernel.RequirePlan(p.direct, p.tasks)
}

// And joins the outcomes of a delegated operation without altering siblings.
func (p EffectPlan) And(steps ...EffectPlan) EffectPlan {
	for _, other := range steps {
		for _, kind := range other.direct {
			if !slices.Contains(p.direct, kind) {
				p.direct = append(slices.Clip(p.direct), kind)
			}
		}
		for _, t := range other.tasks {
			if !slices.Contains(p.tasks, t) {
				p.tasks = append(slices.Clip(p.tasks), t)
			}
		}
		for _, r := range other.related {
			if !slices.Contains(p.related, r) {
				p.related = append(slices.Clip(p.related), r)
			}
		}
	}
	return p
}

// Reads includes lazily started work on a cache miss. It does not
// determine whether the command needs a window to be available.
func (p EffectPlan) Reads() EffectPlan { return p.And(EffectPlan{tasks: []string{"read"}}) }
func (p EffectPlan) Transaction() EffectPlan {
	return p.And(EffectPlan{tasks: []string{"transaction"}})
}

// After scopes effects to their coordinator after a real publication.
// A direct call cannot claim one by using its text alone.
func (p EffectPlan) After(source string, kinds ...string) EffectPlan {
	for _, kind := range kinds {
		p = p.And(EffectPlan{related: []cmdkernel.Related{{Source: source, Effect: kind, AfterCommit: true}}})
	}
	return p
}

// Companion permits a coordinated transition even when the requested
// destination was already current and the primary step was a no-op.
func (p EffectPlan) Companion(source string, kinds ...string) EffectPlan {
	for _, kind := range kinds {
		p = p.And(EffectPlan{related: []cmdkernel.Related{{Source: source, Effect: kind}}})
	}
	return p
}

// Closes declares the exact panels that can be retired by this action.
// The addressed surface can be visible even on a successful no-op.
func (p EffectPlan) Closes(panels ...string) EffectPlan {
	for _, panel := range panels {
		p = p.Companion(panel, "panel.closed")
	}
	return p
}

func SequencePublication() EffectPlan {
	return EffectPlan{tasks: []string{"sequence-barrier"}}.Closes("command-library", "navigator")
}

// Result installs detached slices once. A public specification clones
// those lists without lending the caller any mutable declaration storage.
func (p EffectPlan) Result(command string, family cmdkernel.ResultContract) cmdkernel.ResultContract {
	family.Effects = append([]string{}, p.direct...)
	family.TaskPolicies = append([]string{}, p.tasks...)
	return family.Bind(command, p.related)
}

// Common read continuations. Choosing a new tab differs from reloading
// content, returning to a saved tab or selecting a commit in an existing one.
func PageRead() EffectPlan {
	return Publishes("page.body.ready", "page.body.failed", "page.body.content-failed").Reads()
}
func OpenPage() EffectPlan {
	return Publishes("page.activated", "page.created").And(PageRead())
}
func RestorePage() EffectPlan {
	return Publishes("page.restored", "search.context.target.applied").And(PageRead())
}
func SelectCommit() EffectPlan {
	return Publishes("history.selection.applied", "history.detail.ready", "history.detail.failed",
		"history.detail.content-failed", "history.detail.paths.ready", "history.detail.paths.failed", "history.detail.paths.content-failed",
		"history.detail.statistics.ready", "history.detail.statistics.failed", "history.detail.statistics.content-failed").Reads()
}
func LocateCommit() EffectPlan {
	return Publishes("history.location.requested", "history.location.applied").And(SelectCommit())
}
func OpenTag() EffectPlan {
	return Publishes("tag.page.created", "tag.page.activated", "tag.page.reused", "tag.loaded", "page.body.failed").Reads()
}

const (
	FileExported   = "file.exported"
	SSHServerSaved = "ssh.connection.saved"
)

// ExportFile covers the shared file chooser and atomic installation.
func ExportFile() EffectPlan { return Publishes(FileExported).Reads() }

func PanelOpening() EffectPlan {
	return Publishes("panel.opened", "panel.refreshed", "panel.closed")
}

// An open file chooser can lose its original repository or source.
// Invalidating it and requesting cancellation are never primary actions.
func (p EffectPlan) ChangesRepository() EffectPlan {
	return p.After("version-files", "version-files.context.invalidated", "task.cancel.requested")
}

// WindowHandoff gives an auxiliary publication its ordered dismissals.
// Commands with several destinations use this only on their window path.
// Opening the navigator must also keep that same submission surface alive.
type WindowHandoff uint8

const (
	KeepWindows WindowHandoff = iota
	DismissCommandPanel
	ShowNavigator
	DismissCommandPanelAndLibrary
	windowHandoffLimit
)

func (w WindowHandoff) Dismissals() []string {
	switch w {
	case DismissCommandPanel:
		return []string{"commands"}
	case ShowNavigator, DismissCommandPanelAndLibrary:
		return []string{"commands", "command-library"}
	default:
		return nil
	}
}
