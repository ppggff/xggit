package app

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"xggit/internal/gitread"
	"xggit/internal/historyrow"

	"github.com/egoist/mygo/ui"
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

type trackingRole uint8

// Resolve upstream pairs once per complete reference snapshot. A local
// branch and its remote share a badge only when their tips agree.
const (
	trackingBranch trackingRole = iota + 1
	trackedRemote
)

func (refs *navigationReferences) trackingUpstreams() []trackingRole {
	var tracking []trackingRole
	for i, r := range refs.refs {
		if r.Kind != "branch" || r.OID == "" {
			continue
		}
		j, ok := refs.byName[r.Upstream]
		if !ok || refs.refs[j].Kind != "remote" || refs.refs[j].OID != r.OID {
			continue
		}
		if tracking == nil {
			tracking = make([]trackingRole, len(refs.refs))
		}
		tracking[i], tracking[j] = trackingBranch, trackedRemote
	}
	return tracking
}

func sortCommitBadges(rows []refBadge) {
	if len(rows) < 2 {
		return
	}
	slices.SortStableFunc(rows, func(a, b refBadge) int {
		if a.priority != b.priority {
			return cmp.Compare(a.priority, b.priority)
		}
		// Parent directories disambiguate the text only. Retain the original
		// stable order of equally named checkouts in both the row and menu.
		if a.kind == "worktree" && b.kind == "worktree" {
			return cmp.Compare(filepath.Base(a.path), filepath.Base(b.path))
		}
		return cmp.Compare(a.label, b.label)
	})
}

func visibleCommitBadges(s *session, doc historyrow.Document) map[string][]refBadge {
	if doc.Count() == 0 {
		return nil
	}
	out := make(map[string][]refBadge, min(doc.Count(), len(s.refs)))
	visitCommitBadges(s, func(id string) bool {
		_, ok := doc.Index(id)
		return ok
	}, func(b refBadge) { out[b.oid] = append(out[b.oid], b) })
	for _, badges := range out {
		sortCommitBadges(badges)
	}
	return out
}

func commitRowBadges(s *session, oid string) []refBadge {
	var out []refBadge
	visitCommitBadges(s, func(id string) bool { return id == oid }, func(b refBadge) { out = append(out, b) })
	sortCommitBadges(out)
	return out
}

func visitCommitBadges(s *session, include func(string) bool, add func(refBadge)) {
	source := s.referenceLookup()
	tracking := source.tracking
	branch := "refs/heads/" + s.repo.Branch
	for i, r := range source.refs {
		if !include(r.OID) {
			continue
		}
		// Resolve by name as in the tracking lookup, including duplicate names.
		if tracking != nil && r.Kind == "remote" && tracking[source.byName[r.Name]] == trackedRemote {
			continue
		}
		priority := 2
		switch {
		case r.Name == branch:
			priority = 1
		case r.Kind == "remote":
			priority = 3
		case r.Kind == "tag":
			priority = 4
		}
		b := refBadge{label: refLabel(r.Name), kind: r.Kind, target: r.Name, priority: priority, oid: r.OID}
		if tracking != nil && tracking[i] == trackingBranch {
			b.upstream = r.Upstream
		}
		add(b)
	}
	var currentBranch gitread.Ref
	if i, ok := source.byName[branch]; ok {
		currentBranch = source.refs[i]
	}
	headBadge := func(oid string) refBadge {
		badge := refBadge{label: "HEAD", kind: "worktree", target: oid, path: s.repo.Path, branch: s.repo.Branch, oid: oid}
		if badge.branch != "" && (currentBranch.Kind != "branch" || currentBranch.OID != oid) {
			badge.label += " → " + badge.branch
		}
		return badge
	}
	hasHead := false
	var names map[string]string
	for _, w := range source.worktrees {
		if !include(w.Head) {
			continue
		}
		if w.Path == s.repo.Path {
			add(headBadge(w.Head))
			hasHead = hasHead || w.Head == s.repo.Head
		} else {
			if names == nil {
				names = worktreeDisplayNames(source.worktrees)
			}
			add(refBadge{label: "WT: " + names[w.Path], kind: "worktree", target: w.Head, path: w.Path, priority: 5, oid: w.Head})
		}
	}
	if !hasHead && s.repo.Head != "" && include(s.repo.Head) {
		add(headBadge(s.repo.Head))
	}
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

func referenceHasHistory(s *session, name string) bool {
	for _, r := range s.refs {
		if r.Name == name {
			return r.IsCommit()
		}
	}
	return true
}
