package sidebar

import (
	"path/filepath"
	"strings"
	"unicode/utf8"

	"xggit/internal/pathlabel"
	"xggit/internal/refname"
)

func sideGroupLabel(label string) string {
	for _, pair := range [][2]string{{"WORKTREES", "工作区"}, {"BRANCHES", "本地分支"}, {"REMOTE / ", "远程 / "}, {"TAGS", "标签"}, {"STASHES", "暂存栈"}, {"SUBMODULES · 工作区 HEAD", "子模块 · 工作区 HEAD"}} {
		label = strings.ReplaceAll(label, pair[0], pair[1])
	}
	return label
}

func (r Row) Icon() string {
	if r.Folder {
		return "folder"
	}
	if !r.Header {
		if r.Kind == "submodule" {
			return "worktree"
		}
		return r.Kind
	}
	switch {
	case r.Target == "BRANCHES":
		return "branch"
	case strings.HasPrefix(r.Target, "REMOTE"):
		return "remote"
	case r.Target == "TAGS":
		return "tag"
	case r.Target == "WORKTREES":
		return "worktree"
	case r.Target == "收藏":
		return "star"
	case r.Target == "最近":
		return "recent"
	case r.Target == "STASHES":
		return "stash"
	default:
		return "folder"
	}
}
func (r Row) DisplayLabel(t func(string) string) string {
	label := r.Label
	if r.Header || r.Folder {
		label = strings.TrimPrefix(strings.TrimPrefix(label, "▾ "), "▸ ")
		label = sideGroupLabel(label)
		if r.Header {
			for _, key := range []string{"子模块 · 工作区 HEAD", "工作区", "本地分支", "远程 / ", "标签", "暂存栈", "收藏", "最近"} {
				if strings.HasPrefix(label, key) {
					return t(key) + strings.TrimPrefix(label, key)
				}
			}
		}
		return label
	}
	for _, prefix := range []string{"✓ ", "隐藏 · ", "HEAD · ", "★ "} {
		label = strings.TrimPrefix(label, prefix)
	}
	if r.Kind == "working" {
		return t(label)
	}
	return label
}

// Keep state independent from the range check and outside the label columns.
func (r Row) Marker(path, branch string) string {
	if r.Kind == "worktree" && r.Path != "" && path != "" && filepath.Clean(r.Path) == filepath.Clean(path) {
		return "当前"
	}
	if r.Kind == "branch" && branch != "" && r.Target == "refs/heads/"+branch {
		return "HEAD"
	}
	return ""
}

func branchPrefixRunes(a, b string, limit int) int {
	count := 0
	for _, r := range a {
		if count == limit || b == "" {
			break
		}
		next, width := utf8.DecodeRuneInString(b)
		if r != next {
			break
		}
		b = b[width:]
		count++
	}
	return count
}

// Compute display anchors once per set of filtered rows. Equal suffixes can
// consume most of a narrow sidebar, hiding the only meaningful difference.
func BranchLabelFocus(rows []Row, filter string) map[int]int {
	type group struct{ kind, parent, tail string }
	type prefix struct {
		first  string
		common int
		count  int
	}
	groups := make(map[group]prefix)
	result := map[int]int{}
	needle := strings.ToLower(strings.TrimSpace(filter))
	groupFor := func(row Row) group {
		_, tail := pathlabel.Split(row.Label)
		return group{row.Kind, filepath.Dir(row.Target), tail}
	}
	for i, row := range rows {
		if !refname.IsReference(row.Kind) || row.Folder || row.Header {
			continue
		}
		if needle != "" {
			lower := strings.ToLower(row.Label)
			if at := strings.Index(lower, needle); at >= 0 {
				result[i] = utf8.RuneCountInString(lower[:at]) + 1
				continue
			}
		}
		if len(row.Label) <= 18 {
			continue
		}
		g := groupFor(row)
		if g.tail == "" {
			continue
		}
		p := groups[g]
		if p.count == 0 {
			p.first = row.Label
			p.common = utf8.RuneCountInString(row.Label)
		} else {
			p.common = branchPrefixRunes(p.first, row.Label, p.common)
		}
		p.count++
		groups[g] = p
	}
	if len(groups) != 0 {
		for i, row := range rows {
			if !refname.IsReference(row.Kind) || row.Folder || row.Header || result[i] > 0 || len(row.Label) <= 18 {
				continue
			}
			p := groups[groupFor(row)]
			if p.count > 1 && p.common < utf8.RuneCountInString(row.Label) {
				result[i] = p.common + 1
			}
		}
	}
	return result
}
