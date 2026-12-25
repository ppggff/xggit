package app

import (
	"maps"
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
)

func (a *App) readCommandDetail(e *cmdexec.Execution, p *page) {
	if e == nil || e.Kernel == nil || lifecycleOf(e) == nil && selectionOf(e) == nil && undoOf(e) == nil || a.commands.active != e || !a.taskOwnerAllowed(e, a.commands.activeTask) {
		a.error = "详情读取缺少正式执行合同"
		if e != nil && e.Kernel != nil {
			e.Fail("missing_detail_contract", a.error)
		}
		return
	}
	plan, err := a.prepareDetailRead(p, e)
	if err != nil {
		e.Fail("missing_detail_contract", err.Error())
		return
	}
	if _, live := plan.HeadScopedTarget(); live && e.Result.CommandID == "page.refresh" {
		saved := capturePage(p)
		plan.reading = &saved
	}
	plan.resources = a.repositoryTaskResources(e, &p.detailJob, p.repo)
	a.beginDetailRead(plan, a.commands.activeTask)
}

func (a *App) readSnapshotHistoryDetail(origin *historyReadPlan) {
	if origin == nil || origin.page == nil || origin.owner == nil || origin.resources.binding == nil || !origin.snapshot || !origin.installed || origin.execution != nil || origin.task != nil || a.commands.active != nil || a.commands.activeTask != nil || !origin.sourceCurrent() || origin.page.primaryJob.Seq != origin.generation || !origin.guard.Matches(a.liveOpenPageGuard(origin.owner, origin.page)) || a.taskBinding != origin.resources.binding {
		a.error = "历史详情缺少原快照安装合同"
		return
	}
	plan, err := a.prepareDetailRead(origin.page, nil)
	if err != nil {
		a.error = err.Error()
		return
	}
	plan.snapshot = true
	if origin.external != nil {
		plan.external = &externalPageRead{display: origin.external.display, key: externalPageKey(plan.owner, plan.page)}
	}
	plan.resources = origin.resources
	a.beginDetailRead(plan, nil)
}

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
		pageState: p.detached(), commandInstance: p.commandInstance,
		loadingSnapshot: true, detailDisplayOwner: p,
		pageQueryState:       pageQueryState{follow: p.follow, query: gitread.Query{Path: p.query.Path, Tips: slices.Clone(p.query.Tips)}},
		comparisonInspection: p.comparisonInspection, comparisonEndpoints: p.comparisonEndpoints, parent: p.parent,
		stashParts: p.stashParts, stashPart: p.stashPart,
		infoX: p.infoX, infoY: p.infoY, infoReadingVersion: p.infoReadingVersion, infoOpen: p.infoOpen,

		files:       p.files,
		filesHidden: p.filesHidden, detailsHidden: p.detailsHidden, fileOptions: p.fileOptions,
		treeCollapsed: p.treeCollapsed, openDirs: p.openDirs.Clone(),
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

// The previous document and rows remain on screen while the next selection
// reads. Keep their last native positions with their original snapshot.
func (p *page) archiveDisplayedFilePose(display *page) {
	if display == nil || display != p.detail.shown || !display.loadingSnapshot ||
		p.currentPath != display.currentPath || p.bodyDocumentVersion != display.bodyDocumentVersion {
		return
	}
	if report, ok := p.fileBodyComponentPose(); ok {
		display.installBodyComponentPose(report)
	}
	if report, ok := p.filesComponentPose(); ok && report.Rows == fileTreeRowsToken(display) {
		display.filesPosition, display.filesAnchor = report.Reading.Position, report.Reading.Anchor
		display.filesPositionKnown = true
	}
}
