package history

import (
	"fmt"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/historyview"
	"xggit/internal/workspacesnapshot"
)

type NavigationStatus struct {
	Find          FindResult
	Query         workspacesnapshot.AppListFind
	Locate        LocateView
	Reveal        uint64
	Indexed, Busy bool
}

// Navigation uses the current displayed table for a comparison. Only a
// history reveal consults the installed graph index.
func (controls Controls) Navigation(v *historyview.Values, timeline State, status NavigationStatus, field FieldBinding, lookup func(string) (int, bool)) int {
	find, findState, locate := status.Find, status.Query, status.Locate
	var count int
	if v.LocateMode || v.LocalSearch {
		v.FindScope = controls.Text("在当前筛选范围内定位，含折叠和未显示的提交")
		v.Query = field("query", findState.Query, "定位历史匹配项", "输入定位词，按 / 选择类型…")
		v.Query.Lifetime += "/locate"
		if v.LocalSearch {
			v.FindScope = controls.Text("搜索当前比较列表")
			v.Query = field("query", findState.Query, "搜索当前比较列表", "搜索当前列表中的提交、作者或 ID…")
			v.Query.Lifetime += "/comparison-list"
		}
		var index int
		index, count = find.Position(findState.Current)
		if index > 0 {
			v.FindTarget = findState.Current
		}
		if status.Reveal != 0 && status.Reveal == v.Reading.RevealSerial {
			v.Reading.RevealIndex = -1
			if index > 0 {
				switch {
				case v.LocalSearch && !v.LocateMode:
					v.Reading.RevealIndex = index - 1
				case v.LocalSearch:
					v.Reading.RevealIndex = find.Hit(index - 1).Row
				default:
					if current, ok := lookup(findState.Current); ok {
						v.Reading.RevealIndex = current
					}
				}
			}
		}
		if strings.TrimSpace(findState.Query) != "" || findState.Pinned != "" {
			v.FindStatus = fmt.Sprintf("%d / %d", index, count)
			if index == 0 {
				v.FindStatus = fmt.Sprintf(controls.Text("%d 处"), count)
			}
			if count == 0 {
				v.FindStatus = controls.Text("无匹配")
				if !v.LocalSearch && !status.Indexed {
					if timeline.Visible() < timeline.Len() {
						v.FindStatus = controls.Text("可见提交中无匹配")
					} else if timeline.More() || timeline.Start() > 0 {
						v.FindStatus = fmt.Sprintf(controls.Text("已加载 %d 条中无匹配"), timeline.Len())
					}
				}
			}
		}
		v.ClearQuery = controls.Control(controls.Text("清除定位词"), "close", "history.find", MenuInput{Query: cmdexec.Text("")}, false, false)
		canStep := count > 0
		if !v.LocalSearch {
			canStep = locate.CanStep(count)
		}
		v.Search = controls.Control(controls.Text("下一个命中"), "down", "history.find", MenuInput{Direction: "next"}, !canStep, false)
		v.Navigation = []historyview.Control{controls.Control(controls.Text("上一个命中"), "up", "history.find", MenuInput{Direction: "previous"}, !canStep, false)}
	} else if timeline.Criteria().Text != "" || timeline.ExactCount() > 0 {
		v.Navigation = []historyview.Control{controls.Control(controls.Text("上一个搜索结果"), "up", "search.navigate", MenuInput{Direction: "previous"}, timeline.Visible() == 0 || timeline.Row() <= 0 || status.Busy, false), controls.Control(controls.Text("下一个搜索结果"), "down", "search.navigate", MenuInput{Direction: "next"}, timeline.Visible() == 0 || timeline.Row() >= timeline.Visible()-1 && !timeline.More() || status.Busy, false)}
	}

	return count
}

type LoadStatus struct {
	Busy   bool
	Error  string
	Filter FilterStatus
}

func (controls Controls) Loading(v *historyview.Values, timeline State, status LoadStatus, explicit func() bool, explain func(string) string, primaryError func() string) {
	filter := status.Filter
	if timeline.More() {
		v.LoadControls = append(v.LoadControls, controls.Control(controls.Text("加载更多"), "", "history.load", MenuInput{Mode: "next"}, status.Busy, false))
	}
	if timeline.More() || timeline.Start() > 0 {
		v.LoadControls = append(v.LoadControls, controls.Control(controls.Text("加载全部"), "", "history.load", MenuInput{Mode: "all"}, status.Busy, false))
	}
	if timeline.Selected().Len() == 2 {
		v.Compare = controls.Control(controls.Text("固定比较"), "", "comparison.pin", MenuInput{}, false, false)
		if explicit() {
			v.LoadControls = append(v.LoadControls, controls.Control(controls.Text("仅显示比较项"), "", "layout.panel", MenuInput{Panel: "comparison-items", Visible: cmdexec.Bool(true)}, false, false))
		}
	} else if timeline.Selected().Len() > 2 {
		v.SelectionWarning = fmt.Sprintf(controls.Text("已选 %d 个提交 · 选 1 个查看详情，选 2 个比较"), timeline.Selected().Len())
	}
	if timeline.Len() == 0 && !status.Busy && status.Error == "" {
		v.Empty = controls.Text("没有匹配的提交 · 调整搜索或筛选条件")
	}
	// The active filter already owns a status and retry action in its input.
	if failed := filter.Failure; failed != nil {
		if !filter.Inline {
			label := controls.Text("重试失败查询")
			if filter.Status == "canceled" {
				v.JobError, label = controls.Text("已取消"), controls.Text("重试")
			} else {
				v.JobError = controls.Text("查询失败：") + failed.Query.SearchLabel() + " · " + explain(failed.Error)
			}
			v.JobControls = append(v.JobControls, controls.Control(label, "refresh", "page.query.retry", MenuInput{}, filter.Action != "retry", false))
		}
	} else if status.Error != "" {
		v.JobError = primaryError()
	}
}

// ShowProgress samples only the active count. The native host schedules
// another paint when a running job has a useful total.
func ShowProgress(v *historyview.Values, filter *gitread.HistoryProgress, busy bool, locate *gitread.HistoryProgress) bool {
	if v.Progress != "" {
		progress := filter

		if v.LocateMode {
			progress = locate
			busy = progress != nil
		}
		if n, total := progress.Counts(); busy && total > 0 {
			v.Progress += fmt.Sprintf(" %d/%d", n, total)
			return true
		}
	}

	return false
}
