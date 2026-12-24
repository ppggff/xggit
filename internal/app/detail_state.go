package app

import (
	"maps"
	"path/filepath"
	"slices"

	"xggit/internal/filebodyview"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// Keep the previous, internally consistent detail while the next selection is
// read. Its action toolbars are disabled while shown; code stays at full opacity.
func rememberDetail(p *page) {
	p.detail.next.selected = false
	p.captureInfoComponentPose()
	// Use the same display adapter as a live page, but capture only the
	// inputs to the three detail surfaces. A future page field must opt in.
	// The published tree rows and document buffers retain their identities
	// until the next publication. Keep live tasks, history and input mounts out.
	snapshot := &page{
		id: p.id, commandInstance: p.commandInstance, repo: p.repo, kind: p.kind, title: p.title,
		loadingSnapshot: true, detailDisplayOwner: p,
		pageQueryState: pageQueryState{follow: p.follow, query: gitread.Query{Path: p.query.Path, Tips: slices.Clone(p.query.Tips)}},
		readingSession: p.readingSession, parent: p.parent,
		stashParts: p.stashParts, stashPart: p.stashPart, onlyFile: p.onlyFile,
		infoX: p.infoX, infoY: p.infoY, infoReadingVersion: p.infoReadingVersion, infoOpen: p.infoOpen,

		files:       p.files,
		filesHidden: p.filesHidden, detailsHidden: p.detailsHidden, fileOptions: p.fileOptions,
		treeCollapsed: p.treeCollapsed, openDirs: p.openDirs.clone(),
		directory: p.directory, fileListPartial: p.fileListPartial,
		roots: p.roots, children: p.children, fileMap: p.fileMap, treeLabels: p.treeLabels, pathHints: p.pathHints,
		treeProjection: p.treeProjection, fileStatsProjection: p.fileStatsProjection, fileStatisticsError: p.fileStatisticsError,
		filesReadingVersion: p.filesReadingVersion, filesRevealSerial: p.filesRevealSerial, filesPositionKnown: p.filesPositionKnown,

		body: p.body.Clone(), bodyDocumentVersion: p.bodyDocumentVersion, bodyReadingVersion: p.bodyReadingVersion,
		bodyImageData: p.bodyImageData, raw: p.raw,
		diffHeaders: p.diffHeaders, fullContext: p.fullContext, diffContext: p.diffContext, diffSize: p.diffSize,
		module: p.module, largeFile: p.largeFile, fileSize: p.fileSize, message: p.message,
		zoom: p.zoom, imageFit: p.imageFit, imageX: p.imageX, imageY: p.imageY,
		markdownInstance: p.markdownInstance, md: p.md, diagramModes: maps.Clone(p.diagramModes),
		artifactKind: p.artifactKind, artifactName: p.artifactName,
	}
	snapshot.commit.Parents = slices.Clone(p.commit.Parents)
	if p.readingOptions != nil {
		options := *p.readingOptions
		snapshot.readingOptions = &options
	}
	if p.toc != nil {
		toc := *p.toc
		snapshot.toc = &toc
	}
	if snapshot.body != nil {
		snapshot.body.Install(p.fileBodyReadingValue())
	}
	for id := range p.selected.All() {
		snapshot.selected.Add(id)
	}
	snapshot.filesPosition, snapshot.filesAnchor = p.fileTreeViewport()
	p.detail.shown = snapshot
}
func setFileIdentity(p *page, f gitread.File) {
	p.captureFilesComponentPose()
	// Rebuilding the saved file is not a new selection. Keep a parent the user
	// deliberately closed, even while the file's content remains on screen.
	saved := p.detail.next.reading
	restoring := saved != nil && saved.Comparison == p.Comparison && saved.CurrentPath == f.Path && saved.Mode == p.mode && saved.Side == p.Side && saved.Scope == p.Scope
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
	old := p.detail.shown
	return old != nil && p.commit.OID == old.commit.OID && p.Comparison == old.Comparison && p.mode == old.mode && p.Scope == old.Scope && p.Side == old.Side && p.fullContext == old.fullContext && (p.kind != pagekind.File || p.onlyFile == old.onlyFile && p.follow == old.follow && p.query.Path == old.query.Path)
}

// Context expansion, column layout and other display options do not change
// which commit owns the current file. Do not discard completed reading for
// those options merely because the presentation snapshot differs.
func detailFileBelongsToSelection(p *page) bool {
	old := p.detail.shown
	return old == nil || p.commit.OID == old.commit.OID && p.Comparison == old.Comparison && p.Scope == old.Scope && p.mode == old.mode
}

func hasDisplayedFile(p *page) bool {
	return p.currentPath != "" && (p.hasSource() || p.hasDiff() || p.hasImage() || p.module != nil || p.largeFile || p.message != "" || p.raw != nil)
}

// A mode request is not an applied reading state until its data is ready.
func requestedDetailMode(p *page) int {
	if p.detail.next.mode != nil {
		return *p.detail.next.mode
	}
	return p.mode
}
