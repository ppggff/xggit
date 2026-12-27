package app

// Cross-feature coordination. Coordinate reference lookup and visible commit badges with the
// session's current snapshot.

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/sidebar"
	"xggit/internal/historyrow"
	"xggit/internal/refname"
)

// sessionReferences is one complete reading of a repository's references,
// shared by the sidebar, the menus, the history and the commands.
type sessionReferences struct {
	*refname.Index
	// One recent reference order for pages using the same snapshot.
	sidebarRefOrder sidebarRefOrder
	remoteGroups    []string
	token           string
}

// referenceLookup detects replacements and in-place updates without encoding
// every reference on pointer-driven frames.
func (s *session) referenceLookup() *sessionReferences {
	cached := &s.references
	if !cached.Matches(s.refs, s.worktrees) {
		next := sessionReferences{Index: refname.NewIndex(s.refs, s.worktrees), token: cmdkernel.Key([]any{s.refs, s.worktrees})}
		groups := map[string]bool{}
		for _, r := range s.refs {
			if r.Kind == "remote" {
				groups[sidebar.GroupID(refname.Group(r))] = true
			}
		}
		for id := range groups {
			next.remoteGroups = append(next.remoteGroups, id)
		}
		*cached = next
	}
	return cached
}

func (s *session) referencesToken() string { return s.referenceLookup().token }

func (s *session) head() refname.Head {
	return refname.Head{Path: s.repo.Path, Branch: s.repo.Branch, OID: s.repo.Head}
}

func visibleCommitBadges(s *session, doc historyrow.Document) map[string][]refname.Badge {
	return s.referenceLookup().VisibleBadges(s.head(), doc.Count(), func(oid string) bool {
		_, ok := doc.Index(oid)
		return ok
	})
}

func commitRowBadges(s *session, oid string) []refname.Badge {
	return s.referenceLookup().Badges(s.head(), oid)
}

func badgeDescription(b refname.Badge, locale ...string) string {
	t := localeText(locale)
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
