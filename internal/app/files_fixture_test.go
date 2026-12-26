package app

import (
	"slices"

	"xggit/internal/feature/files"
)

func (p *page) closeFolders() {
	p.files = p.files.Closing(slices.Collect(p.files.OpenFolders())...)
}

func (p *page) editFilesReading(change func(*files.Reading)) {
	v := p.files.Reading()
	change(&v)
	p.files = p.files.WithReading(v)
}

// listOf describes the list of a page without what an application adds.
func listOf(p *page) files.Page { return (&App{}).filesPage(p) }

func (p *page) fileRows(folder string) []string {
	rows, _ := p.files.Tree().Folder(folder)
	return rows
}
