package files

import (
	"iter"
	"maps"
	"slices"

	"xggit/internal/filelist"
	"xggit/internal/gitread"
)

// Page is a page with its list, as the list and its commands need it.
type Page struct {
	State           State
	Mode            int // of the details: 0 lists changes, 1 the files of a revision
	Comparison      gitread.Comparison
	HighlightedPath string // the file that is highlighted
	Counting        bool   // the numbers of lines are being read

	// For commands.
	Side        int
	Scope       string
	Selection   uint64 // counts the choices of commits
	Lists       bool   // it is a page with files
	Refused     error  // why the list cannot change
	Unavailable bool   // the repository is not accessible
	Restoring   bool   // the page is not complete yet
	Waiting     bool   // something else is about to be shown
	Reads       bool   // a read of folders is running
	Request     string // the command that reads, if one does
	Window      bool
}

func (p Page) Revision() bool { return p.Mode == 1 }

// HasChanges reports whether the current comparison can decorate this revision.
func (p Page) HasChanges() bool { return p.changes() != nil }

func (p Page) changes() map[string]gitread.File {
	if d := p.State.directory; p.Revision() && d != nil && d.comparison == p.Comparison {
		return d.changes
	}
	return nil
}

// Numbered reports that a file without a change can still have numbers of lines.
func (p Page) Numbered() bool {
	if !p.Revision() {
		return false
	}
	if p.State.directory == nil {
		return p.State.statistics != ""
	}
	return p.State.directory.comparison == p.Comparison && p.State.directory.statisticsError != ""
}

// Row is a file as its row shows it. The tree itself keeps the path, mode and
// object of the revision, even where the change was a new name.
func (p Page) Row(f gitread.File) gitread.File {
	if change, ok := p.changes()[f.Path]; ok {
		f.Status, f.Stats = change.Status, copyStats(change.Stats)
	}
	return f
}

// Count is the number of files listed.
func (p Page) Count() int {
	if p.State.rows != nil {
		return len(p.State.rows.files)
	}
	return len(p.State.files)
}

// Highlighted is the chosen file, which the filter may leave out of the list.
func (p Page) Highlighted() iter.Seq[gitread.File] {
	return func(yield func(gitread.File) bool) {
		if p.HighlightedPath == "" {
			return
		}
		if f, ok := p.State.Listed(p.HighlightedPath); ok {
			yield(f)
		} else if f, ok := p.State.Known(p.HighlightedPath); ok {
			yield(f)
		}
	}
}

// Adjacent is the file before or after the highlighted one, or why there is none.
func (p Page) Adjacent(previous bool) (string, string) {
	last := ""
	found := p.HighlightedPath == ""
	for f := range p.State.InOrder() {
		if found && !previous {
			return f.Path, ""
		}
		if f.Path == p.HighlightedPath {
			if previous {
				if last == "" {
					return "", "end_of_list"
				}
				return last, ""
			}
			found = true
		}
		last = f.Path
	}
	if previous && p.HighlightedPath == "" {
		return last, ""
	}
	if found && last != "" {
		return "", "end_of_list"
	}
	return "", "target_unavailable"
}

// Summary is the list for state queries.
type Summary struct {
	filelist.Order
	PartialList       bool   `json:"partialList,omitempty"`
	StatisticsLoading bool   `json:"statisticsLoading,omitempty"`
	StatisticsError   string `json:"statisticsError,omitempty"`
	filelist.View
	Pending *Pending `json:"pending,omitempty"`
}

// Pending is what will be listed once every path has been read.
type Pending struct {
	RequestID string `json:"requestId"`
	Scope     string `json:"scope"`
	Layout    string `json:"layout"`
}

func (p Page) Options() filelist.Summary { return p.State.options.Summary(p.Revision()) }

func (p Page) Summary() *Summary {
	if !p.Lists {
		return nil
	}
	v := p.Options()
	out := &Summary{Order: v.Order, View: v.View, PartialList: p.State.partial, StatisticsLoading: p.Counting, StatisticsError: p.StatisticsError()}
	if asked := p.State.reading.Asked; asked != nil && p.Reads && !p.Waiting {
		out.Pending = &Pending{RequestID: p.Request, Scope: asked.Scope, Layout: asked.Layout}
	}
	return out
}

// FolderRead is the folder that is being read, for state queries.
type FolderRead struct {
	RequestID string `json:"requestId,omitempty"`
	Path      string `json:"path"`
	Kind      string `json:"kind"`
}

// FolderRead leaves out a read for another choice of what is listed, which
// Summary describes.
func (p Page) FolderRead(kind string) *FolderRead {
	r := p.State.reading
	if !p.Reads || r.Folder == "" || r.Asked != nil {
		return nil
	}
	return &FolderRead{RequestID: p.Request, Path: r.Folder, Kind: kind}
}

// StatisticsError is why the numbers of lines on the page are missing.
func (p Page) StatisticsError() string {
	d := p.State.directory
	if p.Revision() && d != nil && d.comparison == p.Comparison {
		return d.statisticsError
	}
	if d == nil && (p.Revision() || len(p.State.files) > 0) {
		return p.State.statistics
	}
	return ""
}

// Folder is a folder for state queries.
type Folder struct {
	Path     string `json:"path"`
	Expanded bool   `json:"expanded"`
	Loaded   bool   `json:"loaded"`
	Error    string `json:"error,omitempty"`
}

// FolderSummary is how much of a folder is shown and known, or of all folders.
// A bulk result has counts only. The target names a single folder.
type FolderSummary struct {
	Expanded    bool   `json:"expanded"`
	Loaded      bool   `json:"loaded"`
	LoadedCount int    `json:"loadedCount"`
	FullLoaded  bool   `json:"fullLoaded"`
	Error       string `json:"error,omitempty"`
}

const maxFolders = 256

// Folders lists the first folders by name.
func (s State) Folders() []Folder {
	keys := slices.Sorted(maps.Keys(s.Tree().children))
	keys = keys[:min(maxFolders, len(keys))]
	out := make([]Folder, 0, len(keys))
	for _, key := range keys {
		v := Folder{Path: key, Expanded: s.open.Has(key), Loaded: true}
		if s.directory != nil && !s.options.Whole() {
			v.Loaded, v.Error = s.directory.Loaded(key), s.directory.Failure(key)
		}
		out = append(out, v)
	}
	return out
}

// About describes one folder, or the whole list for "".
func (s State) About(folder string) FolderSummary {
	v := FolderSummary{Expanded: !s.collapsed, Loaded: s.directory == nil}
	if folder != "" {
		v.Expanded = s.open.Has(folder)
	}
	if d := s.directory; d != nil {
		v.FullLoaded, v.LoadedCount = d.whole, len(d.folders)
		if folder == "" {
			v.Loaded = d.whole
		} else {
			v.Loaded, v.Error = d.Loaded(folder), d.Failure(folder)
		}
	}
	return v
}
