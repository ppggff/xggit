package navigator

import (
	"context"
	"fmt"
	"strings"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// Pure validation: querying availability never probes Git or migrates records.
// Live exact matches remain usable even when a closed target cannot be rebuilt.
func (v Record) RebuildReason(revive func(*PageTarget) (*PageTarget, string)) string {
	if revive == nil {
		return "此类最近页面暂不支持重建"
	}
	if v.PageTarget == nil {
		return "最近页面仅保存了目标摘要，无法重建"
	}
	target, reason := revive(v.PageTarget)
	if reason != "" {
		return reason
	}
	key, _ := TargetKey(target)
	if target == nil || key != v.Target {
		return "最近页面目标无效"
	}
	return ""
}

func ReviveRevision(t *PageTarget) (*PageTarget, string) {
	if !ValidHistoryQuery(t.Query) {
		return nil, "最近页面的版本或路径无效"
	}
	return QueryTarget(pagekind.Revision, *t.Query), ""
}
func ReviveTag(t *PageTarget) (*PageTarget, string) {
	if !historyread.FixedRevision(t.Revision) || t.Name == "" || strings.ContainsRune(t.Name, 0) {
		return nil, "最近页面的版本或路径无效"
	}
	return TagTarget(t.Name, t.Revision, ""), ""
}
func ReviveComparison(t *PageTarget) (*PageTarget, string) {
	if t.Comparison == nil {
		return nil, "最近页面目标无效"
	}
	c := *t.Comparison
	if c.Scope != "" || t.Scope != "" || c.New == "WORKTREE" || c.New == "INDEX" {
		return nil, "工作区目标暂不支持从最近记录重建"
	}
	if !historyread.FixedRevision(c.New) || c.Old != "" && !historyread.FixedRevision(c.Old) || c.Old == "" && !SafePath(t.Path) {
		return nil, "最近页面的版本或路径无效"
	}
	if t.Path != "" && !SafePath(t.Path) || t.Side < 0 || t.Side > 1 || t.Side != 0 && t.Path == "" {
		return nil, "最近页面的版本或路径无效"
	}
	return ComparisonTarget(readtarget.ForFile(c, "", t.Path, t.Side)), ""
}
func ReviveSearch(t *PageTarget) (*PageTarget, string) {
	if t.Revision == "WORKTREE" || t.Revision == "INDEX" {
		return nil, "工作区目标暂不支持从最近记录重建"
	}
	if !historyread.FixedRevision(t.Revision) {
		return nil, "最近页面的版本或路径无效"
	}
	for _, k := range t.Subset {
		if !SafePath(k.Path) || k.Line < 1 {
			return nil, "最近页面目标无效"
		}
	}
	return SearchTarget(t.Revision, t.Text, t.Regexp, t.Subset), ""
}

// CaptureRebuild freezes the serialized target and the original record ID.
// Only the worker's own copy may receive a verified path correction.
func (v Record) CaptureRebuild() (Record, string) {
	v.PageTarget = CloneTarget(v.PageTarget)
	return v, RecordID(v)
}
func (v Record) OpenRepository(ctx context.Context, location string) (*gitread.Repo, error) {
	fresh, err := gitread.Open(ctx, location)
	if err != nil {
		return nil, err
	}
	if fresh.Identity() != v.Common {
		return nil, fmt.Errorf("仓库身份已变化，原页面保持")
	}
	return fresh, nil
}
func (v Record) ResolvedTarget() (Record, error) {
	if v.PageTarget.Path != v.Path {
		v.Path = v.PageTarget.Path
		v.Target, _ = TargetKey(v.PageTarget)
		if InvalidTarget(v) != "" {
			return Record{}, fmt.Errorf("最近页面目标无效")
		}
	}
	return v, nil
}
func (t *PageTarget) ResolvePath(path string) error {
	if path != t.Path {
		if !SafePath(path) {
			return fmt.Errorf("页面目标已变化，请重新选择")
		}
		t.Path = path
	}
	return nil
}

type RebuiltPage struct {
	Title                           string
	Revision, Detail, SearchContext bool
}

func (v Record) PageSetup(kind pagekind.Kind, rows, hits int) RebuiltPage {
	if kind == pagekind.Revision {
		return RebuiltPage{Title: v.Label, Revision: true, Detail: rows > 0}
	}
	return RebuiltPage{SearchContext: kind == pagekind.Search && hits > 0}
}
