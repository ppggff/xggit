package app

// Cross-feature coordination. Join the comparison endpoints, working base, file selection and
// content as one detached load.

import (
	"xggit/internal/feature/detail"
	"xggit/internal/feature/pages"

	"xggit/internal/feature/compare"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// Bind the repository operations without transferring the host or a live page to the worker.
func readingSources(reader filecontent.Reader) pages.LoadSources {
	return pages.LoadSources{ResolveWorkingBase: detail.ResolveWorkingBase, ReadFixedEnds: compare.ReadFixedEnds, Select: reader.Select}
}

func newReadingPage(repo *gitread.Repo, title string, l pages.Load) *page {
	p := newPage(repo, title, pagekind.Compare)
	p.installReadingLoad(l)
	return p
}

func (p *page) installReadingLoad(l pages.Load) {
	p.installTarget(l.ReadingTarget)
	p.installPageState(p.WithMode(l.Mode).WithCommit(l.Commit))
	p.installComparisonEnds(l.Endpoints)
	if l.Files != nil {
		p.installReadingList(l.Files)
		if l.SelectedFile.Path != "" {
			setFileIdentity(p, l.SelectedFile)
		}
	}
}

// A successful list read is the only authority for a canonical rename.
// A temporary inspection never changes the stored comparison's file scope.
func (p *page) installReadingList(files []gitread.File) {
	if target, ok := p.ListedTarget(p.compare.Visiting(), files); ok {
		p.installTarget(target)
	}
	p.installFilesState(p.listedFiles().WithFiles(files, p.Mode() == 1))
}
