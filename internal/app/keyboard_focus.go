package app

import (
	"fmt"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/pagekind"
)

type keyboardRuntime struct {
	serial                         uint64
	pendingTarget, pendingIdentity string
	pending                        string
	err                            string
}
type UIFocusTarget struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Shortcut string `json:"shortcut,omitempty"`
	Disabled string `json:"disabledReason,omitempty"`
}
type UIFocusState struct {
	RequestSerial   uint64          `json:"requestSerial"`
	RequestedTarget string          `json:"requestedTarget,omitempty"`
	RestoringKey    string          `json:"restoringKey,omitempty"`
	Error           string          `json:"error,omitempty"`
	Key             string          `json:"key"`
	Region          string          `json:"region"`
	PendingKey      string          `json:"pendingKey"`
	Targets         []UIFocusTarget `json:"targets"`
}

var keyboardTargets = []struct{ id, label, shortcut string }{
	{"sidebar", "侧栏列表", "⌘1"}, {"history", "历史列表", "⌘2"}, {"files", "文件列表", "⌘3"}, {"content", "文本内容", "⌘4"}, {"history-search", "历史搜索", "⌘F"}, {"file-filter", "文件过滤", "⌘⇧F"}, {"sidebar-filter", "侧边栏过滤", ""},
	{"blame", "Blame 列表", "⌘2"}, {"search-results", "代码搜索结果", "⌘2"}, {"search-input", "代码搜索输入", "⌘F"}, {"search-context", "搜索上下文", "⌘4"},
}

func (a *App) workspaceModalOpen() bool {
	return a.palette || a.workspacePanelOpen()
}

// Navigation submitted from the palette may leave it after admission.
func (a *App) workspacePanelOpen() bool {
	return a.managementDestination() != "" || a.otherWorkspacePanelOpen()
}

func (a *App) otherWorkspacePanelOpen() bool {
	return a.commands.library.open || a.versionFiles.Open || a.themeEditor.Open || a.ssh.Open || a.actionView.open || a.diagnostic.open || a.diagnostic.detailOpen || a.updates.State.Open() || a.about.state.Open() || a.messageOpen || a.repoBrowser.open || a.chooseJob.Busy
}
func pageFocusKey(p *page, name string) string { return "page/" + p.id + "/" + name }
func (a *App) workspaceFocusKey(target string) (string, error) {
	if a.workspaceModalOpen() {
		return "", fmt.Errorf("请先关闭当前面板")
	}
	s := a.current()
	if s == nil || s.repo == nil {
		return "", fmt.Errorf("请先打开仓库")
	}
	if s.unavailable != nil {
		return "", fmt.Errorf("仓库暂不可用，请重试")
	}
	if s.current() == nil {
		return "", fmt.Errorf("没有可操作的页面")
	}
	if target == "sidebar" {
		return "repo/" + s.repo.Identity() + "/list", nil
	}
	if target == "sidebar-filter" {
		return pageFocusKey(s.current(), "sidebar"), nil
	}
	p := s.current()
	if p == nil || p.restorePending() {
		return "", fmt.Errorf("没有可操作的页面")
	}
	switch target {
	case "blame":
		if p.kind != pagekind.Blame {
			return "", fmt.Errorf("请先打开 Blame 页面")
		}
		return pageFocusKey(p, "blame-list"), nil
	case "search-results", "search-input", "search-context":
		if p.kind != pagekind.Search {
			return "", fmt.Errorf("请先打开代码搜索结果")
		}
		if target == "search-results" {
			return pageFocusKey(p, "match-list"), nil
		}
		if target == "search-input" {
			if len(p.searchSubset) > 0 {
				return "", fmt.Errorf("结果选集没有搜索输入")
			}
			return pageFocusKey(p, "query"), nil
		}
		if p.searchReading.lines == nil || p.searchReading.job.Busy || p.searchReading.job.Err != "" {
			return "", fmt.Errorf("请先加载搜索上下文")
		}
		return pageFocusKey(p, "search-context"), nil
	case "history", "history-search":
		if !p.hasCommitTable() {
			return "", fmt.Errorf("当前页面没有历史列表")
		}
		name := "history-list"
		if target == "history-search" {
			name = "query"
		}
		return pageFocusKey(p, name), nil
	case "files", "file-filter":
		if hasHistory(p) && p.commit.OID == "" {
			return "", fmt.Errorf("请先选择提交")
		}
		if p.kind == pagekind.Blame || p.kind == pagekind.Search || p.kind == pagekind.Tag || p.kind == pagekind.Artifact || p.loadingSnapshot {
			return "", fmt.Errorf("当前页面没有可操作的文件列表")
		}
		name := "file-list"
		if target == "file-filter" {
			name = "file-filter"
		}
		return pageFocusKey(p, name), nil
	case "content":
		if hasHistory(p) && p.commit.OID == "" {
			return "", fmt.Errorf("请先选择提交")
		}
		if p.fileJob.Busy || p.loadingSnapshot || p.largeFile || p.module != nil || len(p.files) == 0 || p.fileJob.Err != "" {
			return "", fmt.Errorf("请先打开文本内容")
		}
		if p.preview == 0 && p.hasDiff() {
			return pageFocusKey(p, "diff"), nil
		}
		if p.preview == 1 && p.hasSource() {
			return pageFocusKey(p, "code"), nil
		}
		return "", fmt.Errorf("此视图没有可聚焦的文本内容")
	}
	return "", fmt.Errorf("未知焦点区域：%s", target)
}
func focusRegion(key string) string {
	if !strings.HasPrefix(key, "page/") && !strings.HasPrefix(key, "repo/") {
		return ""
	}
	switch key[strings.LastIndex(key, "/")+1:] {
	case "list":
		return "sidebar"
	case "sidebar":
		return "sidebar-filter"
	case "history-list":
		return "history"
	case "file-list":
		return "files"
	case "diff", "code":
		return "content"
	case "query":
		return "history-search"
	case "file-filter":
		return "file-filter"
	case "blame-list":
		return "blame"
	case "match-list":
		return "search-results"
	case "search-context":
		return "search-context"
	}
	return ""
}
func (a *App) keyboardSnapshot() UIFocusState {
	out := UIFocusState{RequestSerial: a.keyboard.serial, RequestedTarget: a.keyboard.pendingTarget, Error: a.keyboard.err, Key: a.keyboardCurrent(), Region: focusRegion(a.keyboardContext()), PendingKey: a.keyboard.pending, Targets: []UIFocusTarget{}}
	if out.Region == "history-search" && a.current() != nil && a.current().current() != nil && a.current().current().kind == pagekind.Search {
		out.Region = "search-input"
	}
	if a.resume != nil {
		out.RestoringKey = a.resume.restoreFocus
	}
	for _, spec := range keyboardTargets {
		_, err := a.workspaceFocusKey(spec.id)
		reason := ""
		if err != nil {
			reason = a.tr(err.Error())
		}
		out.Targets = append(out.Targets, UIFocusTarget{spec.id, a.tr(spec.label), spec.shortcut, reason})
	}
	return out
}

