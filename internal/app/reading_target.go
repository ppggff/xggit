package app

// Cross-feature coordination. Select or install the reader and publish activation, position
// and any comment together.

import (
	"xggit/internal/feature/pages"
	"xggit/internal/filecontent"
	"xggit/internal/filereading"
)

// Search results and explicit source requests arrive with validated content.
// Match before installing it so a hit keeps the live reader and its resources.
func (a *App) openPreparedReading(v *readLifecycleIntent, candidate *page, content *filecontent.Content, side string, line int) {
	if dest := a.matchingReadingPage(v.owner, candidate, content); dest != nil {
		a.whenReadingReady(v, dest, func() {
			if !pages.VerifyReader(sameReadingTarget(dest, candidate, content), content, func() bool { return matchesReadingContent(dest, candidate, content) }) {
				a.commands.active.Fail("source_changed", a.tr("原代码版本已变化"))
				return
			}
			if a.activateReadingTarget(v, dest, side, line) && v.cliShow != nil {
				v.cliShow = v.cliShow.Arrived(dest.ID())
			}
		})
		return
	}
	arrival := pages.Arrival{Side: side, Line: line}
	prepared := arrival.PrepareNew(content != nil, func(source bool) {
		a.installFileContent(candidate, content)
		if source {
			candidate.installPreview(1)
		}
	}, func() bool {
		position, ok := a.planReadingPosition(candidate, side, line)
		if ok {
			candidate.installReadingPosition(position)
		}
		return ok
	})
	if !prepared || !a.addPage(v.owner, candidate) {
		stopPreviewResources(candidate)
		return
	}
	if v.cliShow != nil && a.foregroundPage(v.owner, candidate) {
		v.cliShow = v.cliShow.Arrived(candidate.ID())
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
	reveal := (pages.Arrival{Side: side, Line: line}).Reveal(dest == v.origin, dest.hasDiff())
	after := a.lifecycleValue(s, dest, dest.repo, reveal.Phase)
	return a.publishReadLifecycle(a.commands.active, "page.activated", before, after, func() {
		plan.install()
		if reveal.ShowDetails {
			dest.installDetailState(dest.info.WithHidden(false))
			dest.installPreview(reveal.Preview)
		}
		dest.installReadingPosition(position)
		if v.commentLocation != nil {
			installReadingComment(v, dest)
		}
	})
}

func (a *App) planReadingPosition(dest *page, side string, line int) (filereading.Position, bool) {
	v := dest.fileBody.Placement(side, line, dest.fileBodyReadingValue(), a.fileBodyDiffOptions(dest))
	if v.Missing != "" {
		a.commands.active.Fail("target_changed", a.tr(v.Missing))
		return v.Position, false
	}
	if v.Failure != nil {
		a.commandContentFailure(v.Failure)
		return v.Position, false
	}
	return v.Position, true
}
