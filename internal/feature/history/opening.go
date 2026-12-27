package history

import (
	"fmt"
	"strings"
	"xggit/internal/historyread"
)

// Opening validates a new history projection before any page is changed.
// The caller checks the commit against the current metadata index only when
// a stable ID was supplied.
func (p Plan) Opening(restoring, history bool, exists func(string) bool) (Plan, error) {
	if restoring {
		return Plan{}, fmt.Errorf("请等待读取完成")
	}
	switch p.Command {
	case "history.related.open":
		if !historyread.FixedRevision(p.Target) {
			return Plan{}, fmt.Errorf("请选择真实提交的完整 ID")
		}
	case "identity.search":
		if p.Target != "" {
			if p.Query != nil || !historyread.FixedRevision(p.Target) || !exists(p.Target) {
				return Plan{}, fmt.Errorf("提交尚未读取或已不在该页面")
			}
		} else if p.Query == nil || strings.TrimSpace(*p.Query) == "" {
			return Plan{}, fmt.Errorf("请输入搜索内容")
		}
		if p.Mode == "" {
			p.Mode = "new"
		}
		if p.Mode == "current" && !history {
			return Plan{}, fmt.Errorf("当前页面不支持历史筛选")
		}
	default:
		return Plan{}, fmt.Errorf("missing formal reading resolver: %s", p.Command)
	}
	return p, nil
}

// OpeningAction overrides the ordinary search operation only when the
// identity request will create a new history tab.
func (p Plan) OpeningAction() string {
	if p.Command == "identity.search" && p.Mode != "current" {
		return "new-revision-tab"
	}
	return ""
}
