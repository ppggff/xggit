package history

import (
	"fmt"
	"sort"
	"strings"

	"xggit/internal/pagekind"
	"xggit/internal/refname"
)

// FixedScope supplies values owned by the surrounding page only when
// the current history is fixed. Ordinary reference lists need none of them.
type FixedScope struct {
	Repository, Revision     string
	RawTag                   bool
	Comparison, Working, Tag func() string
}

func (s State) DescribeScope(kind pagekind.Kind, t func(string) string, fixed func() FixedScope) (string, string) {
	if !s.PageReferences(kind) {
		src := fixed()
		label := t(kind.Traits().Fixed)
		switch {
		case s.ExactCount() > 0:
			label = fmt.Sprintf(t("精确提交集 · %d"), s.ExactCount())
		case kind == pagekind.Working:
			label = t("未提交") + " · " + t(src.Working())
		case kind == pagekind.Tag && src.RawTag:
			label = t(src.Tag())
		}
		target := src.Revision
		if (kind == pagekind.File || target == "") && s.TipCount() == 1 {
			target = s.Tip(0)
		}
		if target == "" {
			target = src.Comparison()
		}
		return label, strings.Join([]string{src.Repository, target, s.Criteria().Path, t("此页使用固定目标，不改变历史分支范围")}, "\n")
	}
	label := t("全部引用")
	if s.ReferenceMode() == "selected" {
		label = fmt.Sprintf(t("选定 %d 个引用"), s.IncludedCount())
		if s.IncludedCount() == 1 {
			for name := range s.Included() {
				label = refname.Label(name)
			}
		}
	}
	if s.HiddenCountRefs() > 0 {
		label += fmt.Sprintf(t(" · 隐藏 %d"), s.HiddenCountRefs())
	}
	var names []string
	for name := range s.Included() {
		names = append(names, t("显示：")+refname.Label(name))
	}
	for name := range s.Hidden() {
		names = append(names, t("隐藏：")+refname.Label(name))
	}
	sort.Strings(names)
	names = append(names, t("隐藏仅移除该引用入口，共享历史和工作区 HEAD 仍可能显示。"))
	return label, strings.Join(names, "\n")
}
