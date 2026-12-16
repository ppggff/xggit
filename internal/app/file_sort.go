package app

import (
	"iter"
	"slices"
	"strings"

	"xggit/internal/gitread"
)

// Git paths are repository-relative. Only a file sharing its name with a
// directory needs a distinct row key. Keep directory expansion and fileMap
// indexed by the original path, including across layout and filter changes.
func (p *page) fileRowKey(path string) string {
	if _, directory := p.children[path]; directory {
		return "/" + path
	}
	return path
}

func fileRowPath(key string) string { return strings.TrimPrefix(key, "/") }

func fileSortID(sort string) string {
	switch sort {
	case "name", "name-desc":
		return sort
	default:
		return "default"
	}
}

// Sort only the newly projected siblings, never the repository's cached
// change records or directory entries. Equal names have a stable byte tie-break.
func (p *page) sortFileTree() {
	byName := fileSortID(p.fileSort) != "default"
	folders := p.filesFoldersFirst && !p.flatFiles
	if !byName && !folders {
		return
	}
	type item struct {
		path, name string
		folder     bool
	}
	var buf []item
	order := func(paths []string) {
		if len(paths) < 2 {
			return
		}
		buf = buf[:0]
		for _, key := range paths {
			_, folder := p.children[key]
			entry := item{path: key, folder: folder}
			if byName {
				entry.name = strings.ToLower(p.treeLabels[key])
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
			if !byName {
				return 0
			}
			n := strings.Compare(a.name, b.name)
			if n == 0 {
				n = strings.Compare(a.path, b.path)
			}
			if p.fileSort == "name-desc" {
				return -n
			}
			return n
		})
		for i, v := range buf {
			paths[i] = v.path
		}
	}
	order(p.roots)
	for _, children := range p.children {
		order(children)
	}
}

func (p *page) visibleFileCount() int {
	if p.fileMap != nil {
		return len(p.fileMap)
	}
	return len(p.files)
}

// Keep list and next/previous in the same order. Collapsed folders still
// contribute their loaded files, just as they do in the original file list.
func (p *page) orderedFiles() iter.Seq[gitread.File] {
	if p.fileMap == nil {
		return slices.Values(p.files)
	}
	return func(yield func(gitread.File) bool) {
		var visit func([]string) bool
		visit = func(keys []string) bool {
			for _, key := range keys {
				if children, dir := p.children[key]; dir {
					if !visit(children) {
						return false
					}
				} else if f, ok := p.fileMap[fileRowPath(key)]; ok && !yield(f) {
					return false
				}
			}
			return true
		}
		visit(p.roots)
	}
}

func (p *page) adjacentFile(previous bool) (string, string) {
	last := ""
	found := p.currentPath == ""
	for f := range p.orderedFiles() {
		if found && !previous {
			return f.Path, ""
		}
		if f.Path == p.currentPath {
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
	if previous && p.currentPath == "" {
		return last, ""
	}
	if found && last != "" {
		return "", "end_of_list"
	}
	return "", "target_unavailable"
}
