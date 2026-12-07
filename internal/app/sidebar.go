package app

import (
	"sort"
	"strings"
)

type sideNode struct {
	name, path string
	row        *sideRow
	children   []*sideNode
	byName     map[string]*sideNode
}

func sidebarSortRecent(value string) bool   { return strings.HasSuffix(value, "最近提交") }
func sidebarFoldersFirst(value string) bool { return strings.HasPrefix(value, "文件夹优先") }

func treeSideRows(rows []sideRow, s *session) []sideRow {
	var out []sideRow
	for i := 0; i < len(rows); {
		r := rows[i]
		if !r.Header {
			r.Depth = 1
			if r.Kind == "working" {
				r.Depth = 0
			}
			out = append(out, r)
			i++
			continue
		}
		out = append(out, r)
		i++
		end := i
		for end < len(rows) && !rows[end].Header {
			end++
		}
		if r.Target != "BRANCHES" && !strings.HasPrefix(r.Target, "REMOTE / ") {
			for _, leaf := range rows[i:end] {
				leaf.Depth = 1
				leaf.Group = r.Target
				out = append(out, leaf)
			}
			i = end
			continue
		}
		root := &sideNode{byName: map[string]*sideNode{}}
		for _, leaf := range rows[i:end] {
			name := refLabel(leaf.Target)
			if strings.HasPrefix(r.Target, "REMOTE / ") {
				name = strings.TrimPrefix(name, strings.TrimPrefix(r.Target, "REMOTE / ")+"/")
			}
			n := root
			var parts []string
			for _, part := range strings.Split(name, "/") {
				parts = append(parts, part)
				child := n.byName[part]
				if child == nil {
					child = &sideNode{name: part, path: strings.Join(parts, "/"), byName: map[string]*sideNode{}}
					n.byName[part] = child
					n.children = append(n.children, child)
				}
				n = child
			}
			copy := leaf
			n.row = &copy
		}
		var emit func(*sideNode, int)
		emit = func(n *sideNode, depth int) {
			if groupOrder(s, r.Target).FoldersFirst {
				sort.SliceStable(n.children, func(i, j int) bool {
					return n.children[i].row == nil && n.children[j].row != nil
				})
			}
			for _, child := range n.children {
				if child.row != nil {
					leaf := *child.row
					leaf.Depth = depth
					leaf.Group = r.Target
					leaf.Label = child.name
					if s.current().hidden[leaf.Target] {
						leaf.Label = "隐藏 · " + leaf.Label
					} else if s.current().included[leaf.Target] {
						leaf.Label = "✓ " + leaf.Label
					}
					out = append(out, leaf)
				} else {
					key := "dir:" + r.Target + ":" + child.path
					arrow := "▾ "
					closed := sidebarClosed(s, key)
					if closed {
						arrow = "▸ "
					}
					out = append(out, sideRow{Label: arrow + child.name, Target: key, Kind: "directory", Folder: true, Depth: depth, Group: r.Target, Path: child.path})
					if !closed {
						emit(child, depth+1)
					}
				}
			}
		}
		emit(root, 1)
		i = end
	}
	return out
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
