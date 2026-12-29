package navigator

import (
	"strings"
	"xggit/internal/gitread"
)

type SubtitleSource[O, P comparable] struct {
	Repository  func(O) string
	Worktrees   func(O) []gitread.Worktree
	Refs        func(O) []gitread.Ref
	Visibility  func(O, string) (hidden, limited, included bool)
	Page        func(P) (path, applied, revision, commit string)
	Short, Text func(string) string
}

// Search and tooltip keep the complete detail. The visible subtitle only
// carries what distinguishes this target in the current context.
func (v Candidate[O, P]) Subtitle(context O, source SubtitleSource[O, P]) string {
	var noOwner O
	var noPage P
	var parts []string
	if v.Owner != noOwner && v.Owner != context && v.Kind != "repo" && v.Kind != "worktree" {
		parts = append(parts, source.Repository(v.Owner))
	}
	switch v.Kind {
	case "repo", "version-files":
		parts = append(parts, v.Target)
	case "worktree":
		if v.Owner != noOwner {
			for _, w := range source.Worktrees(v.Owner) {
				if w.Path == v.Target {
					parts = append(parts, w.Branch+" @ "+source.Short(w.Head))
					break
				}
			}
		}
		parts = append(parts, v.Target)
	case "commit":
		// Loaded commits include author metadata; recent/bookmarked commits may not.
		prefix := ""
		if v.Owner != noOwner {
			prefix = source.Repository(v.Owner) + " · " + v.Target + " · "
		}
		if prefix != "" && strings.HasPrefix(v.Detail, prefix) {
			parts = append(parts, strings.TrimSpace(strings.TrimPrefix(v.Detail, prefix)))
		}
	case "branch", "remote", "tag":
		if v.Owner != noOwner {
			for _, r := range source.Refs(v.Owner) {
				if r.Name == v.Target {
					parts = append(parts, source.Short(r.OID))
					break
				}
			}
			hidden, limited, included := source.Visibility(v.Owner, v.Target)
			if hidden {
				parts = append(parts, source.Text("已隐藏"))
			} else if limited && !included {
				parts = append(parts, source.Text("范围外"))
			}
		}
	case "page":
		if v.Page != noPage {
			path, applied, rev, commit := source.Page(v.Page)
			if path == "" {
				path = applied
			}

			if rev == "" {
				rev = commit
			}
			if path != "" {
				parts = append(parts, path)
			}
			if rev != "" && !strings.Contains(v.Title, source.Short(rev)) {
				parts = append(parts, source.Short(rev))
			}
		}
	case "file", "blame":
		parts = append(parts, v.Path, source.Short(v.Target))
	}
	if v.Disabled != "" {
		parts = append([]string{v.Disabled}, parts...)
	}
	var nonempty []string
	for _, p := range parts {
		if p != "" {
			nonempty = append(nonempty, p)
		}
	}
	return strings.Join(nonempty, " · ")
}
