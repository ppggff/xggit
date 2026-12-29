package app

// Cross-feature coordination. Keep the displayed file list, directory identity and in-flight
// tree reads on the same page.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/files"
)

// A file click moves the highlight immediately. Only successful publication
// changes currentPath, the installed body and the workspace checkpoint.
func (a *App) displayedFiles(s *session, p *page) files.Page {
	return a.filesPage(p).Displayed(detailTargetPending(p), p.fileJob.Busy, p.detail.Next().Path, func() (string, string) {
		if r := a.fileRequestState(s, p); r != nil {
			return r.Path, r.Status
		}
		return "", ""
	})
}

// treeKey names the revision whose files the page can browse.
func treeKey(p *page) string {
	return files.TreeKey(p.repo.Path, p.ReadingTarget())
}

func (p *page) installFilesState(next files.State) { p.files = next }

func (p *page) copyDisplayedFiles(snapshot *page) {
	snapshot.files = p.shownFiles()
}

func (p *page) reportTreeReadError(message string) { p.treeJob.ReportError(message) }
func (p *page) stopTreeRead()                      { p.treeJob.Stop() }
func (p *page) treeReadSlot() *cmdexec.Slot        { return &p.treeJob }
