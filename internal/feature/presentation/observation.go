package presentation

import (
	"xggit/internal/pagekind"
)

type PaneSizes struct {
	Sidebar, History, Files                float32
	CommitInfoHeight, PaneSplit, DiffSplit float32
}

func (v PaneSizes) Size(panel string) float32 {
	switch panel {
	case "sidebar":
		return v.Sidebar
	case "history":
		return v.History
	case "files":
		return v.Files
	case "commit-info":
		return v.CommitInfoHeight
	case "search-results":
		if percent := v.PaneSplit; percent != 0 {
			return percent
		}
		return 60
	case "diff-sides":
		if percent := v.DiffSplit; percent != 0 {
			return percent
		}
		return 50
	}
	return 0
}

type PageSplits struct{ Search, Todo, Diff, Info float32 }

func (v PaneSizes) Splits(kind pagekind.Kind, discussion float32) PageSplits {
	out := PageSplits{Todo: discussion}
	if kind == pagekind.Search {
		out.Search = v.Size("search-results")
	}
	if kind == pagekind.Todo {
		out.Todo = v.PaneSplit
	}
	if kind.Traits().Reading {
		out.Diff, out.Info = v.Size("diff-sides"), v.Size("commit-info")
	}
	return out
}
