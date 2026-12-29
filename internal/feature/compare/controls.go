package compare

import (
	"fmt"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/historyview"
	"xggit/internal/stdwidgets"
)

type HistoryInput struct {
	Panel   string
	Visible *bool
}

// HistoryControls uses the comparison being displayed, including a visit to
// a single commit. It never registers an action against a different table.
type HistoryControls struct {
	Mode                     string
	Fixed                    bool
	Count                    int
	FindReveal, RevealSerial uint64
	Text                     func(string) string
	Control                  func(label, icon, id string, args HistoryInput, disabled, selected bool) historyview.Control
}

func (shown Page) Controls(v *historyview.Values, in HistoryControls) {
	t, shows := in.Text, shown.State.Shows
	if shown.Explicit() {
		v.ComparisonOld, v.ComparisonNew = shown.Target.Old, shown.Target.New
		v.OldLabel, v.NewLabel = t("旧"), t("新")
	}
	if in.Mode == "" {
		return
	}
	pair, _, _ := shown.Compared()
	v.ComparisonView = in.Mode
	v.ComparisonOld, v.ComparisonNew = pair.Old, pair.New
	v.OldLabel, v.NewLabel = t("旧"), t("新")
	v.ComparisonOpen = shows(Between)
	v.Reading.Position = stdwidgets.ListPosition{}
	if in.FindReveal == 0 || in.FindReveal != in.RevealSerial {
		v.Reading.RevealIndex = -1
	}
	var back historyview.Control
	if shown.State.Visiting() {
		back = in.Control(t("返回比较"), "", "comparison.inspect", HistoryInput{}, false, false)
	}
	if !in.Fixed {
		if shown.State.Visiting() {
			v.LoadControls = []historyview.Control{back}
		} else {
			v.LoadControls = []historyview.Control{in.Control(t("显示全部历史"), "", "layout.panel", HistoryInput{Panel: Items, Visible: cmdexec.Bool(false)}, false, false)}
		}
		v.Count = fmt.Sprintf(t("%d 条"), in.Count)
		return
	}

	v.LoadControls = nil
	if shown.State.Visiting() {
		v.LoadControls = []historyview.Control{back}
	}
	v.Empty, v.Count, v.SelectionWarning = "", "", ""
	v.FixedComparison = true
	label := "提交差距"
	if shows(Between) {
		label = "收起提交差距"
	}
	v.Compare = in.Control(t(label), "", "layout.panel", HistoryInput{Panel: Between, Visible: cmdexec.Bool(!shows(Between))}, false, false)
	if !shows(Between) {
		v.Compact = in.Control(t("紧凑显示"), "", "layout.panel", HistoryInput{Panel: Compact, Visible: cmdexec.Bool(!shows(Compact))}, false, shows(Compact))
		return
	}

	status := shown.Observe()
	path, _ := shown.File()
	v.ScopeControls = []historyview.Control{
		in.Control(t("显示共同提交"), "", "layout.panel", HistoryInput{Panel: Shared, Visible: cmdexec.Bool(!shows(Shared))}, shows(OfFile) || status.Limited, shows(Shared) && !shows(OfFile) && !status.Limited),
		in.Control(t("只看当前文件"), "", "layout.panel", HistoryInput{Panel: OfFile, Visible: cmdexec.Bool(!shows(OfFile))}, path == "" && !shows(OfFile), shows(OfFile)),
	}
	switch status.Status {
	case "no-file":
		v.Empty = t("选择文件以筛选比较历史")
	case "failed":
		v.JobError = t("比较历史读取失败") + " · " + status.Error
	case "loading":
		v.Empty = t("正在读取比较历史…")
	case "ready":
		v.SelectionWarning = fmt.Sprintf(t("旧侧独有 %d · 新侧独有 %d"), status.OldCount, status.NewCount)
		v.ComparisonCount = fmt.Sprintf(t("旧 %d · 新 %d"), status.OldCount, status.NewCount)
		v.ComparisonPath = status.Path
		if status.Path != "" {
			v.SelectionWarning += " · " + status.Path
		}
		notices := []string{}
		if status.Shallow {
			notices = append(notices, t("浅克隆 · 数量只覆盖可读取的历史"))
		}
		if status.Limited {
			notices = append(notices, fmt.Sprintf(t("图中显示前 %d 个独有提交"), gitread.ComparisonHistoryLimit))
		}
		if len(notices) > 0 {
			v.ComparisonNotice = strings.Join(notices, " · ")
			v.SelectionWarning += " · " + v.ComparisonNotice
		}
	}
}
