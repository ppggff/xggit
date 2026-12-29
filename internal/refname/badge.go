package refname

import (
	"cmp"
	"path/filepath"
	"slices"
)

// Badge is one name shown beside the commit it points at.
type Badge struct {
	Label, Kind, Target, Path string
	Branch, Upstream, OID     string
	priority                  int
}

func (b Badge) Key() string {
	if b.Kind == "worktree" {
		return "worktree:" + b.Path
	}
	return b.Target
}

func (b Badge) Text() string {
	if b.Upstream != "" {
		return "⇄ " + b.Label
	}
	if b.Kind == "tag" {
		return "tag: " + b.Label
	}
	return b.Label
}

// Head is what the worktree being read has checked out.
type Head struct{ Path, Branch, OID string }

// Badges are the names of one commit, in the order they are shown.
func (x *Index) Badges(head Head, oid string) []Badge {
	var out []Badge
	x.visit(head, func(id string) bool { return id == oid }, func(b Badge) { out = append(out, b) })
	sortBadges(out)
	return out
}

// VisibleBadges are the names of the commits that shown accepts, by commit.
func (x *Index) VisibleBadges(head Head, count int, shown func(oid string) bool) map[string][]Badge {
	if count == 0 {
		return nil
	}
	out := make(map[string][]Badge, min(count, len(x.refs)))
	x.visit(head, shown, func(b Badge) { out[b.OID] = append(out[b.OID], b) })
	for _, badges := range out {
		sortBadges(badges)
	}
	return out
}

func sortBadges(rows []Badge) {
	if len(rows) < 2 {
		return
	}
	slices.SortStableFunc(rows, func(a, b Badge) int {
		if a.priority != b.priority {
			return cmp.Compare(a.priority, b.priority)
		}
		// Parent directories disambiguate the text only. Retain the original
		// stable order of equally named checkouts in both the row and menu.
		if a.Kind == "worktree" && b.Kind == "worktree" {
			return cmp.Compare(filepath.Base(a.Path), filepath.Base(b.Path))
		}
		return cmp.Compare(a.Label, b.Label)
	})
}

func (x *Index) visit(head Head, include func(string) bool, add func(Badge)) {
	branch := "refs/heads/" + head.Branch
	for i, r := range x.refs {
		if !include(r.OID) {
			continue
		}
		// Resolve by name as in the tracking lookup, including duplicate names.
		if x.tracking != nil && r.Kind == "remote" && x.tracking[x.byName[r.Name]] == trackedRemote {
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
		b := Badge{Label: Label(r.Name), Kind: r.Kind, Target: r.Name, priority: priority, OID: r.OID}
		if x.tracking != nil && x.tracking[i] == trackingBranch {
			b.Upstream = r.Upstream
		}
		add(b)
	}
	current, _ := x.Lookup(branch)
	headBadge := func(oid string) Badge {
		badge := Badge{Label: "HEAD", Kind: "worktree", Target: oid, Path: head.Path, Branch: head.Branch, OID: oid}
		if badge.Branch != "" && (current.Kind != "branch" || current.OID != oid) {
			badge.Label += " → " + badge.Branch
		}
		return badge
	}
	hasHead := false
	var names map[string]string
	for _, w := range x.worktrees {
		if !include(w.Head) {
			continue
		}
		if w.Path == head.Path {
			add(headBadge(w.Head))
			hasHead = hasHead || w.Head == head.OID
		} else {
			if names == nil {
				names = WorktreeNames(x.worktrees)
			}
			add(Badge{Label: "WT: " + names[w.Path], Kind: "worktree", Target: w.Head, Path: w.Path, priority: 5, OID: w.Head})
		}
	}
	if !hasHead && head.OID != "" && include(head.OID) {
		add(headBadge(head.OID))
	}
}

// Description identifies the repository reference independently of its row style.
func (b Badge) Description(t func(string) string) string {
	kind := map[string]string{"branch": "本地分支", "remote": "远程分支", "tag": "标签", "worktree": "工作区 HEAD"}[b.Kind]
	text := t(kind) + " · " + b.Target
	switch {
	case b.Upstream != "":
		text += "\n" + t("上游分支") + " · " + b.Upstream
	case b.Path != "":
		text += "\n" + b.Path
		if b.Branch != "" {
			text += "\nHEAD → " + b.Branch
		}
	}
	return text
}
