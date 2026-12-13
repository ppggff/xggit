package app

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"xggit/internal/gitread"
)

// Use suffixes from the full roster, so filtering or sorting never renames a checkout.
func worktreeDisplayNames(trees []gitread.Worktree) map[string]string {
	names := make(map[string]string, len(trees))
	for _, w := range trees {
		names[w.Path] = filepath.Base(w.Path)
	}
	// Extend only the still-colliding suffixes by one path component.
	for {
		counts := make(map[string]int, len(names))
		for _, name := range names {
			counts[name]++
		}
		changed := false
		for path, name := range names {
			if counts[name] < 2 || name == path {
				continue
			}
			prefix, ok := strings.CutSuffix(path, "/"+name)
			if !ok || prefix == "" {
				names[path] = path
			} else {
				names[path] = filepath.Base(prefix) + "/" + name
			}
			changed = true
		}
		if !changed {
			return names
		}
	}
}

type refBadge struct {
	label, kind, target, path string
	priority                  int
	branch                    string
	upstream                  string
	oid                       string
}

func (b refBadge) historyKey() string {
	if b.kind == "worktree" {
		return "worktree:" + b.path
	}
	return b.target
}

// Build once per history frame, rather than scanning every ref for every row.
func commitBadges(s *session) map[string][]refBadge {
	out := map[string][]refBadge{}
	refs := map[string]gitread.Ref{}
	folded := map[string]bool{}
	for _, r := range s.refs {
		refs[r.Name] = r
	}
	for _, r := range s.refs {
		if up, ok := refs[r.Upstream]; r.Kind == "branch" && ok && up.Kind == "remote" && r.OID != "" && up.OID == r.OID {
			folded[up.Name] = true
		}
	}
	for _, r := range s.refs {
		if r.Kind == "remote" && folded[r.Name] {
			continue
		}
		priority := 2
		if r.Kind == "remote" {
			priority = 3
		}
		if r.Kind == "tag" {
			priority = 4
		}
		if r.Name == "refs/heads/"+s.repo.Branch {
			priority = 1
		}
		b := refBadge{label: refLabel(r.Name), kind: r.Kind, target: r.Name, priority: priority, oid: r.OID}
		if r.Kind == "branch" && folded[r.Upstream] && refs[r.Upstream].OID == r.OID {
			b.upstream = r.Upstream
		}
		out[r.OID] = append(out[r.OID], b)
	}
	currentBranch := refs["refs/heads/"+s.repo.Branch]
	headBadge := func(oid string) refBadge {
		badge := refBadge{label: "HEAD", kind: "worktree", target: oid, path: s.repo.Path, branch: s.repo.Branch, oid: oid}
		if badge.branch != "" && (currentBranch.Kind != "branch" || currentBranch.OID != oid) {
			badge.label += " → " + badge.branch
		}
		return badge
	}
	hasHead := false
	names := worktreeDisplayNames(s.worktrees)
	for _, w := range s.worktrees {
		badge := refBadge{label: "WT: " + names[w.Path], kind: "worktree", target: w.Head, path: w.Path, priority: 5, oid: w.Head}
		if w.Path == s.repo.Path {
			badge = headBadge(w.Head)
			hasHead = hasHead || w.Head == s.repo.Head
		}
		out[w.Head] = append(out[w.Head], badge)
	}
	if !hasHead && s.repo.Head != "" {
		out[s.repo.Head] = append(out[s.repo.Head], headBadge(s.repo.Head))
	}
	for id := range out {
		sort.SliceStable(out[id], func(i, j int) bool {
			a, b := out[id][i], out[id][j]
			if a.priority != b.priority {
				return a.priority < b.priority
			}
			return a.label < b.label
		})
	}
	return out
}
func badgeColors(kind string) (ui.Color, ui.Color) {
	switch kind {
	case "tracking":
		return ui.Hex("#234247"), ui.Hex("#b0dde3")
	case "branch":
		return ui.Hex("#273e31"), ui.Hex("#b2d6b9")
	case "remote":
		return ui.Hex("#3c3048"), ui.Hex("#d5bce4")
	case "tag":
		return ui.Hex("#463d28"), ui.Hex("#e0cf9d")
	default:
		return ui.Hex("#293e4c"), ui.Hex("#b7d7ea")
	}
}
func badgeDescription(b refBadge, locale ...string) string {
	kind := map[string]string{"branch": "本地分支", "remote": "远程分支", "tag": "标签", "worktree": "工作区 HEAD"}[b.kind]
	return localeText(locale)(kind) + " · " + b.target + func() string {
		if b.upstream != "" {
			return "\n" + localeText(locale)("上游分支") + " · " + b.upstream
		}
		if b.path != "" {
			detail := "\n" + b.path
			if b.branch != "" {
				detail += "\nHEAD → " + b.branch
			}
			return detail
		}
		return ""
	}()
}
func badgeLabel(b refBadge) string {
	if b.upstream != "" {
		return "⇄ " + b.label
	}
	if b.kind == "tag" {
		return "tag: " + b.label
	}
	return b.label
}

func lightBadgeColors(kind string) (ui.Color, ui.Color) {
	switch kind {
	case "tracking":
		return ui.Hex("#dcecef"), ui.Hex("#134952")
	case "branch":
		return ui.Hex("#e1efdf"), ui.Hex("#003300")
	case "remote":
		return ui.Hex("#e9e2ef"), ui.Hex("#4b2468")
	case "tag":
		return ui.Hex("#f2eac5"), ui.Hex("#4d4500")
	default:
		return ui.Hex("#dce8f2"), ui.Hex("#173a56")
	}
}
