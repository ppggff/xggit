package app

import (
	"fmt"
	"maps"
	"slices"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// Published state is separate from the native widget's mutable candidate.
// Every model writer (including restoration) advances the local revision.
type directoryExpansion struct {
	ui.Selection[string]
	revision uint64
}

func (s *directoryExpansion) Add(k string) {
	if !s.Has(k) {
		s.Selection.Add(k)
		s.revision++
	}
}
func (s *directoryExpansion) Remove(k string) {
	if s.Has(k) {
		s.Selection.Remove(k)
		s.revision++
	}
}
func (s *directoryExpansion) Clear() {
	if s.Len() > 0 {
		s.Selection.Clear()
		s.revision++
	}
}
func (s *directoryExpansion) clone() directoryExpansion {
	var out directoryExpansion
	for k := range s.All() {
		out.Add(k)
	}
	return out
}

func fileTreeToken(p *page) string {
	if p.commandInstance == 0 {
		historyProjection(p)
	}
	return fmt.Sprintf("tree:%d:%d:%d", p.commandInstance, p.treeProjection, p.openDirs.revision)
}

func fileDirectoryPaths(p *page, root string, recursive bool) []string {
	out := []string{}
	var walk func(string)
	walk = func(k string) {
		if _, ok := p.children[k]; !ok {
			return
		}
		out = append(out, k)
		if recursive {
			for _, child := range p.children[k] {
				walk(child)
			}
		}
	}
	walk(root)
	return out
}

type directoryChange struct {
	Target    string `json:"target"`
	Expanded  bool   `json:"expanded"`
	Recursive bool   `json:"recursive,omitempty"`
}
type resolvedDirectoryChange struct {
	target   string
	paths    []string
	expanded bool
}
type treeDirectoryIntent struct {
	changes          []resolvedDirectoryChange
	owner            *session
	page             *page
	paths            []string
	args             uiCommandArgs
	guard            cmdkernel.Guard
	comparison       gitread.Comparison
	mode, side       int
	scope, key       string
	selection        uint64
	read, all, retry bool
}

func directoryOf(e *uiCommandExecution) *treeDirectoryIntent { return valueOf[treeDirectoryIntent](e) }

func (a *App) resolveFileDirectoryExpansion(args uiCommandArgs) (*treeDirectoryIntent, error) {
	if len(args.TreeChanges) > 0 {
		if args.Tree != "files" || args.Expanded != nil || args.Target != "" || args.Mode != "" || args.Recursive != nil {
			return nil, fmt.Errorf("批量目录意图不能混合单项目标")
		}
		var result *treeDirectoryIntent
		covered := map[string]bool{}
		for _, change := range args.TreeChanges {
			check := args
			check.TreeChanges = nil
			check.Target = change.Target
			check.Expanded = uiBool(change.Expanded)
			check.Recursive = uiBool(change.Recursive)
			if check.Target == "" {
				return nil, fmt.Errorf("批量目录意图缺少路径")
			}
			v, err := a.resolveFileDirectoryExpansion(check)
			if err != nil {
				return nil, err
			}
			if result == nil {
				result = &treeDirectoryIntent{owner: v.owner, page: v.page}
			}
			for _, path := range v.paths {
				if covered[path] {
					return nil, fmt.Errorf("批量目录目标重叠")
				}
				covered[path] = true
			}
			result.changes = append(result.changes, resolvedDirectoryChange{target: change.Target, paths: v.paths, expanded: change.Expanded})
		}
		return result, nil
	}
	if args.Tree != "files" || args.Expanded == nil {
		return nil, fmt.Errorf("缺少正式文件目录合同")
	}
	s, p, err := a.commandOwnerPage(args, readingPage)
	if err != nil {
		return nil, err
	}
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if s.unavailable != nil {
		return nil, fmt.Errorf("仓库暂不可用，请重试")
	}
	v := &treeDirectoryIntent{owner: s, page: p}
	if args.Tree == "files" && (p.loadingSnapshot || p.detailJob.busy || p.detail.next.selected || p.restoreUnfinished() || p.detail.next.mode != nil) {
		return nil, fmt.Errorf("请等待读取完成")
	}
	if args.Target == "" {
		if args.Recursive != nil && *args.Recursive || args.ProjectionToken != "" {
			return nil, fmt.Errorf("请指定目录")
		}
		if args.Mode == "loaded" && (args.Tree != "files" || !*args.Expanded) {
			return nil, fmt.Errorf("已加载范围仅用于展开文件目录")
		}
		if args.Tree == "files" && *args.Expanded && args.Mode != "loaded" && p.directory != nil && !p.directory.fullLoaded && a.win == nil && a.uiPost == nil {
			return nil, fmt.Errorf("此命令需要应用窗口")
		}
		return v, nil
	}
	if args.Mode != "" {
		return nil, fmt.Errorf("指定目录不能与批量范围同时使用")
	}
	if err := validateReadingPath(args.Target); err != nil {
		return nil, err
	}
	if args.ProjectionToken != "" && args.ProjectionToken != fileTreeToken(p) {
		return nil, fmt.Errorf("目录视图已变化，请重新查询")
	}
	v.paths = fileDirectoryPaths(p, args.Target, args.Recursive != nil && *args.Recursive)
	if len(v.paths) == 0 || p.fileOptions.Flat() {
		return nil, fmt.Errorf("目录已不可见，请重新选择")
	}
	if *args.Expanded && p.directory != nil && !p.fileOptions.Whole() && a.win == nil && a.uiPost == nil {
		for _, dir := range v.paths {
			if _, loaded := p.directory.dirs[dir]; !loaded {
				return nil, fmt.Errorf("此命令需要应用窗口")
			}
		}
	}
	return v, nil
}

type UISidebarDirectory struct {
	Key      string `json:"key"`
	Expanded bool   `json:"expanded"`
}

func (p sidebarRowsProjection) directoryStates() []UISidebarDirectory {
	out := []UISidebarDirectory{}
	for _, row := range p.rows {
		if row.Header || row.Folder {
			out = append(out, UISidebarDirectory{Key: sidebarRowKey(row), Expanded: !p.view.closed(row.Target)})
		}
	}
	return out
}

type UIFileDirectory struct {
	Path     string `json:"path"`
	Expanded bool   `json:"expanded"`
	Loaded   bool   `json:"loaded"`
	Error    string `json:"error,omitempty"`
}

func fileDirectoriesState(p *page) []UIFileDirectory {
	keys := slices.Collect(maps.Keys(p.children))
	slices.Sort(keys)
	keys = keys[:min(256, len(keys))]
	out := make([]UIFileDirectory, 0, len(keys))
	for _, k := range keys {
		v := UIFileDirectory{Path: k, Expanded: p.openDirs.Has(k), Loaded: true}
		if p.directory != nil && !p.fileOptions.Whole() {
			_, v.Loaded = p.directory.dirs[k]
			v.Error = p.directory.failed[k]
		}
		out = append(out, v)
	}
	return out
}
