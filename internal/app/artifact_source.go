package app

import (
	"fmt"
	"slices"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// Artifact sources are frozen at preparation; a clicked row is independent of
// the current comparison, and no synthetic page is used as an execution owner.
type artifactSource struct {
	repo       *gitread.Repo
	commit     gitread.Commit
	comparison gitread.Comparison
	mail       bool
}

func prepareArtifactSource(p *page, target string) (*artifactSource, error) {
	source := &artifactSource{repo: p.repo, commit: p.commit, comparison: p.Comparison}
	if target != "" {
		if !hasHistory(p) {
			return nil, fmt.Errorf("当前页面不支持提交产物目标")
		}
		found := false
		for _, co := range p.commits {
			if co.OID == target {
				source.commit = co
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("原提交目标已不存在")
		}
		if source.commit.Shallow && len(source.commit.Parents) == 0 {
			return nil, fmt.Errorf("浅克隆提交缺少父版本")
		}
		old := p.repo.EmptyTree
		if len(source.commit.Parents) > 0 {
			old = source.commit.Parents[0]
		}
		source.comparison = gitread.Comparison{Old: old, New: source.commit.OID}
	} else if p.loadingSnapshot || p.fileJob.Busy || p.detailJob.Busy || p.Comparison.Scope != "" {
		return nil, fmt.Errorf("请等待读取完成")
	}
	if source.comparison.Old == "" || source.comparison.New == "" {
		return nil, fmt.Errorf("缺少完整比较版本")
	}
	source.commit.Parents = slices.Clone(source.commit.Parents)
	old := p.repo.EmptyTree
	if len(source.commit.Parents) == 1 {
		old = source.commit.Parents[0]
	}
	source.mail = source.commit.OID != "" && !source.commit.Shallow && len(source.commit.Parents) <= 1 && source.comparison.New == source.commit.OID && source.comparison.Old == old && source.comparison.Scope == "" && (target != "" || p.kind != pagekind.Compare && p.kind != pagekind.Stash && p.selected.Len() <= 1)
	return source, nil
}
