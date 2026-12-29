// Package files is the list of files on a page: the changed files or those of a
// revision, which of them are shown and in what shape, the open folders and the
// place in the list, and the commands that change these.
package files

import (
	"fmt"
	"iter"
	"maps"
	"path"
	"slices"

	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/pathlabel"
	"xggit/internal/rowset"
	"xggit/internal/stdwidgets"
	"xggit/internal/viewstate"
)

// State is the file list of a page. The methods that change something return a
// changed copy.
type State struct {
	options filelist.Options
	hidden  bool // page-level visibility survives list replacements and mode changes

	files      []gitread.File // all of them, before the filter
	partial    bool           // only the first of them has been read
	statistics string         // why their lines could not be counted
	counted    map[string]*gitread.LineStats

	directory *Directory   // of a revision whose files are browsed
	kept      []*Directory // read before, the oldest first

	rows       *Tree
	hints      map[string]string
	generation uint64 // of the rows
	counts     uint64 // of their numbers of lines

	open      rowset.Set[string]
	collapsed bool     // the user closed all folders
	filtering bool     // a filter opened folders of its own
	before    []string // and these were open before it

	place Place
	other *Other

	reading Reading
}

// Place is where the list is scrolled to.
type Place struct {
	Position stdwidgets.ListPosition
	Anchor   string // the row at the top
	Known    bool   // the list has been shown there
	Version  uint64 // changes when the list has to go to Position
	Reveal   uint64 // and when it may show the chosen file
}

// Reading is the folder that is being read. The application runs the read.
type Reading struct {
	Folder string         // or AllFolders
	All    bool           // every path is read
	Expand bool           // all folders open once it is done
	Paused bool           // the user stopped reading the open folders
	Retry  bool           // it failed before
	Asked  *filelist.View // what will be listed then
	Choice uint64         // counts the choices of what is listed
}

const AllFolders = "*"

func (s State) Hidden() bool { return s.hidden }

func (s State) WithHidden(hidden bool) State {
	s.hidden = hidden
	return s
}

// NeedsWholeTree is shared by the reader and the installed list. A
// flat list needs every path even with whole-tree mode turned off.
func (s State) NeedsWholeTree() bool { return s.options.Whole() || s.options.Flat() }

func (s State) Options() filelist.Options { return s.options }
func (s State) Partial() bool             { return s.partial }
func (s State) Directory() *Directory     { return s.directory }
func (s State) Collapsed() bool           { return s.collapsed }
func (s State) Generation() uint64        { return s.generation }
func (s State) Counts() uint64            { return s.counts }
func (s State) Place() Place              { return s.place }
func (s State) Reading() Reading          { return s.reading.copy() }

func (r Reading) copy() Reading {
	if r.Asked != nil {
		view := *r.Asked
		r.Asked = &view
	}
	return r
}

// A file is a value except for its optional line counts. Keep both sides of
// the feature boundary independent, even when a caller updates a count later.
func copyStats(v *gitread.LineStats) *gitread.LineStats {
	if v == nil {
		return nil
	}
	s := *v
	return &s
}

func copyFile(f gitread.File) gitread.File {
	f.Stats = copyStats(f.Stats)
	return f
}

func copyFiles(v []gitread.File) []gitread.File {
	out := slices.Clone(v)
	for i := range out {
		if out[i].Stats != nil {
			out[i] = copyFile(out[i])
		}
	}
	return out
}

func (s State) Hint(path string) string { return s.hints[path] }

// Files lists all files that are known, without regard to the filter.
func (s State) Files() []gitread.File { return copyFiles(s.files) }

// Loaded distinguishes a completed empty list from one not yet read.
func (s State) Loaded() bool { return s.files != nil }

// First returns the first file of a nonempty list.
func (s State) First() gitread.File { return copyFile(s.files[0]) }

func (s State) Len() int { return len(s.files) }

// Known finds a file among them.
func (s State) Known(path string) (gitread.File, bool) {
	for _, f := range s.files {
		if f.Path == path && f.Mode != folderMode {
			return copyFile(s.withCount(f)), true
		}
	}
	return gitread.File{}, false
}

// Tree is what is listed. It is empty before anything has been read.
func (s State) Tree() *Tree {
	if s.rows == nil {
		return &Tree{}
	}
	return s.rows
}

