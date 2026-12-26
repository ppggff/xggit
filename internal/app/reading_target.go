package app

import (
	"fmt"
	"slices"

	"xggit/internal/filebodyview"
	"xggit/internal/filecontent"
	"xggit/internal/readingcontrol"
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
				v.cliShow.arrived = dest.id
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
		position.install(candidate)
	}
	if !a.addPage(v.owner, candidate) {
		stopPreviewResources(candidate)
		return
	}
	if v.cliShow != nil && a.foregroundPage(v.owner, candidate) {
		v.cliShow.arrived = candidate.id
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
			dest.info = dest.info.WithHidden(false)
			if side == "source" || !dest.hasDiff() {
				dest.installPreview(1)
			} else {
				dest.installPreview(0)
			}
		}
		position.install(dest)
		if v.commentLocation != nil {
			installReadingComment(v, dest)
		}
	})
}

type readingPosition struct {
	value           filebodyview.Reading
	changed, reveal bool
}

func (p readingPosition) install(dest *page) {
	if !p.changed {
		return
	}
	dest.fileBody = dest.fileBody.WithReading(p.value)
	dest.bodyReadingVersion++
	dest.bodyDelivery = filebodyview.Delivery{}
	if p.reveal {
		dest.bodyDelivery = filebodyview.Delivery{Kind: "reveal", Version: dest.bodyReadingVersion}
	}
}

// Use the same document coordinates for new and reused tabs. Changing the
// active side without a line preserves each side's cursor and scroll offset.
func (a *App) planReadingPosition(dest *page, side string, line int) (readingPosition, bool) {
	if line == 0 {
		if (side == "old" || side == "new") && dest.hasDiff() {
			pose := dest.fileBodyReadingValue()
			if pose.Diff.OldActive != (side == "old") {
				pose.Diff.OldActive = side == "old"
				return readingPosition{value: pose, changed: true}, true
			}
		}
		return readingPosition{}, true
	}
	row := line
	if side != "source" {
		row = diffReadingRow(dest.bodyDocumentValue(), side, line)
	}
	if row == 0 || dest.fileBody.Model() == nil {
		a.commands.active.Fail("target_changed", a.tr("当前正文没有该行"))
		return readingPosition{}, false
	}
	position, err := dest.fileBody.Model().PlanReader(side, readingcontrol.Request{Mode: "goto.apply", Line: fmt.Sprint(row), HasLine: true}, dest.fileBodyReadingValue(), a.fileBodyDiffOptions(dest))
	if err != nil {
		a.commandContentFailure(err)
		return readingPosition{}, false
	}
	return readingPosition{value: position, changed: true, reveal: true}, true
}

func diffReadingRow(doc filebodyview.Document, side string, line int) int {
	return slices.Index(filebodyview.CommentLines(doc, side == "old"), line) + 1
}
