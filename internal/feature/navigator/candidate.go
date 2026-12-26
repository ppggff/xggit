// Package navigator owns the quick navigation panel and repository trails.
// A host supplies detached metadata and opaque identities for live targets.
package navigator

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

type Candidate[O, P comparable] struct {
	ID, Kind, Title, Detail, Target, Path, Command string
	Common, Worktree, SourceID                     string
	Owner                                          O
	Page                                           P
	Star, Recent, Current, Default                 bool
	Rank                                           int
	Disabled                                       string
	Keywords                                       string
	RecentID                                       string
}
type Match[O, P comparable] struct {
	Item      Candidate[O, P]
	Score     int
	Highlight []int
}

var navCategories = []string{"全部", "仓库", "工作区", "本地分支", "远程分支", "标签", "提交", "页面", "收藏", "最近", "命令"}
var navKinds = map[string]string{"repo": "仓库", "worktree": "工作区", "branch": "本地分支", "remote": "远程分支", "tag": "标签", "commit": "提交", "page": "页面", "command": "命令", "file": "文件历史", "blame": "Blame", "version-files": "版本文件"}

func ID(parts ...string) string { b, _ := json.Marshal(parts); return string(b) }

var navigatorCategories = []string{"all", "repositories", "worktrees", "branches", "remotes", "tags", "commits", "pages", "favorites", "recent", "commands"}

func CategoryID(label string) string {
	if i := slices.Index(navCategories, label); i >= 0 {
		return navigatorCategories[i]
	}
	return "all"
}

// Typed hashes allow uppercase and abbreviations. Only user input
// trims surrounding space. Stored targets must match byte for byte.
var navigatorHexDigit = [256]bool{
	'0': true, '1': true, '2': true, '3': true, '4': true, '5': true, '6': true, '7': true, '8': true, '9': true,
	'A': true, 'B': true, 'C': true, 'D': true, 'E': true, 'F': true,
	'a': true, 'b': true, 'c': true, 'd': true, 'e': true, 'f': true,
}

func IsHash(q string) bool {
	if len(q) < 7 || len(q) > 64 {
		return false
	}
	for i := range len(q) {
		if !navigatorHexDigit[q[i]] {
			return false
		}
	}
	return true
}

func Hash(query string) string {
	q := strings.TrimSpace(query)
	if IsHash(q) {
		return q
	}
	return ""
}

func Icon(kind string) string {
	switch kind {
	case "repo":
		return "folder"
	case "worktree", "page":
		return "worktree"
	case "command":
		return "run"
	case "blame", "file", "version-files":
		return "file"
	default:
		return kind
	}
}

func ShowsKind(category, query string) bool {
	if strings.HasPrefix(strings.TrimSpace(query), ">") {
		return false
	}
	return category == "" || category == "全部" || category == "收藏" || category == "最近"
}

func KindLabel(kind string) string { return navKinds[kind] }
func Kinds() map[string]string     { return maps.Clone(navKinds) }
func Categories() []string         { return slices.Clone(navCategories) }
func CategoryIDs() []string        { return slices.Clone(navigatorCategories) }

// Context supplies identity and display facts. Owner and Page are opaque keys
// that only the host can use to find or activate a live target.
type Context[O comparable] struct {
	Owner            O
	Common, Worktree string
	Unavailable      bool
}

func (c Context[O]) present() bool { var empty O; return c.Owner != empty }

func (v Candidate[O, P]) Key(pageWorktree, pageID string) string {
	var owner O
	var page P
	switch {
	case v.RecentID != "":
		return ID("recent-page", v.RecentID)
	case v.Page != page:
		return ID("page", v.Common, pageWorktree, pageID)
	case v.Kind == "repo":
		if v.Owner != owner {
			return ID("repo", v.Common)
		}
		return ID("repo", v.Target)
	default:
		return ID(v.Common, v.Worktree, v.Kind, v.Target, v.Path, v.Command)
	}
}
