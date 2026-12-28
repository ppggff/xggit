package app

// Cross-feature coordination. Select or install the reader and publish activation, position
// and any comment together.

import (
	"xggit/internal/filecontent"
	"xggit/internal/filereading"
)

// Search results and explicit source requests arrive with validated content.
// Match before installing it so a hit keeps the live reader and its resources.
func (a *App) openPreparedReading(v *readLifecycleIntent, candidate *page, content *filecontent.Content, side string, line int) {
	if dest := a.matchingReadingPage(v.owner, candidate, content); dest != nil {
		a.whenReadingReady(v, dest, func() {
			if !sameReadingTarget(dest, candidate, content) || content != nil && !matchesReadingContent(dest, candidate, content) {
				a.commands.active.Fail("source_changed", a.tr("原代码版本已变化"))
				return
			}
			if a.activateReadingTarget(v, dest, side, line) && v.cliShow != nil {
				v.cliShow = v.cliShow.Arrived(dest.id)
			}
		})
		return
	}
	if content != nil {
		a.installFileContent(candidate, content)
		if side == "source" {
			candidate.installPreview(1)
		}
		position, ok := a.planReadingPosition(candidate, side, line)
		if !ok {
			stopPreviewResources(candidate)
			return
		}
		candidate.installReadingPosition(position)
	}
	if !a.addPage(v.owner, candidate) {
		stopPreviewResources(candidate)
		return
	}
	if v.cliShow != nil && a.foregroundPage(v.owner, candidate) {
		v.cliShow = v.cliShow.Arrived(candidate.id)
	}
}

// Activate and reveal in a single receipt. An omitted line preserves
// the reading position, including when selecting the other side of a diff.
func (a *App) activateReadingTarget(v *readLifecycleIntent, dest *page, side string, line int) bool {
	s := v.owner
	plan, err := a.preparePageOpen(s, v.origin, pageOpenPlan{destination: dest, activate: true})
	if err != nil {
		a.commands.active.Fail("invalid_target", err.Error())
		return false
	}
	position, ok := a.planReadingPosition(dest, side, line)
	if !ok {
		return false
	}
	before := a.lifecycleValue(s, v.origin, v.origin.repo, "reading")
	after := a.lifecycleValue(s, dest, dest.repo, "activated")
	if dest == v.origin && line > 0 {
		after.Phase = "positioned"
	}
	return a.publishReadLifecycle(a.commands.active, "page.activated", before, after, func() {
		plan.install()
		if side != "" {
			dest.installDetailState(dest.info.WithHidden(false))
			if side == "source" || !dest.hasDiff() {
				dest.installPreview(1)
			} else {
				dest.installPreview(0)
			}
		}
		dest.installReadingPosition(position)
		if v.commentLocation != nil {
			installReadingComment(v, dest)
		}
	})
}

func (a *App) planReadingPosition(dest *page, side string, line int) (filereading.Position, bool) {
	position, err := dest.fileBody.Model().PlanPosition(side, line, dest.fileBodyReadingValue(), a.fileBodyDiffOptions(dest))
	if position.Missing {
		a.commands.active.Fail("target_changed", a.tr("当前正文没有该行"))
	} else if err != nil {
		a.commandContentFailure(err)
	}
	return position, !position.Missing && err == nil
}
