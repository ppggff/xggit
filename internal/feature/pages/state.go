package pages

import (
	"slices"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// State is the installed page identity, reading target and file selection.
// The live repository and job handles stay in the application. These
// methods never update an existing page or expose its writable slices.
type State struct {
	id, title, notice     string
	kind                  pagekind.Kind
	onlyFile              bool
	target                readtarget.ReadingTarget
	commit                gitread.Commit
	file                  gitread.File
	currentPath           string
	sourceRev, sourcePath string
	mode, preview         int
}

func NewState(id, title string, kind pagekind.Kind) State {
	return State{id: id, title: title, kind: kind, onlyFile: true}
}
func copyFile(v gitread.File) gitread.File {
	if v.Stats != nil {
		s := *v.Stats
		v.Stats = &s
	}
	return v
}
func copyCommit(v gitread.Commit) gitread.Commit {
	v.Parents = slices.Clone(v.Parents)
	return v
}

func (s State) ID() string                              { return s.id }
func (s State) Title() string                           { return s.title }
func (s State) Notice() string                          { return s.notice }
func (s State) Kind() pagekind.Kind                     { return s.kind }
func (s State) OnlyFile() bool                          { return s.onlyFile }
func (s State) ReadingTarget() readtarget.ReadingTarget { return s.target }
func (s State) Comparison() gitread.Comparison          { return s.target.Comparison }
func (s State) Scope() string                           { return s.target.Scope }
func (s State) SinglePath() string                      { return s.target.SinglePath }
func (s State) Side() int                               { return s.target.Side }
func (s State) Commit() gitread.Commit                  { return copyCommit(s.commit) }
func (s State) CommitID() string                        { return s.commit.OID }
func (s State) ParentCount() int                        { return len(s.commit.Parents) }
func (s State) ParentAt(i int) string                   { return s.commit.Parents[i] }
func (s State) SameParents(other []string) bool         { return slices.Equal(s.commit.Parents, other) }
func (s State) File() gitread.File                      { return copyFile(s.file) }
func (s State) CurrentPath() string                     { return s.currentPath }
func (s State) SourceRevision() string                  { return s.sourceRev }
func (s State) SourcePath() string                      { return s.sourcePath }
func (s State) Mode() int                               { return s.mode }
func (s State) Preview() int                            { return s.preview }

func (s State) WithID(id string) State {
	s.id = id
	return s
}

func (s State) WithTitle(title string) State {
	s.title = title
	return s
}

func (s State) WithNotice(notice string) State {
	s.notice = notice
	return s
}

func (s State) WithKind(kind pagekind.Kind) State {
	s.kind = kind
	return s
}

func (s State) WithOnlyFile(only bool) State {
	s.onlyFile = only
	return s
}

func (s State) WithTarget(target readtarget.ReadingTarget) State {
	s.target = target
	return s
}

func (s State) WithComparison(comparison gitread.Comparison) State {
	s.target.Comparison = comparison
	return s
}

func (s State) WithScope(scope string) State {
	s.target.Scope = scope
	return s
}

func (s State) WithSide(side int) State {
	s.target.Side = side
	return s
}

func (s State) WithCommit(commit gitread.Commit) State {
	s.commit = copyCommit(commit)
	return s
}

func (s State) WithFile(file gitread.File) State {
	s.file = copyFile(file)
	return s
}

func (s State) WithPath(path string) State {
	s.currentPath = path
	return s
}

func (s State) WithSource(revision, path string) State {
	s.sourceRev, s.sourcePath = revision, path
	return s
}

func (s State) WithRevision(revision string) State {
	s.sourceRev = revision
	return s
}

func (s State) WithMode(mode int) State {
	s.mode = mode
	return s
}

func (s State) WithPreview(preview int) State {
	s.preview = preview
	return s
}

// WithWorkingScope switches both halves atomically. WithScope alone is
// also used for saved targets whose comparison has separate provenance.
func (s State) WithWorkingScope(scope string) State {
	s.target.Scope, s.target.Comparison.Scope = scope, scope
	return s
}
func (s State) WithSinglePath(path string) State { s.target.SinglePath = path; return s }

// Detached retains the exact target while giving a previously displayed
// detail its own commit parents and line statistics.
func (s State) Detached() State {
	s.commit = copyCommit(s.commit)
	s.file = copyFile(s.file)
	return s
}

func (s State) CommitShallow() bool   { return s.commit.Shallow }
func (s State) SummaryOnly() bool     { return s.commit.SummaryOnly }
func (s State) CommitSubject() string { return s.commit.Subject() }
