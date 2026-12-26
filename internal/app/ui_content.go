package app

// Native mount. Format the history count and search scope for the current page
// and locale.

import (
	"strconv"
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
	count := groupedNumber(p.timeline.Len())
	if p.timeline.Visible() < p.timeline.Len() {
		count = groupedNumber(p.timeline.Visible()) + " / " + count
	}
	if p.repo != nil && p.repo.Endpoint.Host != "" && p.timeline.More() && p.timeline.Start() == 0 && p.historyIndex.TotalKnown() && p.timeline.Visible() == p.timeline.Len() {
		return count + " / " + groupedNumber(p.historyIndex.Len()) + t(" 条")
	}
	if p.timeline.More() || p.timeline.Start() > 0 {
		count += "+"
	}
	return count + t(" 条")
}
func historyCountDetail(p *page, locale ...string) string {
	t := localeText(locale)
	if p.timeline.More() || p.timeline.Start() > 0 {
		return t("当前仅加载部分历史")
	}
	if p.repo != nil && p.repo.Shallow {
		return t("当前范围的本地历史已加载；浅克隆不包含更早提交")
	}
	return t("当前范围已全部加载；折叠时显示可见数 / 总数")
}
func historySearchScope(s *session, p *page, locale ...string) string {
	t := localeText(locale)
	if p.timeline.Draft().Kind() == "版本代码" {
		return t("搜索版本：") + codeSearchRevision(s, p)
	}
	if p.timeline.Draft().Kind() == "提交 ID / 引用" {
		return t("定位提交 ID、分支或 tag；保留历史筛选")
	}
	return t("搜索当前页面的历史范围 · 回车执行")
}
