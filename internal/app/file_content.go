package app

import (
	"fmt"

	"xggit/internal/filebodyview"
	"xggit/internal/filecontent"
	"xggit/internal/readingcontrol"
)

// installFileContent replaces the page's document. Execution and snapshot
// ports validate the original target before they call it.
func (a *App) installFileContent(p *page, v *filecontent.Content) {
	p.bodyDelivery = filebodyview.Delivery{}
	p.bodyImageData = v.ImageData
	p.body = v.Model
	p.bodyDocumentVersion++
	p.pageState = p.withSource(v.Revision, v.Path)
	if v.NoticeOnly {
		p.pageState = p.withPreview(1)
		p.message = v.Message
		p.module = v.Module
		p.largeFile = v.Large
		p.fileSize, p.diffSize = v.FileSize, v.DiffSize
		return
	}
	p.raw, p.body, p.diffHeaders = v.Raw, v.Model, v.Headers
	a.configurePageDiff(p)
	// Freshly reconstructed readers start on the requested file side.
	// A saved reading pose, when present, is applied below.
	if p.SinglePath != "" && p.Side == 1 && p.hasDiff() {
		pose := p.body.Reading()
		pose.Diff.OldActive = true
		p.body.Install(pose)
	}
	setLoadedFileStats(p, v.Stats)
	p.toc = newMarkdownTOC(v.Outline)
	a.installMarkdownRead(p, v.Repo, v.Revision, v.Path, v.Binding)
	p.message = v.Message
	if v.Mode == 1 || !p.hasDiff() {
		p.pageState = p.withPreview(1)
	}
	if p.pendingLine > 0 && p.hasSource() {
		after, err := p.body.PlanReader("source", readingcontrol.Request{Mode: "goto.apply", Line: fmt.Sprint(p.pendingLine), HasLine: true}, p.body.Reading(), a.fileBodyDiffOptions(p))
		if err == nil {
			p.body.Install(after)
			p.bodyReadingVersion++
			p.bodyDelivery = filebodyview.Delivery{Kind: "reveal", Version: p.bodyReadingVersion}
		}
		p.pendingLine = 0
	}
	restoreReadingPreview(p)
	if anchor := p.pendingComment; anchor != nil && anchor.Path == p.currentPath && p.hasDiff() {
		a.revealCommentLine(p, anchor.Side, anchor.Line)
		p.pendingComment = nil
	}
}

func (a *App) revealCommentLine(p *page, side string, number int) {
	mapping := filebodyview.CommentLines(p.body.Document(), side == "old")
	for i, line := range mapping {
		if line == number {
			after, err := p.body.PlanReader(side, readingcontrol.Request{Mode: "goto.apply", Line: fmt.Sprint(i + 1), HasLine: true}, p.body.Reading(), a.fileBodyDiffOptions(p))
			if err == nil {
				p.body.Install(after)
				p.bodyReadingVersion++
				p.bodyDelivery = filebodyview.Delivery{Kind: "reveal", Version: p.bodyReadingVersion}
			}
			break
		}
	}
}

func (a *App) fileReader() filecontent.Reader {
	return filecontent.Reader{Cache: &a.fileCache, Renderer: a.renderer, BlockKey: clipboardKey}
}
