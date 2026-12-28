package app

// Cross-feature coordination. Install page content with the repository reader and manage the
// shared file cache lifetime.

import (
	"fmt"
	"xggit/internal/feature/clipboard"

	"xggit/internal/filebodyview"
	"xggit/internal/filecontent"
	"xggit/internal/readingcontrol"
)

// installFileContent replaces the page's document. Execution and snapshot
// ports validate the original target before they call it.
func (a *App) installFileContent(p *page, v *filecontent.Content) {
	p.bodyDelivery = filebodyview.Delivery{}
	var instance uint64
	if !v.NoticeOnly && v.Outline != nil {
		instance = historyCommandIdentity.Add(1)
	}
	p.fileBody = p.fileBody.WithContent(v, instance)
	p.bodyDocumentVersion++
	p.installPageState(p.WithSource(v.Revision, v.Path))
	if v.NoticeOnly {
		p.installPreview(1)
		p.installDetailState(p.info.WithNotice(v.Message))
		return
	}

	a.configurePageDiff(p)
	// Freshly reconstructed readers start on the requested file side.
	// A saved reading pose, when present, is applied below.
	if p.SinglePath() != "" && p.Side() == 1 && p.hasDiff() {
		pose := p.fileBody.Reading()
		pose.Diff.OldActive = true
		p.fileBody = p.fileBody.WithReading(pose)
	}
	setLoadedFileStats(p, v.Stats)

	a.installMarkdownRead(p, v.Repo, v.Revision, v.Path, v.Binding)
	p.installDetailState(p.info.WithNotice(v.Message))
	if v.Mode == 1 || !p.hasDiff() {
		p.installPreview(1)
	}
	if p.notes.Line() > 0 && p.hasSource() {
		after, err := p.fileBody.Model().PlanReader("source", readingcontrol.Request{Mode: "goto.apply", Line: fmt.Sprint(p.notes.Line()), HasLine: true}, p.fileBody.Reading(), a.fileBodyDiffOptions(p))
		if err == nil {
			p.fileBody = p.fileBody.WithReading(after)
			p.bodyReadingVersion++
			p.bodyDelivery = filebodyview.Delivery{Kind: "reveal", Version: p.bodyReadingVersion}
		}
		p.installDiscussionState(p.notes.WithLine(0))
	}
	restoreReadingPreview(p)
	if anchor := p.notes.Comment(); anchor != nil && anchor.Path == p.CurrentPath() && p.hasDiff() {
		a.revealCommentLine(p, anchor.Side, anchor.Line)
		p.installDiscussionState(p.notes.WithComment(nil))
	}
}

func (a *App) fileReader() filecontent.Reader {
	return filecontent.Reader{Cache: &a.fileCache, Renderer: a.renderer, BlockKey: clipboard.TextKey}
}

func (a *App) closeFileCache()                   { a.fileCache.Close() }
func (a *App) clearFileCache()                   { a.fileCache.Clear() }
func (a *App) fileCacheUsage() filecontent.Usage { return a.fileCache.Usage() }
