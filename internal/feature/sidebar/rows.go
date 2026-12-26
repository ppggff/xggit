package sidebar

import (
	"fmt"
	"slices"
	"strings"
	"xggit/internal/bookmark"
	"xggit/internal/gitread"
	"xggit/internal/refname"
)

type Row struct {
	Label, Target, Kind, Path string
	Group                     string
	Header                    bool
	Folder                    bool
	Depth                     int
}

// Source contains the repository values borrowed while producing one
// list. Rows and reference sorting do not write to their source collections.
type Source struct {
	State               State
	Membership          Membership
	Dynamic, Working    bool
	Path, ReferenceMode string
	Included, Hidden    map[string]bool
	Stars, Recent       []bookmark.Bookmark
	Worktrees           []gitread.Worktree
	Stashes             []gitread.Ref
	Modules             []gitread.File
	HashLength          int
}

func (in Source) Rows(order RefOrder) ([]Row, State) {
	var refs refname.Refs
	if order.Present() {
		refs = order.sorted
	}
	in.State = in.State.WithDefaults()
	// Count matching children of a closed group without building rows for
	// them. Empty groups still install the same detached collapse defaults.
	var rows []Row
	heading, count := -1, 0
	closed := false
	var unseen []string // remotes without a recorded state start closed
	finish := func() {
		if heading < 0 {
			return
		}
		if count == 0 {
			rows = rows[:heading]
			return
		}
		arrow := "▾ "
		if closed {
			arrow = "▸ "
		}
		h := &rows[heading]
		h.Label = fmt.Sprintf("%s%s  %d", arrow, h.Target, count)
	}
	header := func(group string) {
		finish()
		heading, count, closed = len(rows), 0, in.State.Closed(group)
		if strings.HasPrefix(group, "REMOTE / ") && !in.State.Recorded(group) {
			unseen = append(unseen, group)
			closed = closed || in.State.Filter() == ""
		}
		rows = append(rows, Row{Target: group, Header: true})
	}
	filter := strings.ToLower(in.State.Filter())
	add := func(label, kind, target, path string) bool {
		if !in.Allows(kind, target) || filter != "" && !strings.Contains(strings.ToLower(label), filter) {
			return false
		}
		count++
		if !closed {
			rows = append(rows, Row{Label: label, Kind: kind, Target: target, Path: path})
		}
		return true
	}
	if in.Working {
		add("未提交的改动", "working", "", "")
	}
	header("收藏")
	for _, b := range in.Bookmarks("收藏") {
		add("★ "+b.Label, b.Kind, b.Target, b.Path)
	}
	header("最近")
	for _, b := range in.Bookmarks("最近") {
		if add(b.Label, b.Kind, b.Target, b.Path) && count == 8 {
			break
		}
	}
	header("WORKTREES")
	names := refname.WorktreeNames(in.Worktrees)
	for _, w := range in.SortedWorktrees() {
		prefix := ""
		if w.Path == in.Path {
			prefix = "HEAD · "
		}
		label := names[w.Path]
		if branch := refname.Label(w.Branch); branch != "" {
			label += " · " + branch
		}
		add(prefix+label, "worktree", w.Head, w.Path)
	}

	// Sorted refs are contiguous by branch, remote name and tag group.
	// Count a whole closed unfiltered group without allocating its leaves.
	all := filter == "" && in.State.Scope() == "全部"
	for refs.Len() > 0 {
		first := refs.At(0)
		group := refname.Group(first)
		if group == "" {
			refs = refs.Slice(1, refs.Len())
			continue
		}
		header(group)
		remote, remotePrefix := "", ""
		if first.Kind == "remote" {
			remote = strings.TrimPrefix(group, "REMOTE / ")
			remotePrefix = remote + "/"
		}
		end := 1
		for end < refs.Len() && refs.At(end).Kind == first.Kind {
			if first.Kind == "remote" {
				name, _, _ := strings.Cut(strings.TrimPrefix(refs.At(end).Name, "refs/remotes/"), "/")
				if name != remote {
					break
				}
			}
			end++
		}
		items := refs.Slice(0, end)
		refs = refs.Slice(end, refs.Len())
		if all {
			if closed {
				count = items.Len()
				continue
			}
			// In this mode every item is visible. Include room for the next heading.
			rows = slices.Grow(rows, items.Len()+1)
		}
		for i := range items.Len() {
			r := items.At(i)
			if closed && filter == "" {
				add("", r.Kind, r.Name, "")
				continue
			}
			label := strings.TrimPrefix(refname.Label(r.Name), remotePrefix)
			add(in.RefLabel(r.Name, label), r.Kind, r.Name, "")
		}
	}
	header("STASHES")
	for _, st := range in.Stashes {
		add(st.Name, "stash", st.OID, "")
	}
	header("SUBMODULES · 工作区 HEAD")
	for _, f := range in.SortedModules() {
		add(f.Path+" @ "+f.OID[:min(len(f.OID), in.HashLength)], "submodule", f.OID, f.Path)
	}
	finish()
	in.State = in.State.WithGroups(unseen)
	return treeSideRows(rows, in), in.State
}

// Only directories need a lookup table. A leaf borrows the input row
// until this detached tree has been flattened into the projection.
type sideEntry struct {
	name string
	row  *Row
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
func (dir *sideDirectory) add(in Source, group, name string, leaf *Row) int {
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
			entry.dir = &sideDirectory{path: path, key: key, closed: in.State.Closed(key)}
		}
		if entry.dir.closed || entry.row != nil {
			return added
		}
		dir = entry.dir
		rest = tail
	}
}

func (in Source) RefLabel(target, name string) string {
	if in.Hidden[target] {
		return "隐藏 · " + name
	}
	if in.Included[target] {
		return "✓ " + name
	}
	return name
}

func (dir *sideDirectory) appendRows(out []Row, in Source, group string, depth int, foldersFirst bool) []Row {
	folder := func(child sideEntry) {
		path := child.dir.path
		key := child.dir.key
		arrow := "▾ "
		closed := child.dir.closed
		if closed {
			arrow = "▸ "
		}
		out = append(out, Row{Label: arrow + child.name, Target: key, Kind: "directory", Folder: true, Depth: depth, Group: group, Path: path})
		if !closed {
			out = child.dir.appendRows(out, in, group, depth+1, foldersFirst)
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
		leaf.Label = in.RefLabel(leaf.Target, child.name)
		out = append(out, leaf)
	}
	return out
}

// A strictly increasing flat group has no folders or duplicate names.
// Its leaves already have final labels from Rows.
func directBranchRows(rows []Row, prefix string) bool {
	var previous string
	for i, row := range rows {
		name := strings.TrimPrefix(refname.Label(row.Target), prefix)
		if strings.Contains(name, "/") || (i > 0 && previous >= name) {
			return false
		}
		previous = name
	}
	return true
}

// Rows owns this scratch slice. Simple groups keep their
// original slots. For nested groups count the visible rows first, so the
// completed projection retains one array sized for the displayed tree.
func treeSideRows(rows []Row, in Source) []Row {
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
				name := strings.TrimPrefix(refname.Label(rows[j].Target), prefix)
				size += g.root.add(in, r.Target, name, &rows[j])
			}
			groups = append(groups, g)
		}
		i = end
	}
	if len(groups) == 0 {
		return rows
	}
	out := make([]Row, 0, size)
	start := 0
	for _, g := range groups {
		out = append(out, rows[start:g.start]...)
		group := rows[g.start-1].Target
		out = g.root.appendRows(out, in, group, 1, in.State.Group(group).FoldersFirst)
		start = g.end
	}
	return append(out, rows[start:]...)
}
