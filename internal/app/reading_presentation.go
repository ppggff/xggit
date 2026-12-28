package app

// Cross-feature coordination. Recompute the proposal under its guard, persist settings, then
// publish the display and any required checkpoint.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/body"
)

func (a *App) applyReadingPresentation(e *cmdexec.Execution) error {
	v := lifecycleOf(e)
	if v.display == nil || v.display.plan == nil || a.closing || !v.application && !v.guard.Matches(a.liveOpenPageGuard(v.owner, v.origin)) {
		return fmt.Errorf("阅读目标已变化，请重新选择")
	}
	before, after, swap, stored, err := v.display.plan(a, v.origin)
	if err != nil {
		return err
	}
	if v.presentation.Path != "" && (after.Path != v.presentation.Path || after.Revision != v.presentation.Revision) {
		return fmt.Errorf("阅读目标已变化，请重新选择")
	}
	// Clearing a reference draft also revokes the pending locate it initiated.
	// Other pages may own the repository's newer locate and remain untouched.
	if v.display.clearsReference && v.origin != nil && v.origin.timeline.Draft().Kind() == "提交 ID / 引用" {
		for _, old := range a.commands.All() {
			if locateOf(old) != nil && old.Kernel.Running() && locateOf(old).source == v.origin {
				a.cancelLocationExecution(old, "superseded", "Reference input cleared")
			}
		}
	}
	if before == after {
		if v.display.columns {
			return a.saveReadingColumns(e, after)
		}
		if v.display.checkpoint {
			return a.checkpoint(true)
		}
		return nil
	}
	if stored != nil {
		if err = a.persistPrefs(*stored); err != nil {
			return fmt.Errorf("保存设置失败：%w", err)
		}
	}
	kind := "reading.presentation.applied"
	if v.display.input && after.Kind == "filter-focus" {
		kind = "reading.navigation.requested"
	}
	if !a.publishReadModel(e, kind, cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&after)}}, swap) {
		return fmt.Errorf("阅读操作已失效")
	}
	if v.display.columns {
		return a.saveReadingColumns(e, after)
	}
	if v.display.checkpoint {
		return a.checkpoint(true)
	}
	return nil
}

func (a *App) invokeReadingPresentation(p *page, id, source string, input cmdexec.Scoped) cmdexec.Result {
	owner := cmdexec.Address{Page: p.ID()}
	if s := a.sessionForPage(p); s != nil {
		owner.Repository = a.repositoryCommandKey(s)
	}
	return a.invokeCommand(id, source, input.WithOwner(owner))
}

type UIMarkdownState = body.UIMarkdownState

func markdownUIState(p *page) *UIMarkdownState { return p.fileBody.Markdown() }