// Listed finds a file that the filter lets through.
func (s State) Listed(path string) (gitread.File, bool) {
	f, ok := s.Tree().files[path]
	return copyFile(s.withCount(f)), ok
}

// InOrder visits the listed files from top to bottom.
func (s State) InOrder() iter.Seq[gitread.File] {
	files := slices.Values(s.files)
	if s.rows != nil {
		files = s.rows.inOrder()
	}
	return func(yield func(gitread.File) bool) {
		for f := range files {
			if !yield(copyFile(s.withCount(f))) {
				return
			}
		}
	}
}

func (s State) withCount(f gitread.File) gitread.File {
	if stats, ok := s.counted[f.Path]; ok {
		f.Stats = stats
	}
	return f
}

// StatisticsError is why lines could not be counted. The two kinds of lists
// fail separately.
func (s State) StatisticsError() string { return s.statistics }

func (s State) WithStatisticsError(reason string) State {
	s.statistics = reason
	return s
}

func (s State) WithPartial(partial bool) State {
	s.partial = partial
	return s
}

func (s State) WithOptions(o filelist.Options) State {
	s.options = o
	return s
}

// Folders.

func (s State) Opened(folder string) bool     { return s.open.Has(folder) }
func (s State) OpenFolders() iter.Seq[string] { return s.open.All() }
func (s State) OpenCount() int                { return s.open.Len() }

// Rows and Token name the rows that are listed on a page and which of them are
// open: Rows for the component that draws them, Token for clients.
func (s State) Rows(page uint64) string {
	var roots *string
	if t := s.Tree(); len(t.roots) > 0 {
		roots = &t.roots[0]
	}
	return fmt.Sprintf("files:%d:%d:%d:%p:%d", page, s.generation, s.open.Revision(), roots, len(s.Tree().roots))
}

func (s State) Token(page uint64) string {
	return fmt.Sprintf("tree:%d:%d:%d", page, s.generation, s.open.Revision())
}

// OpenRevision tells whether folders were opened or closed since.
func (s State) OpenRevision() uint64 { return s.open.Revision() }

// Expanded reports a folder that can be seen into: it and those above are open.
func (s State) Expanded(folder string) bool {
	if !s.open.Has(folder) {
		return false
	}
	for parent := path.Dir(folder); parent != "." && parent != ""; parent = path.Dir(parent) {
		if !s.open.Has(parent) {
			return false
		}
	}
	return true
}

func (s State) opening(folders iter.Seq[string]) State {
	s.open = s.open.Edited(func(open *rowset.Set[string]) {
		for folder := range folders {
			open.Add(folder)
		}
	})
	return s
}

func (s State) Opening(folders ...string) State { return s.opening(slices.Values(folders)) }

func (s State) Closing(folders ...string) State {
	s.open = s.open.Edited(func(open *rowset.Set[string]) {
		for _, folder := range folders {
			open.Remove(folder)
		}
	})
	return s
}

func (s State) closingAll() State {
	s.open = s.open.Edited((*rowset.Set[string]).Clear)
	return s
}

// KeptOpen are the folders that stay open without the filter.
func (s State) KeptOpen() []string {
	folders := slices.Collect(s.open.All())
	if s.filtering {
		folders = slices.Clone(s.before)
	}
	return folders
}

// Expand opens or closes folders as the user asked for.
func (s State) Expand(folders []string, open bool) State {
	s = s.moved()
	var before rowset.Set[string]
	for _, folder := range s.before {
		before.Add(folder)
	}
	for _, folder := range folders {
		if open {
			before.Add(folder)
		} else {
			before.Remove(folder)
		}
	}
	if open {
		s = s.Opening(folders...)
		s.collapsed = false
	} else {
		s = s.Closing(folders...)
	}
	if s.filtering {
		s.before = slices.Collect(before.All())
	}
	return s
}

func (s State) CollapseAll() State {
	s = s.moved().closingAll()
	s.collapsed = true
	if s.filtering {
		s.before = nil
	}
	s.reading.Expand = false
	return s
}

// ExpandLoaded opens every folder whose files are known.
func (s State) ExpandLoaded() State {
	s = s.moved()
	s.collapsed = false
	lazy := s.directory != nil && !s.options.Whole()
	s = s.opening(func(yield func(string) bool) {
		for folder := range s.Tree().Folders() {
			if lazy && !s.directory.Loaded(folder) {
				continue
			}
			if !yield(folder) {
				return
			}
		}
	})
	if s.filtering {
		s.before = slices.Collect(s.open.All())
	}
	return s
}

