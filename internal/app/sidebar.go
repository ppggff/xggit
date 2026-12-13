package app

import (
	"strings"
)

// Only directories need a lookup table. A leaf borrows the input row
// until this detached tree has been flattened into the projection.
type sideEntry struct {
	name string
	row  *sideRow
	dir  *sideDirectory
}
type sideDirectory struct {
	path, key string
	closed    bool
	entries   []sideEntry
	byName    map[string]int
}

// Return the number of new visible entries, so output capacity does not
// grow with the hidden contents of a closed directory.
func (dir *sideDirectory) add(s *session, group, name string, leaf *sideRow) int {
	added := 0
	for rest := name; ; {
		part, tail, more := strings.Cut(rest, "/")
		index, ok := dir.byName[part]
		if !ok {
			if dir.byName == nil {
				dir.byName = make(map[string]int)
			}
			added++
			index = len(dir.entries)
			dir.byName[part] = index
			dir.entries = append(dir.entries, sideEntry{name: part})
		}
		entry := &dir.entries[index]
		if !more {
			entry.row = leaf
			return added
		}
		if entry.dir == nil {
			path := name[:len(name)-len(tail)-1]
			key := "dir:" + group + ":" + path
			entry.dir = &sideDirectory{path: path, key: key, closed: sidebarClosed(s, key)}
		}
		if entry.dir.closed || entry.row != nil {
			return added
		}
		dir = entry.dir
		rest = tail
	}
}

func sidebarSortRecent(value string) bool   { return strings.HasSuffix(value, "最近提交") }
func sidebarFoldersFirst(value string) bool { return strings.HasPrefix(value, "文件夹优先") }

func sidebarRefLabel(p *page, target, name string) string {
	if p.hidden[target] {
		return "隐藏 · " + name
	}
	if p.included[target] {
		return "✓ " + name
	}
	return name
}

func (dir *sideDirectory) appendRows(out []sideRow, s *session, group string, depth int, foldersFirst bool) []sideRow {
	folder := func(child sideEntry) {
		path := child.dir.path
		key := child.dir.key
		arrow := "▾ "
		closed := child.dir.closed
		if closed {
			arrow = "▸ "
		}
		out = append(out, sideRow{Label: arrow + child.name, Target: key, Kind: "directory", Folder: true, Depth: depth, Group: group, Path: path})
		if !closed {
			out = child.dir.appendRows(out, s, group, depth+1, foldersFirst)
		}
	}
	// Stable partition without sorting or invalidating the directory index.
	if foldersFirst {
		for _, child := range dir.entries {
			if child.row == nil {
				folder(child)
			}
		}
	}
	for _, child := range dir.entries {
		if child.row == nil {
			if !foldersFirst {
				folder(child)
			}
			continue
		}
		leaf := *child.row
		leaf.Depth = depth
		leaf.Group = group
		leaf.Label = sidebarRefLabel(s.current(), leaf.Target, child.name)
		out = append(out, leaf)
	}
	return out
}

// A strictly increasing flat group has no folders or duplicate names.
// Its leaves already have final labels from buildSidebarRows.
func directBranchRows(rows []sideRow, prefix string) bool {
	var previous string
	for i, row := range rows {
		name := strings.TrimPrefix(refLabel(row.Target), prefix)
		if strings.Contains(name, "/") || (i > 0 && previous >= name) {
			return false
		}
		previous = name
	}
	return true
}

// buildSidebarRows owns this scratch slice. Simple groups keep their
// original slots. For nested groups count the visible rows first, so the
// completed projection retains one array sized for the displayed tree.
func treeSideRows(rows []sideRow, s *session) []sideRow {
	if len(rows) == 0 {
		return nil
	}
	type branchGroup struct {
		start, end int
		root       sideDirectory
	}
	var groups []branchGroup
	size := len(rows)
	for i := 0; i < len(rows); {
		r := rows[i]
		if !r.Header {
			if r.Kind != "working" {
				rows[i].Depth = 1
			}
			i++
			continue
		}
		i++
		end := i
		for end < len(rows) && !rows[end].Header {
			end++
		}
		remoteName, remote := strings.CutPrefix(r.Target, "REMOTE / ")
		prefix := ""
		if remote {
			prefix = remoteName + "/"
		}
		if (r.Target != "BRANCHES" && !remote) || directBranchRows(rows[i:end], prefix) {
			for j := i; j < end; j++ {
				rows[j].Depth = 1
				rows[j].Group = r.Target
			}
		} else {
			g := branchGroup{start: i, end: end}
			size -= end - i
			for j := i; j < end; j++ {
				name := strings.TrimPrefix(refLabel(rows[j].Target), prefix)
				size += g.root.add(s, r.Target, name, &rows[j])
			}
			groups = append(groups, g)
		}
		i = end
	}
	if len(groups) == 0 {
		return rows
	}
	out := make([]sideRow, 0, size)
	start := 0
	for _, g := range groups {
		out = append(out, rows[start:g.start]...)
		group := rows[g.start-1].Target
		out = g.root.appendRows(out, s, group, 1, groupOrder(s, group).FoldersFirst)
		start = g.end
	}
	return append(out, rows[start:]...)
}

func isReference(r sideRow) bool { return r.Kind == "branch" || r.Kind == "remote" || r.Kind == "tag" }
func (a *App) isStarred(s *session, r sideRow) bool {
	for _, b := range a.prefs.Stars[s.repo.Identity()] {
		if b.Kind == r.Kind && b.Target == r.Target && b.Path == r.Path {
			return true
		}
	}
	return false
}
func referenceKind(name string, locale ...string) string {
	t := localeText(locale)

	if strings.HasPrefix(name, "refs/tags/") {
		return t("标签")
	}
	if strings.HasPrefix(name, "refs/remotes/") {
		return t("远程分支")
	}
	return t("分支")
}
