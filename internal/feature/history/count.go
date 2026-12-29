package history

import (
	"strconv"
	"xggit/internal/gitread"
)

func groupedNumber(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func (s State) CountLabel(remote bool, index *gitread.HistoryIndex, t func(string) string) string {
	count := groupedNumber(s.Len())
	if s.Visible() < s.Len() {
		count = groupedNumber(s.Visible()) + " / " + count
	}
	if remote && s.More() && s.Start() == 0 && index.TotalKnown() && s.Visible() == s.Len() {
		return count + " / " + groupedNumber(index.Len()) + t(" 条")
	}
	if s.More() || s.Start() > 0 {
		count += "+"
	}
	return count + t(" 条")
}

func (s State) CountDetail(shallow bool, t func(string) string) string {
	if s.More() || s.Start() > 0 {
		return t("当前仅加载部分历史")
	}
	if shallow {
		return t("当前范围的本地历史已加载；浅克隆不包含更早提交")
	}
	return t("当前范围已全部加载；折叠时显示可见数 / 总数")
}

func (s State) SearchScope(revision func() string, t func(string) string) string {
	if s.Draft().Kind() == "版本代码" {
		return t("搜索版本：") + revision()
	}
	if s.Draft().Kind() == "提交 ID / 引用" {
		return t("定位提交 ID、分支或 tag；保留历史筛选")
	}
	return t("搜索当前页面的历史范围 · 回车执行")
}
