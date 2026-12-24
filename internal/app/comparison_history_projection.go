package app

import (
	"fmt"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyview"
	"xggit/internal/pagekind"
	"xggit/internal/stdwidgets"
)

// historyListProjection defines the same row scope for search, rendering and
// navigation. It never changes the repository query or selected comparison.
type historyListProjection struct {
	layout  graph.Layout
	shared  map[string]bool
	key     string
	mode    string
	fixed   bool
	partial bool // The comparison gap is still being read, unavailable or limited.
}

func (p *page) hasComparisonTable() bool {
	return (p.kind == pagekind.Compare || p.comparisonOnly) && (p.comparisonInspection != nil || p.explicitCommitComparison())
}

func (p *page) hasCommitTable() bool {
	return p != nil && (hasHistory(p) || p.hasComparisonTable())
}

func (p *page) historyListProjection() historyListProjection {
	base := historyProjectionToken(p)
	if !p.hasComparisonTable() {
		return historyListProjection{layout: p.graph, key: base}
	}
	pair, commits, _ := p.comparisonListPair()
	out := historyListProjection{fixed: p.kind == pagekind.Compare, mode: "endpoints"}
	if out.fixed && p.comparisonHistoryOpen {
		status := p.comparisonHistoryObservation()
		out.partial = status.Status != "ready" || status.Limited
		out.mode = "difference:" + status.Path
		if status.ShowCommon && !status.FilterFile {
			out.mode += ":shared"
		}
		out.key = fmt.Sprintf("%s:%s:%s:%s:%t:%t:%p", out.mode, status.Status, pair.Old, pair.New, p.comparisonCommon, status.FilterFile, p.comparisonHistory)
		out.layout = graph.Layout{Lanes: 1}
		if status.Status == "ready" {
			out.layout = p.comparisonHistory.exclusive
			if status.ShowCommon && !status.FilterFile {
				out.layout, out.shared = p.comparisonHistory.common, p.comparisonHistory.shared
			}
		}
		return out
	}
	// A dormant page first renders OID-only rows. Rebuild when either
	// immutable endpoint arrives or its summary is expanded.
	out.key = fmt.Sprintf("endpoints:%s:%s:%s:%t:%t:%t:%t", base, pair.Old, pair.New,
		commits[0].OID != "", commits[0].SummaryOnly, commits[1].OID != "", commits[1].SummaryOnly)
	ids := [2]string{pair.Old, pair.New}
	for i := range commits {
		if commits[i].OID == "" {
			commits[i].OID = ids[i]
		}
	}
	// Keep the original history order in the temporary two-row view.
	rows := make([]gitread.Commit, 0, 2)
	if !out.fixed {
		index := historyProjection(p).index
		old, oldVisible := index.Lookup(ids[0])
		next, nextVisible := index.Lookup(ids[1])
		if oldVisible && nextVisible && old != next {
			rows = append(rows, *p.graph.Rows[min(old, next)].Commit, *p.graph.Rows[max(old, next)].Commit)
		}
	}
	if len(rows) != 2 {
		rows = append(rows[:0], commits[1])
		if ids[0] != ids[1] {
			rows = append(rows, commits[0])
		}
	}
	out.layout = graph.Build(rows, nil)
	return out
}

func comparisonHistoryControls(f *historyFrame, v *historyview.Values, rows historyListProjection) {
	p := f.page
	if p.explicitCommitComparison() {
		v.ComparisonOld, v.ComparisonNew = p.Comparison.Old, p.Comparison.New
		v.OldLabel, v.NewLabel = f.tr("旧"), f.tr("新")
	}
	if rows.mode == "" {
		return
	}
	pair, _, _ := p.comparisonListPair()
	v.ComparisonView = rows.mode
	v.ComparisonOld, v.ComparisonNew = pair.Old, pair.New
	v.OldLabel, v.NewLabel = f.tr("旧"), f.tr("新")
	v.ComparisonOpen = p.comparisonHistoryOpen
	v.Reading.Position = stdwidgets.ListPosition{}
	if p.historyFindReveal == 0 || p.historyFindReveal != p.historyRevealSerial {
		v.Reading.RevealIndex = -1
	}
	var back historyview.Control
	if p.comparisonInspection != nil {
		back = f.control(f.tr("返回比较"), "", "comparison.inspect", cmdexec.Args{}, false, false)
	}
	if !rows.fixed {
		if p.comparisonInspection != nil {
			v.LoadControls = []historyview.Control{back}
		} else {
			v.LoadControls = []historyview.Control{f.control(f.tr("显示全部历史"), "", "layout.panel", cmdexec.Args{Panel: "comparison-items", Visible: cmdexec.Bool(false)}, false, false)}
		}
		v.Count = fmt.Sprintf(f.tr("%d 条"), len(rows.layout.Rows))
		return
	}

	v.LoadControls = nil
	if p.comparisonInspection != nil {
		v.LoadControls = []historyview.Control{back}
	}
	v.Empty, v.Count, v.SelectionWarning = "", "", ""
	v.FixedComparison = true
	label := "提交差距"
	if p.comparisonHistoryOpen {
		label = "收起提交差距"
	}
	v.Compare = f.control(f.tr(label), "", "layout.panel", cmdexec.Args{Panel: "comparison-history", Visible: cmdexec.Bool(!p.comparisonHistoryOpen)}, false, false)
	if !p.comparisonHistoryOpen {
		v.Compact = f.control(f.tr("紧凑显示"), "", "layout.panel", cmdexec.Args{Panel: "comparison-compact", Visible: cmdexec.Bool(!p.comparisonCompact)}, false, p.comparisonCompact)
		return
	}

	status := p.comparisonHistoryObservation()
	path, _ := p.comparisonListFile()
	v.ScopeControls = []historyview.Control{
		f.control(f.tr("显示共同提交"), "", "layout.panel", cmdexec.Args{Panel: "comparison-common", Visible: cmdexec.Bool(!p.comparisonCommon)}, p.comparisonFileHistory || status.Limited, p.comparisonCommon && !p.comparisonFileHistory && !status.Limited),
		f.control(f.tr("只看当前文件"), "", "layout.panel", cmdexec.Args{Panel: "comparison-file-history", Visible: cmdexec.Bool(!p.comparisonFileHistory)}, path == "" && !p.comparisonFileHistory, p.comparisonFileHistory),
	}
	switch status.Status {
	case "no-file":
		v.Empty = f.tr("选择文件以筛选比较历史")
	case "failed":
		v.JobError = f.tr("比较历史读取失败") + " · " + status.Error
	case "loading":
		v.Empty = f.tr("正在读取比较历史…")
	case "ready":
		v.SelectionWarning = fmt.Sprintf(f.tr("旧侧独有 %d · 新侧独有 %d"), status.OldCount, status.NewCount)
		v.ComparisonCount = fmt.Sprintf(f.tr("旧 %d · 新 %d"), status.OldCount, status.NewCount)
		v.ComparisonPath = status.Path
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
			v.ComparisonNotice = strings.Join(notices, " · ")
			v.SelectionWarning += " · " + v.ComparisonNotice
		}
	}
}
