package files

import (
	"maps"
	"slices"
	"sort"
	"strings"
	"xggit/internal/detailread"

	"xggit/internal/gitread"
)

// folderMode is what Git writes for an entry that is a folder.
const folderMode = "040000"

// Directory is what has been read of the files of a revision: some folders, or
// all paths. It never changes once a page shows it, so that the details that
// are still drawn while others are read keep theirs.
type Directory struct {
	key             string
	comparison      gitread.Comparison
	changes         map[string]gitread.File
	statisticsError string

	folders map[string][]gitread.File
	failed  map[string]string // why a folder could not be read
	all     []gitread.File
	whole   bool // all has been read
}

// Read is what the application has read of a revision to begin with.
type Read struct {
	Key             string // the repository and revision
	Comparison      gitread.Comparison
	Changes         map[string]gitread.File
	StatisticsError string
	Folders         map[string][]gitread.File
	All             []gitread.File
	Whole           bool
}

func copyChanges(v map[string]gitread.File) map[string]gitread.File {
	out := maps.Clone(v)
	for k, f := range out {
		if f.Stats != nil {
			out[k] = copyFile(f)
		}
	}
	return out
}

func copyFolders(v map[string][]gitread.File) map[string][]gitread.File {
	out := maps.Clone(v)
	for k, entries := range out {
		out[k] = copyFiles(entries)
	}
	return out
}

func NewDirectory(r Read) *Directory {
	if r.Folders == nil {
		r.Folders = map[string][]gitread.File{}
	}
	return &Directory{
		key: r.Key, comparison: r.Comparison, changes: copyChanges(r.Changes), statisticsError: r.StatisticsError,
		folders: copyFolders(r.Folders), failed: map[string]string{}, all: copyFiles(r.All), whole: r.Whole,
	}
}

// Read is what is known, for another read to go on from. Nothing is known of a
// nil Directory.
func (d *Directory) Read() Read {
	if d == nil {
		return Read{Folders: map[string][]gitread.File{}}
	}
	return Read{Key: d.key, Comparison: d.comparison, Changes: copyChanges(d.changes), StatisticsError: d.statisticsError, Folders: d.Folders(), All: copyFiles(d.all), Whole: d.whole}
}

func (d *Directory) copy() *Directory {
	next := *d
	next.folders, next.failed = maps.Clone(d.folders), maps.Clone(d.failed)
	return &next
}

func (d *Directory) Key() string { return d.key }
func (d *Directory) Whole() bool { return d.whole }
func (d *Directory) Folders() map[string][]gitread.File {
	return copyFolders(d.folders)
}

func (d *Directory) Loaded(folder string) bool {
	_, ok := d.folders[folder]
	return ok
}

func (d *Directory) Failure(folder string) string { return d.failed[folder] }

// Failed lists the folders that could not be read.
func (d *Directory) Failed() []string { return slices.Sorted(maps.Keys(d.failed)) }

// WithFolder keeps what was read of one folder.
func (d *Directory) WithFolder(folder string, entries []gitread.File) *Directory {
	next := d.copy()
	next.folders[folder] = copyFiles(entries)
	delete(next.failed, folder)
	return next
}

func (d *Directory) WithFailure(folder, reason string) *Directory {
	next := d.copy()
	next.failed[folder] = reason
	return next
}

// WithAll keeps every path of the revision. The folders follow from it when
// they are opened, which Indexed prepares.
func (d *Directory) WithAll(files []gitread.File) *Directory {
	next := d.copy()
	next.all, next.whole = copyFiles(files), true
	return next
}

// WithFound adds the folders that were read on the way to a file. One that is
// known already stays as it is, and is no longer a failed one.
func (d *Directory) WithFound(folders map[string][]gitread.File) *Directory {
	next := d
	for folder, entries := range folders {
		loaded := d.Loaded(folder)
		if loaded && d.failed[folder] == "" {
			continue
		}
		if next == d {
			next = d.copy()
		}
		if !loaded {
			next.folders[folder] = copyFiles(entries)
		}
		delete(next.failed, folder)
	}
	return next
}

// Indexed fills in every folder from all paths.
func (d *Directory) Indexed() *Directory {
	next := d.copy()
	entries := map[string][]gitread.File{"": {}}
	seen := map[string]bool{}
	for _, file := range next.all {
		parts := strings.Split(file.Path, "/")
		parent := ""
		for i := 0; i < len(parts)-1; i++ {
			folder := strings.Join(parts[:i+1], "/")
			if !seen[folder] {
				entries[parent] = append(entries[parent], gitread.File{Path: folder, Mode: folderMode})
				seen[folder] = true
			}
			if _, ok := entries[folder]; !ok {
				entries[folder] = []gitread.File{}
			}
			parent = folder
		}
		entries[parent] = append(entries[parent], file)
	}
	for folder, files := range entries {
		if next.Loaded(folder) {
			continue
		}
		sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
		next.folders[folder] = files
	}
	return next
}

// withoutFailures forgets why folders could not be read.
func (d *Directory) withoutFailures() *Directory {
	next := d.copy()
	next.failed = map[string]string{}
	return next
}

// files lists the paths that are known, in the order of their folders.
func (d *Directory) files(whole bool) []gitread.File {
	if whole && d.whole {
		return d.all
	}
	var out []gitread.File
	for _, folder := range slices.Sorted(maps.Keys(d.folders)) {
		for _, f := range d.folders[folder] {
			if f.Mode != folderMode {
				out = append(out, f)
			}
		}
	}
	return out
}

// ReadDirectory detaches the tree result while still on the worker. Its
// identity must match the requested revision again at publication.
func ReadDirectory(key string, comparison gitread.Comparison, tree *detailread.TreeResult) *Directory {
	if tree == nil {
		return nil
	}
	return NewDirectory(Read{Key: key, Comparison: comparison, Changes: tree.Changes, StatisticsError: tree.StatisticsError, Folders: tree.Dirs, All: tree.Full, Whole: tree.FullLoaded})
}
func (d *Directory) MatchesKey(key string) bool { return d != nil && d.key == key }
