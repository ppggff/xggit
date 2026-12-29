package presentation

import (
	"fmt"
	"strconv"
	"xggit/internal/feature"
)

func Shared(panel string) bool {
	return panel == "search-results" || panel == "diff-sides" || panel == "commit-info"
}

func (args ResizeRequest) size() (float32, error) {
	v, err := strconv.ParseFloat(args.Value, 32)
	min, max := float64(100), float64(10000)
	switch args.Panel {
	case "search-results":
		min, max = 10, 90
	case "diff-sides":
		if err != nil || !(v > 0 && v < 100) {
			return 0, fmt.Errorf("Diff 左侧比例须大于 0 且小于 100")
		}
		return float32(v), nil
	}
	if err != nil || !(v >= min && v <= max) {
		return 0, fmt.Errorf("布局尺寸超出范围")
	}
	return float32(v), nil
}

// Parts describes only the visibility facts needed to validate a divider.
type Parts struct {
	Search, Diff, Commit, Waiting bool
}

func (r ResizeRequest) Change(old float32, parts Parts) (feature.PresentationSummary, feature.PresentationSummary, error) {
	v, err := r.size()
	if err == nil {
		switch r.Panel {
		case "search-results":
			if !parts.Search {
				err = fmt.Errorf("当前页面没有搜索结果分隔区")
			} else if parts.Waiting {
				err = fmt.Errorf("请等待搜索恢复完成")
			}
		case "diff-sides":
			if !parts.Diff {
				err = fmt.Errorf("当前页面没有可用的双栏 Diff")
			}
		case "commit-info":
			if !parts.Commit {
				err = fmt.Errorf("请先打开已载入的完整提交信息")
			}
		case "sidebar", "history", "files":
		default:
			err = fmt.Errorf("未知布局区域")
		}
	}
	if err != nil {
		return feature.PresentationSummary{}, feature.PresentationSummary{}, err
	}
	describe := func(size float32) feature.PresentationSummary {
		return feature.PresentationSummary{Kind: "layout-size", Field: r.Panel, Size: size}
	}
	return describe(old), describe(v), nil
}

func (r PanelRequest) Apply(before feature.PresentationSummary) feature.PresentationSummary {
	after := before
	after.Visible = *r.Visible
	switch r.Panel {
	case "details":
		after.DetailsVisible = after.Visible
		after.Focused = false
	case "files":
		after.FilesVisible = after.Visible
	}
	return after
}
func Top(before feature.PresentationSummary) (feature.PresentationSummary, feature.PresentationSummary) {
	before.Kind = "page-list-position"
	after := before
	after.Target, after.Size = 0, 0
	after.Serial++
	if before.Field == "todo" {
		after.Serial = 0
	}
	return before, after
}

// ListAccess describes whether the page's registered list can move.
type ListAccess struct{ Missing, Restoring, SearchPending, Bound bool }

func (v ListAccess) Disabled() string {
	if v.Missing || v.Restoring || v.SearchPending {
		return "请等待页面恢复完成"
	}
	if !v.Bound {
		return "当前页面没有可滚动的列表"
	}
	return ""
}

// The list is inspected only for an allowed plan. The move still runs
// at publication, when other fields may already have changed.
func (v ListAccess) Plan(read func() (feature.PresentationSummary, func())) (before, after feature.PresentationSummary, move func(), err error) {
	if reason := v.Disabled(); reason != "" {
		return before, after, nil, fmt.Errorf("%s", reason)
	}
	at, move := read()
	before, after = Top(at)
	return before, after, move, nil
}

// Resize validates the visible divider before updating its raw value. An
// inherited split remains unset when a different divider is changed.
func (r ResizeRequest) Resize(v *PaneSizes, parts Parts) (before, after feature.PresentationSummary, err error) {
	before, after, err = r.Change(v.Size(r.Panel), parts)
	if err != nil {
		return
	}
	switch r.Panel {
	case "search-results":
		v.PaneSplit = after.Size
	case "diff-sides":
		v.DiffSplit = after.Size
	case "commit-info":
		v.CommitInfoHeight = after.Size
	case "sidebar":
		v.Sidebar = after.Size
	case "history":
		v.History = after.Size
	case "files":
		v.Files = after.Size
	}
	return
}
