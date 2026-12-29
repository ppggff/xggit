package files

import (
	"iter"
	"path"
	"slices"
	"strings"

	"xggit/internal/filelist"
	"xggit/internal/gitread"
)

// Tree is the files as they are listed: filtered, in folders and in order. It
// is worked out from the files and the options, and never changes.
//
// Rows are named by the path in the repository. Only a file that shares its
// name with a folder has another key.
type Tree struct {
	roots    []string
	children map[string][]string
	files    map[string]gitread.File // by path
	labels   map[string]string
}

func (t *Tree) Roots() []string          { return slices.Clone(t.roots) }
func (t *Tree) RootCount() int           { return len(t.roots) }
func (t *Tree) IsFolder(key string) bool { _, ok := t.children[key]; return ok }

// Folder lists the rows in a folder and reports whether the key is one.
func (t *Tree) Folder(key string) ([]string, bool) {
	children, ok := t.children[key]
	return slices.Clone(children), ok
}

func (t *Tree) Folders() iter.Seq[string] {
	return func(yield func(string) bool) {
		for key := range t.children {
			if !yield(key) {
				return
			}
		}
	}
}

func (t *Tree) FolderCount() int { return len(t.children) }
func (t *Tree) FileCount() int   { return len(t.files) }

func (t *Tree) File(path string) (gitread.File, bool) {
	f, ok := t.files[path]
	return copyFile(f), ok
}

func (t *Tree) Label(key string) string { return t.labels[key] }

// Key names the row of a file.
func (t *Tree) Key(path string) string {
	if _, folder := t.children[path]; folder {
		return "/" + path
	}
	return path
}

// Path is the path in the repository of a row.
func Path(key string) string { return strings.TrimPrefix(key, "/") }

// Keys lists all rows, in the order of their names.
func (t *Tree) Keys() []string {
	seen := map[string]bool{}
	for key, children := range t.children {
		seen[key] = true
		for _, child := range children {
			seen[child] = true
		}
	}
	for _, key := range t.roots {
		seen[key] = true
	}
	out := make([]string, 0, len(seen))
	for key := range seen {
		out = append(out, key)
	}
	slices.Sort(out)
	return out
}

// Under lists a folder, and with recursive those in it.
func (t *Tree) Under(root string, recursive bool) []string {
	out := []string{}
	var walk func(string)
	walk = func(key string) {
		children, ok := t.children[key]
		if !ok {
			return
		}
		out = append(out, key)
		if recursive {
			for _, child := range children {
				walk(child)
			}
		}
	}
	walk(root)
	return out
}

// InOrder visits the files from top to bottom, closed folders included.
func (t *Tree) InOrder() iter.Seq[gitread.File] {
	return func(yield func(gitread.File) bool) {
		for f := range t.inOrder() {
			if !yield(copyFile(f)) {
				return
			}
		}
	}
}

func (t *Tree) inOrder() iter.Seq[gitread.File] {
	return func(yield func(gitread.File) bool) {
		var visit func([]string) bool
		visit = func(keys []string) bool {
			for _, key := range keys {
				if children, folder := t.children[key]; folder {
					if !visit(children) {
						return false
					}
				} else if f, ok := t.files[Path(key)]; ok && !yield(f) {
					return false
				}
			}
			return true
		}
		visit(t.roots)
	}
}

func contains(f gitread.File, needle string) bool {
	return needle == "" || strings.Contains(strings.ToLower(f.Path), needle)
}