// Revealing opens the folders above a file, unless the user closed them all.
func (s State) Revealing(file string) State {
	if s.collapsed {
		return s
	}
	return s.opening(func(yield func(string) bool) {
		for folder := path.Dir(file); folder != "." && folder != ""; folder = path.Dir(folder) {
			if !yield(folder) {
				return
			}
		}
	})
}

// Unread is an open folder that still has to be read.
func (s State) Unread() string {
	var next string
	for folder := range s.open.All() {
		if next != "" && next < folder || !s.Expanded(folder) || s.directory.Failure(folder) != "" || s.directory.Loaded(folder) {
			continue
		}
		if s.Tree().IsFolder(folder) {
			next = folder
		}
	}
	return next
}

func (s State) HasFolders() bool {
	return slices.ContainsFunc(s.Tree().roots, s.hasRows)
}

func (s State) hasRows(key string) bool { return s.rows.children[key] != nil }

func (s State) AllCollapsed() bool {
	return !slices.ContainsFunc(s.Tree().roots, func(key string) bool { return s.hasRows(key) && s.open.Has(key) })
}

// What is listed.

// moved makes the list go where the state says.
func (s State) moved() State {
	s.place.Version++
	s.place.Reveal++
	return s
}

// Arranged lists the files anew. A filter that was typed also opens the folders
// of what it finds.
func (s State) Arranged(revision, reveal bool) State {
	s = s.moved().filtered()
	s.generation++
	s.hints = nil
	if !revision || s.options.Flat() {
		paths := make([]string, len(s.files))
		for i, f := range s.files {
			paths[i] = f.Path
		}
		s.hints = pathlabel.Hints(paths)
	}
	if revision && s.directory != nil && !s.NeedsWholeTree() {
		s.rows = folderTree(s.directory, s.options)
	} else {
		s.rows = listTree(s.files, s.options)
	}
	if reveal {
		s = s.revealMatches()
	}
	return s
}

// filtered remembers the open folders when a filter begins, and returns to them
// when it ends.
func (s State) filtered() State {
	if s.options.Filter() != "" && !s.filtering {
		s.before, s.filtering = slices.Collect(s.open.All()), true
	} else if s.options.Filter() == "" && s.filtering {
		before := s.before
		s.open = s.open.Edited(func(open *rowset.Set[string]) {
			open.Clear()
			for _, folder := range before {
				open.Add(folder)
			}
		})
		s.before, s.filtering = nil, false
	}
	return s
}

func (s State) revealMatches() State {
	if s.options.Filter() == "" || s.options.Flat() || s.collapsed {
		return s
	}
	// Only folders above a match: those not read yet are listed as well, but
	// they stay closed.
	return s.opening(func(yield func(string) bool) {
		for file := range s.rows.files {
			for folder := path.Dir(file); folder != "." && folder != ""; folder = path.Dir(folder) {
				if _, known := s.rows.children[folder]; known && !yield(folder) {
					return
				}
			}
		}
	})
}

// WithFiles lists other files.
func (s State) WithFiles(files []gitread.File, revision bool) State {
	s.files, s.counted = copyFiles(files), nil
	return s.Arranged(revision, true)
}

const keptDirectories = 4

// WithDirectory browses a revision, or more of it than before.
func (s State) WithDirectory(d *Directory, revision bool) State {
	counted := s.counted
	if old := s.directory; old == nil || old.key != d.key || old.comparison != d.comparison || !s.options.Whole() || !d.whole {
		counted = nil
	}
	s.directory = d
	s.kept = slices.Clone(s.kept)
	if i := slices.IndexFunc(s.kept, func(k *Directory) bool { return k.key == d.key }); i >= 0 {
		s.kept[i] = d
	} else if s.kept = append(s.kept, d); len(s.kept) > keptDirectories {
		s.kept = s.kept[1:]
	}
	s.files, s.counted = d.files(s.options.Whole()), counted
	return s.Arranged(revision, true)
}

// Canceled notes that the user stopped reading folders. The one that was being
// read can be tried again.
func (s State) Canceled(reason string, revision bool) State {
	r := s.reading
	s.reading.Folder, s.reading.Expand, s.reading.Paused = "", false, true
	if s.directory != nil && !r.All && r.Folder != "" {
		return s.WithDirectory(s.directory.WithFailure(r.Folder, reason), revision)
	}
	return s
}

