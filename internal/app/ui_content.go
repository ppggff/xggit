package app

import (
	"path/filepath"
	"strconv"
	"strings"
	"xggit/internal/pagekind"
)

func groupedNumber(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
func historyCount(p *page, locale ...string) string {
	t := localeText(locale)
	count := groupedNumber(len(p.commits))
	if len(p.graph.Rows) < len(p.commits) {
		count = groupedNumber(len(p.graph.Rows)) + " / " + count
	}
	if p.repo != nil && p.repo.Endpoint.Host != "" && p.more && p.historyStart == 0 && p.historyIndex.TotalKnown() && len(p.graph.Rows) == len(p.commits) {
		return count + " / " + groupedNumber(p.historyIndex.Len()) + t(" 条")
	}
	if p.more || p.historyStart > 0 {
		count += "+"
	}
	return count + t(" 条")
}
func historyCountDetail(p *page, locale ...string) string {
	t := localeText(locale)
	if p.more || p.historyStart > 0 {
		return t("当前仅加载部分历史")
	}
	if p.repo != nil && p.repo.Shallow {
		return t("当前范围的本地历史已加载；浅克隆不包含更早提交")
	}
	return t("当前范围已全部加载；折叠时显示可见数 / 总数")
}
func historySearchScope(s *session, p *page, locale ...string) string {
	t := localeText(locale)
	if p.draft.Kind() == "版本代码" {
		return t("搜索版本：") + codeSearchRevision(s, p)
	}
	if p.draft.Kind() == "提交 ID / 引用" {
		return t("定位提交 ID、分支或 tag；保留历史筛选")
	}
	return t("搜索当前页面的历史范围 · 回车执行")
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
			if v.Owner.current().hidden[v.Target] {
				parts = append(parts, a.tr("已隐藏"))
			} else if len(v.Owner.current().included) > 0 && !v.Owner.current().included[v.Target] {
				parts = append(parts, a.tr("范围外"))
			}
		}
	case "page":
		if v.Page != nil {
			p := v.Page
			path := p.currentPath
			if path == "" {
				path = p.query.Path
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
func comparisonLabel(a *App, p *page) string {
	if p.Comparison.Old == "" {
		return a.short(p.Comparison.New)
	}
	if p.selected.Len() == 2 || p.kind == pagekind.Compare && p.comparisonInspection == nil || p.Comparison.New != p.commit.OID || p.parent > 0 || len(p.commit.Parents) > 1 || p.kind == pagekind.Stash {
		return a.short(p.Comparison.Old) + " → " + a.short(p.Comparison.New)
	}
	return a.short(p.commit.OID)
}
func renderedPreviewAvailable(p *page) bool {
	return p.hasImage() || strings.EqualFold(filepath.Ext(p.currentPath), ".md") && p.hasSource() && p.md != nil
}
func autoLimitText(n int, locale ...string) string {
	t := localeText(locale)
	if n == -1 {
		return t("无限")
	}
	if n == 0 {
		return t("关闭")
	}
	return strconv.Itoa(n)
}
func parseAutoLimit(text string, locale ...string) (int, bool) {
	t := localeText(locale)
	text = strings.TrimSpace(text)
	if text == t("无限") || text == "unlimited" || text == "-1" {
		return -1, true
	}
	if text == t("关闭") || text == "off" || text == "0" {
		return 0, true
	}
	n, err := strconv.Atoi(text)
	return n, err == nil && n >= 1 && n <= 1000000000
}