// listTree arranges a list of files.
func listTree(files []gitread.File, o filelist.Options) *Tree {
	t := &Tree{children: map[string][]string{}, files: map[string]gitread.File{}, labels: map[string]string{}}
	needle := strings.ToLower(o.Filter())
	for _, f := range files {
		if !contains(f, needle) {
			continue
		}
		t.files[f.Path] = f
		// Find every parent before naming rows. Either side of a file that became
		// a folder can come first.
		for i := range len(f.Path) {
			if f.Path[i] == '/' {
				t.children[f.Path[:i]] = []string{}
			}
		}
	}
	if o.Flat() {
		t.children = map[string][]string{}
		for path := range t.files {
			t.roots = append(t.roots, path)
			t.labels[path] = path
		}
		slices.Sort(t.roots)
		t.sort(o)
		return t
	}
	seen := map[string]bool{}
	for _, f := range files {
		if _, listed := t.files[f.Path]; !listed {
			continue
		}
		parent := ""
		for i := 0; i <= len(f.Path); i++ {
			if i < len(f.Path) && f.Path[i] != '/' {
				continue
			}
			key := f.Path[:i]
			if i == len(f.Path) {
				key = t.Key(key)
			}
			if !seen[key] {
				seen[key] = true
				if parent == "" {
					t.roots = append(t.roots, key)
				} else {
					t.children[parent] = append(t.children[parent], key)
				}
			}
			parent = key
		}
	}
	for i, key := range t.roots {
		t.roots[i] = t.compact(key, "")
	}
	t.sort(o)
	return t
}

// compact joins folders that hold nothing but one other folder. The row keeps
// the name of the last one.
func (t *Tree) compact(key, parent string) string {
	for len(t.children[key]) == 1 {
		child := t.children[key][0]
		if _, folder := t.children[child]; !folder {
			break
		}
		key = child
	}
	label := Path(key)
	if parent != "" {
		label = strings.TrimPrefix(label, parent+"/")
	}
	t.labels[key] = label
	for i, child := range t.children[key] {
		t.children[key][i] = t.compact(child, key)
	}
	return key
}

// folderTree arranges the folders that have been read.
func folderTree(d *Directory, o filelist.Options) *Tree {
	t := &Tree{children: map[string][]string{}, files: map[string]gitread.File{}, labels: map[string]string{}}
	needle := strings.ToLower(o.Filter())
	var add func(string) bool
	add = func(folder string) bool {
		entries, loaded := d.folders[folder]
		matched := false
		for _, f := range entries {
			visible := contains(f, needle)
			if f.Mode == folderMode {
				t.children[f.Path] = []string{}
				if add(f.Path) {
					visible = true
				}
				// One that has not been read may hold a match.
				if !d.Loaded(f.Path) {
					visible = true
				}
			}
			if !visible {
				continue
			}
			if folder == "" {
				t.roots = append(t.roots, f.Path)
			} else {
				t.children[folder] = append(t.children[folder], f.Path)
			}
			if f.Mode != folderMode {
				t.files[f.Path] = f
			}
			t.labels[f.Path] = path.Base(f.Path)
			matched = true
		}
		return loaded && matched
	}
	add("")
	t.sort(o)
	return t
}

// fileOrder resolves the declared field once, before sorting any siblings.
// Refuse an unknown or unimplemented choice even if it passed schema decoding.
func fileOrder(value string) (filelist.SortChoice, func(string) string, bool) {
	choice, known := filelist.LookupSort(value)
	switch choice.Field {
	case filelist.FileName:
		return choice, strings.ToLower, true
	}
	return choice, nil, known && value == filelist.SortDefault
}

// sort orders the rows of each folder. Equal keys are told apart by the path.
func (t *Tree) sort(o filelist.Options) {
	by, keyFor, _ := fileOrder(o.Order().Sort)
	folders := o.FoldersFirst()
	if keyFor == nil && !folders {
		return
	}
	type item struct {
		key, name string
		folder    bool
	}
	var buf []item
	order := func(keys []string) {
		if len(keys) < 2 {
			return
		}
		buf = buf[:0]
		for _, key := range keys {
			_, folder := t.children[key]
			entry := item{key: key, folder: folder}
			if keyFor != nil {
				entry.name = keyFor(t.labels[key])
			}
			buf = append(buf, entry)
		}
		slices.SortStableFunc(buf, func(a, b item) int {
			if folders && a.folder != b.folder {
				if a.folder {
					return -1
				}
				return 1
			}
			if keyFor == nil {
				return 0
			}
			n := strings.Compare(a.name, b.name)
			if n == 0 {
				n = strings.Compare(a.key, b.key)
			}
			if by.Descending {
				return -n
			}
			return n
		})
		for i, v := range buf {
			keys[i] = v.key
		}
	}
	order(t.roots)
	for _, children := range t.children {
		order(children)
	}
}
