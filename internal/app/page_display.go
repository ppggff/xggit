package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/filebodyview"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func detailMatchesSnapshot(p *page) bool {
	old := p.detail.shown
	return old != nil && p.commit.OID == old.commit.OID && p.Comparison == old.Comparison && p.mode == old.mode && p.Scope == old.Scope && p.Side == old.Side && p.fileBody.Full() == old.fileBody.Full() && (p.kind != pagekind.File || p.onlyFile == old.onlyFile && p.timeline.Follow() == old.timeline.Follow() && p.timeline.Criteria().Path == old.timeline.Criteria().Path)
}

// Context expansion, column layout and other display options do not change
// which commit owns the current file. Do not discard completed reading for
// those options merely because the presentation snapshot differs.
func detailFileBelongsToSelection(p *page) bool {
	old := p.detail.shown
	return old == nil || p.commit.OID == old.commit.OID && p.Comparison == old.Comparison && p.Scope == old.Scope && p.mode == old.mode
}

// The selected target has no installed details yet. Commands that operate on
// the selection must wait even when the previous snapshot is visible.
func detailTargetPending(p *page) bool {
	return p.detail.next.selected && !detailMatchesSnapshot(p)
}

func historyReadReplacesDetail(p *page) bool {
	return p.primaryJob.Busy && (!hasHistory(p) || p.listTarget() != nil)
}

func displayedDetailPage(p *page) *page {
	// A same-target read must not remount a live composer under a snapshot's
	// identity. The old immutable body remains installed until publication.
	if p.collaboration.Editing != "" && detailMatchesSnapshot(p) && p.currentPath == p.detail.shown.currentPath && !p.loadingSnapshot {
		return p
	}
	pending := (p.detail.next.selected || p.detailJob.Busy || historyReadReplacesDetail(p) || p.fileJob.Busy && !detailMatchesSnapshot(p)) && p.detail.shown != nil
	if pending && detailMatchesSnapshot(p) && p.currentPath == p.detail.shown.currentPath && p.detail.next.mode == nil {
		return p.detail.shown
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
	return p.currentPath != "" && (p.hasSource() || p.hasDiff() || p.hasImage() || p.fileBody.Module() != nil || p.fileBody.Large() || p.info.Notice() != "" || p.fileBody.Loaded())
}

func renderedPreviewAvailable(p *page) bool {
	return p.hasImage() || strings.EqualFold(filepath.Ext(p.currentPath), ".md") && p.hasSource() && p.md != nil
}

func (p *page) hasDiff() bool { return p != nil && p.fileBody.Model().HasPatch() }

func (p *page) hasImage() bool { return p != nil && p.fileBody.Image() != "" }

func (p *page) hasSource() bool { return p != nil && p.fileBody.Model().HasSource() }

func fileBodyPoseKey(p *page) string {
	return cmdkernel.Key([]any{p.commandInstance, p.bodyDocumentVersion, p.currentPath, p.sourceRev, p.sourcePath, p.Comparison, p.mode, p.Side, p.Scope, fmt.Sprintf("%p", p.fileBody.Model())})
}

func installFileIdentity(p *page, f gitread.File) {
	stopPreviewResources(p)
	p.previewResourceError = ""
	p.pageState = p.withFile(f).withPath(f.Path).withPreview(0).withSource("", "")
	p.fileBody = p.fileBody.Cleared()
	p.bodyDelivery = filebodyview.Delivery{}
	p.bodyDocumentVersion++
	p.md = nil
	p.info = p.info.WithNotice("")
}

func stopPreviewResources(p *page) {
	if p != nil && p.previewResources != nil {
		p.previewResources.Close()
		p.previewResources = nil
	}
}

func (p *page) visibleWorkingCounts() map[string]int {
	if p.kind != pagekind.Working || p.loadingSnapshot || p.detailJob.Busy || p.detailJob.Err != "" || p.externalDirty || p.refreshPending {
		return nil
	}
	return p.info.Counts()
}
