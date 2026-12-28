package app

// Cross-feature coordination. Keep the displayed file list, directory identity and in-flight
// tree reads on the same page.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/detailread"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/files"
	"xggit/internal/gitread"
)

// A file click moves the highlight immediately. Only successful publication
// changes currentPath, the installed body and the workspace checkpoint.
func (a *App) displayedFiles(s *session, p *page) files.Page {
	list := a.filesPage(p)
	if detailTargetPending(p) {
		list.HighlightedPath = ""
	} else if p.fileJob.Busy {
		if request := a.fileRequestState(s, p); request != nil && request.Status == "accepted" {
			list.HighlightedPath = request.Path
		} else if p.detail.Next().Path != "" {
			list.HighlightedPath = p.detail.Next().Path
		}
	}
	return list
}

// A change identifies the whole patch. A version tree identifies a source
// object. The preview and active diff side belong to displayedReading only.
func (p *page) listedTarget(file gitread.File) cli.ReadingAddress {
	if p.Mode() == 1 {
		rev, path := p.Comparison().New, file.Path
		if p.files.Directory() == nil && p.SinglePath() != "" {
			rev, path = detailread.FileSource(p.repo, p.Comparison(), file, p.Scope(), p.Side())
		}
		return cli.ReadingAddress{ViewTarget: cli.ViewTarget{Kind: "source", Version: rev, Path: path}}
	}
	return cli.ReadingAddress{ViewTarget: cli.ViewTarget{Kind: "file", Old: p.Comparison().Old, New: p.Comparison().New}, ListPath: file.Path}
}

// treeKey names the revision whose files the page can browse.
func treeKey(p *page) string {
	if t, live := p.ReadingTarget().HeadScopedTarget(); live {
		return p.repo.Path + "\x00" + t.Comparison.New
	}
	return p.repo.Path + "\x00" + p.Comparison().New
}

func (p *page) installFilesState(next files.State) { p.files = next }

func (p *page) copyDisplayedFiles(snapshot *page) {
	snapshot.files = p.shownFiles()
}

func (p *page) reportTreeReadError(message string) { p.treeJob.ReportError(message) }
func (p *page) stopTreeRead()                      { p.treeJob.Stop() }
func (p *page) treeReadSlot() *cmdexec.Slot        { return &p.treeJob }
