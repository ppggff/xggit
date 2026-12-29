package app

// Cross-feature coordination. Bind comparison history controls to the shared history command
// path.

import (
	"fmt"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/compare"
	"xggit/internal/gitread"
	"xggit/internal/historyview"
	"xggit/internal/stdwidgets"
)

func comparisonHistoryControls(f *historyFrame, v *historyview.Values, rows historyListProjection) {
	controls := f.controls()
	p := f.page
	shown, shows := p.comparison(), p.compare.Shows
	if shown.Explicit() {
		v.ComparisonOld, v.ComparisonNew = p.Comparison().Old, p.Comparison().New
		v.OldLabel, v.NewLabel = f.tr("旧"), f.tr("新")
	}
	if rows.Mode == "" {
		return
	}
	pair, _, _ := shown.Compared()
	v.ComparisonView = rows.Mode
	v.ComparisonOld, v.ComparisonNew = pair.Old, pair.New
	v.OldLabel, v.NewLabel = f.tr("旧"), f.tr("新")
	v.ComparisonOpen = shows(compare.Between)
	v.Reading.Position = stdwidgets.ListPosition{}
	if p.historyFindReveal == 0 || p.historyFindReveal != p.historyRevealSerial {
		v.Reading.RevealIndex = -1
	}
	var back historyview.Control
	if p.compare.Visiting() {
		back = controls.Control(f.tr("返回比较"), "", "comparison.inspect", historyMenuInput{}, false, false)
	}
	if !rows.Fixed {
		if p.compare.Visiting() {
			v.LoadControls = []historyview.Control{back}
		} else {
			v.LoadControls = []historyview.Control{controls.Control(f.tr("显示全部历史"), "", "layout.panel", historyMenuInput{Panel: compare.Items, Visible: cmdexec.Bool(false)}, false, false)}
		}
		v.Count = fmt.Sprintf(f.tr("%d 条"), rows.Layout.Len())
		return
	}

	v.LoadControls = nil
	if p.compare.Visiting() {
		v.LoadControls = []historyview.Control{back}
	}
	v.Empty, v.Count, v.SelectionWarning = "", "", ""
	v.FixedComparison = true
	label := "提交差距"
	if shows(compare.Between) {
		label = "收起提交差距"
	}
	v.Compare = controls.Control(f.tr(label), "", "layout.panel", historyMenuInput{Panel: compare.Between, Visible: cmdexec.Bool(!shows(compare.Between))}, false, false)
	if !shows(compare.Between) {
		v.Compact = controls.Control(f.tr("紧凑显示"), "", "layout.panel", historyMenuInput{Panel: compare.Compact, Visible: cmdexec.Bool(!shows(compare.Compact))}, false, shows(compare.Compact))
		return
	}

	status := shown.Observe()
	path, _ := shown.File()
	v.ScopeControls = []historyview.Control{
		controls.Control(f.tr("显示共同提交"), "", "layout.panel", historyMenuInput{Panel: compare.Shared, Visible: cmdexec.Bool(!shows(compare.Shared))}, shows(compare.OfFile) || status.Limited, shows(compare.Shared) && !shows(compare.OfFile) && !status.Limited),
		controls.Control(f.tr("只看当前文件"), "", "layout.panel", historyMenuInput{Panel: compare.OfFile, Visible: cmdexec.Bool(!shows(compare.OfFile))}, path == "" && !shows(compare.OfFile), shows(compare.OfFile)),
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