// Kept is what was read of a revision before.
func (s State) Kept(key string) *Directory {
	for _, d := range s.kept {
		if d.key == key {
			return d
		}
	}
	return nil
}

func (s State) WithoutKept() State {
	s.kept = nil
	return s
}

func (s State) WithoutDirectory() State {
	s.directory = nil
	return s
}

// Relisted lists the same files by the options.
func (s State) Relisted(revision bool) State {
	if s.directory != nil {
		return s.WithDirectory(s.directory, revision)
	}
	return s.Arranged(revision, true)
}

// Emptied keeps the choices and drops the files.
func (s State) Emptied() State {
	s.files, s.counted, s.rows = nil, nil, nil
	return s
}

// WithCount keeps the numbers of lines that reading a file found.
func (s State) WithCount(path string, stats *gitread.LineStats) State {
	if f, ok := s.Listed(path); ok && (f.Stats == nil || *f.Stats != *stats) {
		s.counts++
	}
	s.counted = maps.Clone(s.counted)
	if s.counted == nil {
		s.counted = map[string]*gitread.LineStats{}
	}
	s.counted[path] = copyStats(stats)
	return s
}

// WithCounts keeps the numbers of lines of the whole list, and reports the file
// at path among those that had none.
func (s State) WithCounts(files []gitread.File, path string) (State, *gitread.LineStats) {
	var found *gitread.LineStats
	s.files = slices.Clone(s.files)
	tree := *s.Tree()
	tree.files = maps.Clone(tree.files)
	for i, f := range files {
		if i >= len(s.files) || s.files[i].Path != f.Path || s.withCount(s.files[i]).Stats != nil {
			continue
		}
		s.files[i].Stats = copyStats(f.Stats)
		if shown, ok := tree.files[f.Path]; ok {
			shown.Stats = s.files[i].Stats
			tree.files[f.Path] = shown
		}
		if f.Path == path {
			found = f.Stats
		}
	}
	if s.rows != nil {
		s.rows = &tree
	}
	s.counts++
	s.statistics = ""
	return s, found
}

// The place in the list.

// At takes over where the list is.
func (s State) At(position stdwidgets.ListPosition, anchor string, known bool) State {
	s.place.Position, s.place.Anchor, s.place.Known = position, anchor, known
	return s
}

// MovedTo scrolls the list.
func (s State) MovedTo(position stdwidgets.ListPosition, anchor string) State {
	if !viewstate.ValidCoordinate(position.Offset) {
		position.Offset = 0
	}
	position.Row = max(0, position.Row)
	s = s.moved()
	s.place.Position, s.place.Anchor, s.place.Known = position, anchor, true
	return s
}

// Reset goes to the top.
func (s State) Reset() State {
	s = s.MovedTo(stdwidgets.ListPosition{}, "")
	s.place.Known = false
	return s
}

func (s State) WithReading(r Reading) State {
	s.reading = r.copy()
	return s
}

// WithRead notes that one folder is being read, and WithoutRead that no folder
// is any more.
func (s State) WithRead(folder string) State {
	s = s.WithoutRead()
	s.reading.Folder = folder
	return s
}

// Stopped also gives up opening all folders, and Resumed reads open folders
// again after the user stopped it.
func (s State) Stopped() State {
	s = s.WithoutRead()
	s.reading.Expand = false
	return s
}

func (s State) Resumed() State {
	s.reading.Paused = false
	return s
}

func (s State) WithoutRead() State {
	s.reading.Folder, s.reading.All, s.reading.Retry, s.reading.Asked = "", false, false, nil
	return s
}

// Shown is the state that the details go on to show while others are read.
func (s State) Shown(place Place) State {
	s.open, s.place = s.open.Clone(), place
	s.kept, s.before, s.filtering, s.other, s.reading = nil, nil, false, nil, Reading{}
	return s
}

// WithSelectedFolders merges only directories found by this file read.
// Ask for the native position only if this version of the directory
// actually gains entries or clears a previous failure.
func (s State) WithSelectedFolders(folders map[string][]gitread.File, revision bool, displayed func() State) State {
	if s.directory == nil {
		return s
	}
	next := s.directory.WithFound(folders)
	if next == s.directory {
		return s
	}
	return displayed().WithDirectory(next, revision)
}
