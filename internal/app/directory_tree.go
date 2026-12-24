package app

import (
	"path"
	"sort"
	"strings"

	"xggit/internal/gitread"
)

// Models are immutable after publication so the previous detail snapshot can
// keep rendering while a new directory request is in flight.
type directoryTree struct {
	key             string
	comparison      gitread.Comparison
	changes         map[string]gitread.File
	statisticsError string
	dirs            map[string][]gitread.File
	failed          map[string]string
	full            []gitread.File
	fullLoaded      bool
}

func treeKey(p *page) string {
	if t, live := p.ReadingTarget.HeadScopedTarget(); live {
		return p.repo.Path + "\x00" + t.Comparison.New
	}
	return p.repo.Path + "\x00" + p.Comparison.New
}
func newDirectoryTree(key string) *directoryTree {
	return &directoryTree{key: key, dirs: map[string][]gitread.File{}, failed: map[string]string{}}
}
func (t *directoryTree) copy() *directoryTree {
	n := *t
	n.dirs = map[string][]gitread.File{}
	n.failed = map[string]string{}
	for k, v := range t.dirs {
		n.dirs[k] = v
	}
	for k, v := range t.failed {
		n.failed[k] = v
	}
	return &n
}
func (p *page) publishDirectory(t *directoryTree) {
	p.directory = t
	if p.directoryCache == nil {
		p.directoryCache = map[string]*directoryTree{}
	}
	if _, ok := p.directoryCache[t.key]; !ok {
		p.directoryOrder = append(p.directoryOrder, t.key)
		if len(p.directoryOrder) > 4 {
			delete(p.directoryCache, p.directoryOrder[0])
			p.directoryOrder = p.directoryOrder[1:]
		}
	}
	p.directoryCache[t.key] = t
	p.files = nil
	if p.fileOptions.Whole() && t.fullLoaded {
		p.files = t.full
	} else {
		keys := make([]string, 0, len(t.dirs))
		for k := range t.dirs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			for _, f := range t.dirs[k] {
				if f.Mode != "040000" {
					p.files = append(p.files, f)
				}
			}
		}
	}
	p.buildTree()
}
func (p *page) buildDirectoryTree() {
	p.roots = nil
	p.children = map[string][]string{}
	p.fileMap = map[string]gitread.File{}
	p.treeLabels = map[string]string{}
	needle := strings.ToLower(p.fileOptions.Filter())
	var add func(string) bool
	add = func(dir string) bool {
		entries, loaded := p.directory.dirs[dir]
		matched := false
		for _, f := range entries {
			directory := f.Mode == "040000"
			visible := needle == "" || strings.Contains(strings.ToLower(f.Path), needle)
			if directory {
				p.children[f.Path] = []string{}
				if add(f.Path) {
					visible = true
				}
				// Keep unqueried directories accessible during a local filter.
				if _, known := p.directory.dirs[f.Path]; !known {
					visible = true
				}
			}
			if !visible {
				continue
			}
			if dir == "" {
				p.roots = append(p.roots, f.Path)
			} else {
				p.children[dir] = append(p.children[dir], f.Path)
			}
			if !directory {
				p.fileMap[f.Path] = f
			}
			p.treeLabels[f.Path] = path.Base(f.Path)
			matched = true
		}
		return loaded && matched
	}
	add("")
}
func directoryExpanded(p *page, dir string) bool {
	if !p.openDirs.Has(dir) {
		return false
	}
	for parent := path.Dir(dir); parent != "." && parent != ""; parent = path.Dir(parent) {
		if !p.openDirs.Has(parent) {
			return false
		}
	}
	return true
}

func indexFullDirectories(model *directoryTree) {
	entries := map[string][]gitread.File{"": {}}
	seen := map[string]bool{}
	for _, file := range model.full {
		parts := strings.Split(file.Path, "/")
		parent := ""
		for i := 0; i < len(parts)-1; i++ {
			dir := strings.Join(parts[:i+1], "/")
			if !seen[dir] {
				entries[parent] = append(entries[parent], gitread.File{Path: dir, Mode: "040000"})
				seen[dir] = true
			}
			if _, ok := entries[dir]; !ok {
				entries[dir] = []gitread.File{}
			}
			parent = dir
		}
		entries[parent] = append(entries[parent], file)
	}
	for dir, files := range entries {
		if _, loaded := model.dirs[dir]; loaded {
			continue
		}
		sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
		model.dirs[dir] = files
	}
}
