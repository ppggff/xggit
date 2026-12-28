package export

import (
	"fmt"
	"slices"
	"xggit/internal/pagekind"

	"xggit/internal/gitread"
)

// The kinds of a Diff or Patch that has a page of its own.
const (
	diffArtifact    = "diff"
	patchArtifact   = "patch"
	mailArtifact    = "mail-patch" // of one commit, with its message
	commentArtifact = "comment-snapshot"
)

// Origin is the page that a Diff or Patch is made from.
type Origin struct {
	Repo       *gitread.Repo
	Commit     gitread.Commit
	Comparison gitread.Comparison
	Reading    bool
	// Single says that the page shows one commit, not a comparison of several.
	Single bool
	// Listed is whether the page has a list of commits, and Commits are those.
	Listed  bool
	Commits []gitread.Commit
}

// Artifact is a Diff or Patch between two versions. It stays the same while the
// page that it was made from goes on.
type Artifact struct {
	Repo       *gitread.Repo
	Commit     gitread.Commit
	Comparison gitread.Comparison
	mail       bool
}

// NewArtifact takes the commit with the ID target from the list, or what the
// page compares.
func NewArtifact(o Origin, target string) (*Artifact, error) {
	v := &Artifact{Repo: o.Repo, Commit: o.Commit, Comparison: o.Comparison}
	if target != "" {
		if !o.Listed {
			return nil, fmt.Errorf("当前页面不支持提交产物目标")
		}
		i := slices.IndexFunc(o.Commits, func(co gitread.Commit) bool { return co.OID == target })
		if i < 0 {
			return nil, fmt.Errorf("原提交目标已不存在")
		}
		v.Commit = o.Commits[i]
		if v.Commit.Shallow && len(v.Commit.Parents) == 0 {
			return nil, fmt.Errorf("浅克隆提交缺少父版本")
		}
		old := o.Repo.EmptyTree
		if len(v.Commit.Parents) > 0 {
			old = v.Commit.Parents[0]
		}
		v.Comparison = gitread.Comparison{Old: old, New: v.Commit.OID}
	} else if o.Reading || o.Comparison.Scope != "" {
		return nil, fmt.Errorf("请等待读取完成")
	}
	if v.Comparison.Old == "" || v.Comparison.New == "" {
		return nil, fmt.Errorf("缺少完整比较版本")
	}
	v.Commit.Parents = slices.Clone(v.Commit.Parents)
	old := o.Repo.EmptyTree
	if len(v.Commit.Parents) == 1 {
		old = v.Commit.Parents[0]
	}
	v.mail = v.Commit.OID != "" && !v.Commit.Shallow && len(v.Commit.Parents) <= 1 && v.Comparison.New == v.Commit.OID && v.Comparison.Old == old && v.Comparison.Scope == "" && (target != "" || o.Single)
	return v, nil
}

// Kind is what the page shows when a "diff" or a "patch" was asked for.
func (v *Artifact) Kind(asked string) string {
	if asked == patchArtifact && v.mail {
		return mailArtifact
	}
	return asked
}

// ArtifactTitle names the page of an artifact. The IDs are as the user sees
// them.
func ArtifactTitle(kind, old, new string, text func(string) string) string {
	switch kind {
	case commentArtifact:
		return "评论创建时的工作区快照"
	case mailArtifact:
		return text("提交 Patch") + " · " + new
	case patchArtifact:
		return "Patch · " + old + " → " + new
	}
	return "Diff · " + old + " → " + new
}

// ArtifactName is suggested as the name of its file.
func ArtifactName(kind, old, new string) string {
	ext := "patch"
	if kind == diffArtifact {
		ext = "diff"
	}
	return fileName(old+"-"+new, ext)
}

// SourcePage observes a page without retaining an application owner.
type SourcePage struct {
	Repo                          *gitread.Repo
	Commit                        gitread.Commit
	Comparison                    gitread.Comparison
	Kind                          pagekind.Kind
	Loading, FileBusy, DetailBusy bool
	Selected                      int
}

func OriginFor(p SourcePage, target string, lookup func(string) (gitread.Commit, bool)) Origin {
	traits := p.Kind.Traits()
	o := Origin{Repo: p.Repo, Commit: p.Commit, Comparison: p.Comparison, Listed: traits.List == pagekind.Commits,
		Reading: p.Loading || p.FileBusy || p.DetailBusy, Single: !traits.MultipleRevisions && p.Selected <= 1}
	if target != "" && o.Listed {
		if c, ok := lookup(target); ok {
			o.Commits = []gitread.Commit{c}
		}
	}
	return o
}