func sidebarRowKey(r sideRow) string {
	return r.Group + ":" + r.Kind + ":" + r.Target + ":" + r.Path
}

// Compare the same key without formatting a temporary string per row.
// Match entire fields so names and paths containing colons remain valid.
func sidebarKeyMatches(r sideRow, key string) bool {
	if len(key) != len(r.Group)+len(r.Kind)+len(r.Target)+len(r.Path)+3 {
		return false
	}
	for _, field := range [...]string{r.Group, r.Kind, r.Target} {
		if !strings.HasPrefix(key, field) || key[len(field)] != ':' {
			return false
		}
		key = key[len(field)+1:]
	}
	return key == r.Path
}
func sidebarCursorIndex(rows []sideRow, key string) int {
	if key == "" || len(rows) == 0 {
		return -1
	}
	for i, row := range rows {
		if sidebarKeyMatches(row, key) {
			return i
		}
	}
	return 0
}
func (a *App) validateSidebarNavigation(args cmdexec.Args) error {
	if a.workspaceModalOpen() {
		return fmt.Errorf("请先关闭当前面板")
	}
	s := a.current()
	if a.closing || s == nil || s.current() == nil || args.Page != "" && args.Page != s.current().id || s.commandEpoch == 0 || s.repo == nil || s.unavailable != nil || args.Repository != "" && !a.catalogSessionMatches(s, args.Repository) {
		return fmt.Errorf("侧栏仓库已变化，请重新选择")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.sidebarProjectionToken(s) {
		return fmt.Errorf("侧栏视图已变化，请重新查询")
	}
	rows, _ := a.sidebarRowsSnapshot(s)
	key := args.Target
	if key == "" {
		if i := sidebarCursorIndex(rows, s.current().sidebar.Cursor()); i >= 0 {
			key = sidebarRowKey(rows[i])
		}
	}
	if args.Target == "" && (args.Direction == "next" || args.Direction == "previous") {
		return nil
	}
	for _, r := range rows {
		if sidebarRowKey(r) == key {
			if args.Direction == "activate" && !r.Header && !r.Folder && a.win == nil && a.uiPost == nil {
				return fmt.Errorf("此命令需要应用窗口")
			}
			return nil
		}
	}
	return fmt.Errorf("侧栏条目已不可见，请重新选择")
}

func (a *App) cancelKeyboardTransfer() {
	a.keyboard.clearPending()
	if a.resume != nil {
		a.resume.restoreFocus = ""
	}
}

func (k *keyboardRuntime) clearPending() {
	k.pending, k.pendingTarget, k.pendingIdentity = "", "", ""
}
