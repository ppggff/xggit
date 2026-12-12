package app

import (
	"path/filepath"
	"xggit/internal/detailui"
	"xggit/internal/filebodyview"
	"xggit/internal/filetreeui"
	"xggit/internal/gitread"
)

// Keep the previous, internally consistent detail while the next selection is
// read. Its action toolbars are disabled while shown; code stays at full opacity.
func rememberDetail(p *page) {
	p.selectionPending = false
	p.captureInfoComponentPose()
	snapshot := *p
	snapshot.infoSource = detailui.Source{}
	snapshot.infoSourceOwner, snapshot.infoSourceScene, snapshot.infoSourceDocument = nil, "", ""
	snapshot.body = p.body.Clone()
	if snapshot.body != nil {
		snapshot.body.Install(p.fileBodyReadingValue())
	}
	snapshot.detailSnapshot = nil
	snapshot.pendingDetailMode = nil
	snapshot.pendingFileSide = nil
	snapshot.selected = historySelected{}
	for id := range p.selected.All() {
		snapshot.selected.Add(id)
	}
	// Native state remains exclusively in filetreeui; only its final primitive
	// position is copied into the disabled, immutable detail snapshot.
	snapshot.filesPosition, snapshot.filesAnchor = p.fileTreeViewport()
	snapshot.filesSource = filetreeui.ReadingSource{}
	snapshot.filesSourceOwner, snapshot.filesSourceScene = nil, ""
	snapshot.openDirs = p.openDirs.clone()
	snapshot.sourceJob = job{}
	snapshot.locationJob = job{}
	snapshot.referenceJob = job{}
	snapshot.metadataJob = job{}
	snapshot.historyJob = job{}
	snapshot.detailJob = job{}
	snapshot.statsJob = job{}
	snapshot.fileJob = job{}
	snapshot.treeJob = job{}
	snapshot.loadingSnapshot = true
	snapshot.detailDisplayOwner = p
	p.detailSnapshot = &snapshot
}
func setFileIdentity(p *page, f gitread.File) {
	p.captureFilesComponentPose()
	// Rebuilding the saved file is not a new selection. Keep a parent the user
	// deliberately closed, even while the file's content remains on screen.
	saved := p.restoreReading
	restoring := saved != nil && saved.Comparison == p.comparison && saved.CurrentPath == f.Path && saved.Mode == p.mode && saved.Side == p.side && saved.Scope == p.scope
	if !restoring {
		p.revealFileParents(f.Path)
	}
	installFileIdentity(p, f)
}

func (p *page) revealFileParents(path string) {
	for dir := filepath.Dir(path); !p.treeCollapsed && dir != "." && dir != ""; dir = filepath.Dir(dir) {
		p.openDirs.Add(filepath.ToSlash(dir))
	}
}

func installFileIdentity(p *page, f gitread.File) {
	stopPreviewResources(p)
	p.previewResourceError = ""
	p.file = f
	p.currentPath = f.Path
	p.preview = 0
	p.sourceRev = ""
	p.sourcePath = ""
	p.diffHeaders = nil
	p.body = nil
	p.bodyImageData = ""
	p.bodyDelivery = filebodyview.Delivery{}
	p.bodyDocumentVersion++
	p.raw = nil
	p.module = nil
	p.largeFile = false
	p.fileSize = 0
	p.diffSize = 0
	p.md = nil
	p.toc = nil
	p.diagramModes = nil
	p.message = ""
}
func detailMatchesSnapshot(p *page) bool {
	old := p.detailSnapshot
	return old != nil && p.commit.OID == old.commit.OID && p.comparison == old.comparison && p.mode == old.mode && p.scope == old.scope && p.side == old.side && p.fullContext == old.fullContext && (p.kind != "file" || p.onlyFile == old.onlyFile && p.follow == old.follow && p.queryPath == old.queryPath)
}

// Context expansion, column layout and other display options do not change
// which commit owns the current file. Do not discard completed reading for
// those options merely because the presentation snapshot differs.
func detailFileBelongsToSelection(p *page) bool {
	old := p.detailSnapshot
	return old == nil || p.commit.OID == old.commit.OID && p.comparison == old.comparison && p.scope == old.scope && p.mode == old.mode
}

func hasDisplayedFile(p *page) bool {
	return p.currentPath != "" && (p.hasSource() || p.hasDiff() || p.hasImage() || p.module != nil || p.largeFile || p.message != "" || p.raw != nil)
}

// A mode request is not an applied reading state until its data is ready.
func requestedDetailMode(p *page) int {
	if p.pendingDetailMode != nil {
		return *p.pendingDetailMode
	}
	return p.mode
}
