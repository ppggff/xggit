package app

import (
	"fmt"
	"strconv"
	"xggit/internal/cmdexec"
)

func (a *App) layoutSize(panel string, p *page) float32 {
	switch panel {
	case "sidebar":
		return a.prefs.Sidebar
	case "history":
		return a.prefs.History
	case "files":
		return a.prefs.Files
	case "commit-info":
		return a.tabLayouts[p.kind].CommitInfoHeight
	case "search-results":
		if percent := a.tabLayouts[p.kind].PaneSplit; percent != 0 {
			return percent
		}
		return 60
	case "diff-sides":
		if percent := a.tabLayouts[p.kind].DiffSplit; percent != 0 {
			return percent
		}
		return 50
	}
	return 0
}

func sharedLayoutPanel(panel string) bool {
	return panel == "search-results" || panel == "diff-sides" || panel == "commit-info"
}

func layoutResizeValue(args cmdexec.Args) (float32, error) {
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
