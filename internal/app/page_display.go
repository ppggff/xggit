package app

// Cross-feature coordination. Keep the current and last complete detail separate while
// history, files or a discussion are changing.

import (
	"fmt"
	"xggit/internal/feature/pages"

	"xggit/internal/cmdkernel"

	"xggit/internal/gitread"
)

func (p *page) detailKey() pages.DetailKey {
	return p.DetailKey(p.fileBody.Full(), p.timeline.Follow(), p.timeline.Criteria().Path)
}
func detailMatchesSnapshot(p *page) bool {
	old := p.detail.shown
	return old != nil && p.detailKey().Matches(old.detailKey())
}
func detailFileBelongsToSelection(p *page) bool {
	old := p.detail.shown
	return old == nil || p.Selection() == old.Selection()
}
func detailTargetPending(p *page) bool {
	return p.detail.TargetPending(func() bool { return detailMatchesSnapshot(p) })
}
func historyReadReplacesDetail(p *page) bool {
	return p.HistoryReplacesDetail(p.primaryJob.Busy, p.listTarget() != nil)
}
func displayedDetailPage(p *page) *page {
	old := p.detail.shown
	if old != nil && p.detail.DisplaySnapshot(pages.DetailDisplay{
		SameDetail: detailMatchesSnapshot(p), SamePath: p.CurrentPath() == old.CurrentPath(), Editing: p.notes.Editing() != "",
		Loading: p.loadingSnapshot, Busy: p.detailJob.Busy, ReplacingHistory: historyReadReplacesDetail(p),
	}) {
		return old
	}
	return p
}

func renderedDetailPage(p *page) *page {
	if detailTargetPending(p) && p.detail.shown != nil {
		return p.detail.shown
	}
	return displayedDetailPage(p)
}

func detailMountPage(display *page) *page {
	if live := display.detailDisplayOwner; display.loadingSnapshot && live != nil && live.detail.shown == display {
		return live
	}
	return display
}

func hasDisplayedFile(p *page) bool {
	return p.CurrentPath() != "" && (p.fileBody.HasContent() || p.info.Notice() != "")
}

func (p *page) hasDiff() bool { return p != nil && p.fileBody.Model().HasPatch() }

func (p *page) hasImage() bool { return p != nil && p.fileBody.Image() != "" }

func (p *page) hasSource() bool { return p != nil && p.fileBody.Model().HasSource() }

func fileBodyPoseKey(p *page) string {
	return cmdkernel.Key([]any{p.commandInstance, p.bodyDocumentVersion, p.CurrentPath(), p.SourceRevision(), p.SourcePath(), p.Comparison(), p.Mode(), p.Side(), p.Scope(), fmt.Sprintf("%p", p.fileBody.Model())})
}

func installFileIdentity(p *page, f gitread.File) {
	stopPreviewResources(p)
	p.dropMarkdownView()
	p.installPageState(p.WithFile(f).WithPath(f.Path).WithPreview(0).WithSource("", ""))
	p.clearBodyDocument()
	p.installDetailState(p.info.WithNotice(""))
}

func (p *page) visibleWorkingCounts() map[string]int {
	return p.WorkingCounts(pages.WorkingStatus{Loading: p.loadingSnapshot, Busy: p.detailJob.Busy, Failure: p.detailJob.Err, Dirty: p.externalDirty, RefreshPending: p.refreshPending}, p.info.Counts)
}
