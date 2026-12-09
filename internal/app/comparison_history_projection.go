package app

import (
	"fmt"
	"strings"

	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyview"
	"xggit/internal/stdwidgets"
)

func comparisonHistoryRows(f *historyFrame, v *historyview.Values) (graph.Layout, map[string]bool) {
	p := f.page
	fixed := p.kind == "compare" && p.explicitCommitComparison()
	if !fixed && (!p.comparisonOnly || !p.explicitCommitComparison()) {
		return p.graph, nil
	}
	commits := p.comparisonCommitPair()
	ids := [2]string{p.comparison.Old, p.comparison.New}
	for i := range commits {
		if commits[i].OID == "" {
			commits[i].OID, commits[i].Message = ids[i], f.tr("提交信息暂不可用")
		}
	}
	// Keep the original history order in the temporary two-row view.
	rows := make([]gitread.Commit, 0, 2)
	if !fixed {
		index := historyProjection(p).index
		old, oldVisible := index[ids[0]]
		next, nextVisible := index[ids[1]]
		if oldVisible && nextVisible && old != next {
			rows = append(rows, p.graph.Rows[min(old, next)].Commit, p.graph.Rows[max(old, next)].Commit)
		}
	}
	if len(rows) != 2 {
		rows = append(rows[:0], commits[1])
		if ids[0] != ids[1] {
			rows = append(rows, commits[0])
		}
	}
	layout := graph.Build(rows, nil)
	v.ComparisonView = "endpoints"
	v.FixedComparison = fixed
	v.Reading.Position, v.Reading.RevealIndex = stdwidgets.ListPosition{}, -1
	if !fixed {
		v.LoadControls = []historyview.Control{f.control(f.tr("显示全部历史"), "", "layout.panel", uiCommandArgs{Panel: "comparison-items", Visible: uiBool(false)}, false, false)}
		v.Count = fmt.Sprintf(f.tr("%d 条"), len(rows))
		return layout, nil
	}

	v.Selected, v.Cursor = ids[:], ""
	v.LoadControls = nil
	v.Empty, v.Count, v.SelectionWarning = "", "", ""
	label := "提交差距"
	if p.comparisonHistoryOpen {
		label = "收起提交差距"
	}
	v.Compare = f.control(f.tr(label), "", "layout.panel", uiCommandArgs{Panel: "comparison-history", Visible: uiBool(!p.comparisonHistoryOpen)}, false, false)
	if !p.comparisonHistoryOpen {
		return layout, nil
	}

	status := p.comparisonHistoryObservation()
	v.ComparisonView = "difference"
	v.LoadControls = []historyview.Control{
		f.control(f.tr("显示共同提交"), "", "layout.panel", uiCommandArgs{Panel: "comparison-common", Visible: uiBool(!p.comparisonCommon)}, p.comparisonFileHistory || status.Limited, p.comparisonCommon && !p.comparisonFileHistory && !status.Limited),
		f.control(f.tr("只看当前文件"), "", "layout.panel", uiCommandArgs{Panel: "comparison-file-history", Visible: uiBool(!p.comparisonFileHistory)}, p.currentPath == "" && !p.comparisonFileHistory, p.comparisonFileHistory),
	}
	switch status.Status {
	case "no-file":
		v.Empty = f.tr("选择文件以筛选比较历史")
	case "failed":
		v.JobError = f.tr("比较历史读取失败") + " · " + status.Error
	case "loading":
		v.Empty = f.tr("正在读取比较历史…")
	case "ready":
		result := p.comparisonHistory
		if result == nil {
			return layout, nil
		}
		v.ComparisonView += ":" + result.query.path
		v.SelectionWarning = fmt.Sprintf(f.tr("旧侧独有 %d · 新侧独有 %d"), status.OldCount, status.NewCount)
		if status.Path != "" {
			v.SelectionWarning += " · " + status.Path
		}
		notices := []string{}
		if status.Shallow {
			notices = append(notices, f.tr("浅克隆 · 数量只覆盖可读取的历史"))
		}
		if status.Limited {
			notices = append(notices, fmt.Sprintf(f.tr("图中显示前 %d 个独有提交"), gitread.ComparisonHistoryLimit))
		}
		if len(notices) > 0 {
			v.SelectionWarning += " · " + strings.Join(notices, " · ")
		}
		if p.comparisonCommon && !p.comparisonFileHistory {
			v.ComparisonView += ":shared"
			return result.common, result.shared
		}
		return result.exclusive, nil
	}
	return graph.Layout{Lanes: 1}, nil
}
