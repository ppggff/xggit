package navigator

import (
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/searchread"
)

// PageIdentity matches either a revision/path reading or the versioned
// description of a whole page. Never persist a live page handle.
type PageIdentity struct {
	Key, Path string
	Target    *PageTarget
	Version   int
}

func Identify[P any](page P, locate func(P) (string, string), describe func(P) *PageTarget) PageIdentity {
	if locate != nil {
		revision, path := locate(page)
		return PageIdentity{Key: revision, Path: path}
	}
	if describe == nil {
		return PageIdentity{}
	}
	t := describe(page)
	if t == nil {
		return PageIdentity{}
	}
	key, _ := TargetKey(t)
	return PageIdentity{Key: key, Path: t.Path, Target: t, Version: TargetVersion}
}

func (id PageIdentity) Matches(key, path string) bool {
	return id.Key == key && id.Path == path
}

func QueryTarget(kind pagekind.Kind, query gitread.Query) *PageTarget {
	q := CanonicalQuery(query)
	return &PageTarget{Kind: kind, Query: &q}
}
func WorkingTarget[P interface{ Scope() string }](page P) *PageTarget {
	return &PageTarget{Kind: pagekind.Working, Scope: page.Scope()}
}
func BlameLocator[P interface {
	SourceRevision() string
	CurrentPath() string
}](page P) (string, string) {
	return page.SourceRevision(), page.CurrentPath()
}
func targetCommit(current string, pending func() string) string {
	if current == "" {
		return pending()
	}
	return current
}
func StashTarget(current string, pending func() string) *PageTarget {
	revision := targetCommit(current, pending)
	if revision == "" {
		return nil
	}
	return &PageTarget{Kind: pagekind.Stash, Revision: revision}
}
func ArtifactTarget(kind string, pair gitread.Comparison, current string, pending func() string) *PageTarget {
	if kind == "" {
		return nil
	}
	t := &PageTarget{Kind: pagekind.Artifact, Artifact: kind, Comparison: &pair}
	if kind == "mail-patch" {
		t.Revision = targetCommit(current, pending)
	}
	return t
}
func TagTarget(name, revision, loaded string) *PageTarget {
	if loaded != "" {
		revision = loaded
	}
	if name == "" || !historyread.FixedRevision(revision) {
		return nil
	}
	return &PageTarget{Kind: pagekind.Tag, Name: name, Revision: revision}
}
func SearchTarget(revision, text string, regexp bool, subset []searchread.Target) *PageTarget {
	if revision == "" {
		return nil
	}
	return &PageTarget{Kind: pagekind.Search, Revision: revision, Text: text, Regexp: regexp, Subset: CanonicalSubset(subset)}
}

func ContextFor[O comparable](owner O, source func(O) (*gitread.Repo, bool)) Context[O] {
	var empty O
	if owner == empty {
		return Context[O]{}
	}
	repo, unavailable := source(owner)
	return Context[O]{Owner: owner, Common: repo.Identity(), Worktree: repo.Path, Unavailable: unavailable}
}
