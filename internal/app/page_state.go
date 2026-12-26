package app

import (
	"slices"

	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// pageState is what a page shows: which page it is, the target it reads and
// which commit and file are open in it. It is a value. The methods return a
// changed copy, and a page takes a new state only as a whole, so what a read,
// a receipt or a display has captured never changes underneath it.
type pageState struct {
	id, title string
	kind      pagekind.Kind
	repo      *gitread.Repo
	onlyFile  bool // a file history shows only the changes of its file

	readtarget.ReadingTarget
	commit                gitread.Commit
	file                  gitread.File
	currentPath           string
	sourceRev, sourcePath string // the version and name of the file whose text is open
	mode, preview         int
}

func (s pageState) withID(id string) pageState {
	s.id = id
	return s
}

func (s pageState) withTitle(title string) pageState {
	s.title = title
	return s
}

func (s pageState) withKind(kind pagekind.Kind) pageState {
	s.kind = kind
	return s
}

func (s pageState) withRepo(repo *gitread.Repo) pageState {
	s.repo = repo
	return s
}

func (s pageState) withOnlyFile(only bool) pageState {
	s.onlyFile = only
	return s
}

func (s pageState) withTarget(target readtarget.ReadingTarget) pageState {
	s.ReadingTarget = target
	return s
}

func (s pageState) withComparison(comparison gitread.Comparison) pageState {
	s.Comparison = comparison
	return s
}

// withScope reads the working tree, the index or both.
func (s pageState) withScope(scope string) pageState {
	s.Scope = scope
	return s
}

func (s pageState) withSide(side int) pageState {
	s.Side = side
	return s
}

func (s pageState) withCommit(commit gitread.Commit) pageState {
	s.commit = commit
	return s
}

func (s pageState) withFile(file gitread.File) pageState {
	s.file = file
	return s
}

func (s pageState) withPath(path string) pageState {
	s.currentPath = path
	return s
}

func (s pageState) withSource(revision, path string) pageState {
	s.sourceRev, s.sourcePath = revision, path
	return s
}

func (s pageState) withRevision(revision string) pageState {
	s.sourceRev = revision
	return s
}

func (s pageState) withMode(mode int) pageState {
	s.mode = mode
	return s
}

func (s pageState) withPreview(preview int) pageState {
	s.preview = preview
	return s
}

// readWorkingScope lets a page of uncommitted changes read another part of them.
func (p *page) readWorkingScope(scope string) {
	comparison := p.Comparison
	comparison.Scope = scope
	p.pageState = p.withScope(scope).withComparison(comparison)
}

// detached shares no slice with the state it was taken from.
func (s pageState) detached() pageState {
	s.commit.Parents = slices.Clone(s.commit.Parents)
	return s
}

// installPreview changes only the mode of an installed reading target.
// Delivery and focus belong to the command or restore that selected the view.
func (p *page) installPreview(preview int) { p.pageState = p.withPreview(preview) }
