package app

import "strings"

func navIcon(kind string) string {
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

// Search and tooltip retain the complete detail. Visible subtitles only carry
// information needed to distinguish this target in the current context.
func (a *App) navigatorSubtitle(v navCandidate, context *session) string {
	var parts []string
	if v.Owner != nil && v.Owner != context && v.Kind != "repo" && v.Kind != "worktree" {
		parts = append(parts, repoName(v.Owner)+" · "+v.Owner.repo.Path)
	}
	switch v.Kind {
	case "repo", "version-files":
		parts = append(parts, v.Target)
	case "worktree":
		if v.Owner != nil {
			for _, w := range v.Owner.worktrees {
				if w.Path == v.Target {
					parts = append(parts, w.Branch+" @ "+a.short(w.Head))
					break
				}
			}
		}
		parts = append(parts, v.Target)
	case "commit":
		// Loaded commits include author metadata; recent/bookmarked commits may not.
		prefix := ""
		if v.Owner != nil {
			prefix = repoName(v.Owner) + " · " + v.Owner.repo.Path + " · " + v.Target + " · "
		}
		if prefix != "" && strings.HasPrefix(v.Detail, prefix) {
			parts = append(parts, strings.TrimSpace(strings.TrimPrefix(v.Detail, prefix)))
		}
	case "branch", "remote", "tag":
		if v.Owner != nil {
			for _, r := range v.Owner.refs {
				if r.Name == v.Target {
					parts = append(parts, a.short(r.OID))
					break
				}
			}
			if v.Owner.current().timeline.Excludes(v.Target) {
				parts = append(parts, a.tr("已隐藏"))
			} else if v.Owner.current().timeline.IncludedCount() > 0 && !v.Owner.current().timeline.Includes(v.Target) {
				parts = append(parts, a.tr("范围外"))
			}
		}
	case "page":
		if v.Page != nil {
			p := v.Page
			path := p.currentPath
			if path == "" {
				path = p.timeline.Criteria().Path
			}
			rev := p.sourceRev
			if rev == "" {
				rev = p.commit.OID
			}
			if path != "" {
				parts = append(parts, path)
			}
			if rev != "" && !strings.Contains(v.Title, a.short(rev)) {
				parts = append(parts, a.short(rev))
			}
		}
	case "file", "blame":
		parts = append(parts, v.Path, a.short(v.Target))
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

func navShowsKind(category, query string) bool {
	if strings.HasPrefix(strings.TrimSpace(query), ">") {
		return false
	}
	return category == "" || category == "全部" || category == "收藏" || category == "最近"
}
