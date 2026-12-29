package app

// Cross-feature coordination. Install page content with the repository reader and manage the
// shared file cache lifetime.

import (
	"xggit/internal/feature/body"
	"xggit/internal/feature/clipboard"
	"xggit/internal/filereading"

	"xggit/internal/filebodyview"
	"xggit/internal/filecontent"
)

// installFileContent replaces the page's document. Execution and snapshot
// ports validate the original target before they call it.
func (a *App) installFileContent(p *page, v *filecontent.Content) {
	p.bodyDelivery = filebodyview.Delivery{}
	plan := body.PlanInstallation(v, p.SinglePath(), p.Side())
	var instance uint64
	if plan.Outline {
		instance = historyCommandIdentity.Add(1)
	}
	p.fileBody = p.fileBody.WithContent(v, instance)
	p.bodyDocumentVersion++
	p.installPageState(p.WithSource(v.Revision, v.Path))
	if plan.NoticeOnly {
		p.installPreview(1)
		p.installDetailState(p.info.WithNotice(v.Message))
		return
	}

	a.configurePageDiff(p)
	// Freshly reconstructed readers start on the requested file side.
	// A saved reading pose, when present, is applied below.
	p.fileBody = p.fileBody.InitialSide(plan)
	setLoadedFileStats(p, v.Stats)

	a.installMarkdownRead(p, v.Repo, v.Revision, v.Path, v.Binding)
	p.installDetailState(p.info.WithNotice(v.Message))
	if plan.Source {
		p.installPreview(1)
	}
	if after, reveal, consume := p.fileBody.SourceLine(p.notes.Line(), func() filereading.DiffOptions { return a.fileBodyDiffOptions(p) }); consume {
		if reveal {
			p.fileBody = p.fileBody.WithReading(after)
			p.bodyReadingVersion++
			p.bodyDelivery = filebodyview.Delivery{Kind: "reveal", Version: p.bodyReadingVersion}
		}
		p.installDiscussionState(p.notes.WithLine(0))
	}
	restoreReadingPreview(p)
	if anchor := p.notes.Comment(); anchor != nil && p.fileBody.CanRevealComment(anchor.Path, p.CurrentPath()) {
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
