package app

import (
	"fmt"

	"sort"
	"strings"
	"xggit/internal/viewui"

	"github.com/egoist/mygo/ui"
	"xggit/internal/gitread"
)

func (a *App) view(c *ui.Context) {
	c.SetZoom(float32(interfaceZoom(a.prefs.InterfaceZoom)) / 100)
	a.bindDiagnosticServices(c)
	a.beginWorkspaceFrame()
	defer a.endWorkspaceFrame(c)
	if a.theme != nil {
		viewui.InstallTheme(c, *a.theme)
	}
	viewui.ConfigureHover(c, a.prefs.HoverModifier)
	a.registerGlobalShortcuts(c)
	a.shellView(c)
	a.commitMessageView(c)
	a.operationsView(c)
	a.diagnosticsView(c)
	a.paletteView(c)
	a.versionFilesView(c)
	a.updatesView(c)
	a.commandPanelView(c)
	a.commandLibraryView(c)
	a.sshOpenView(c)
	a.themeEditorView(c)
	a.managementView(c)
	a.repositoryBrowserView(c)
	a.aboutView(c)
	a.observeLogSoak(c)
}
func refLabel(s string) string {
	for _, prefix := range []string{"refs/heads/", "refs/remotes/", "refs/tags/"} {
		s = strings.TrimPrefix(s, prefix)
	}
	return s
}
func (a *App) buildSidebarRows(s *session, refs []gitread.Ref) []sideRow {
	var rows []sideRow
	add := func(label, kind, target, path string) {
		if !sidebarAllows(s, kind, target) {
			return
		}
		if s.current().sideFilter == "" || strings.Contains(strings.ToLower(label), strings.ToLower(s.current().sideFilter)) {
			rows = append(rows, sideRow{Label: label, Kind: kind, Target: target, Path: path})
		}
	}
	header := func(x string) { rows = append(rows, sideRow{Label: x, Header: true}) }
	if s.repo.Capability(gitread.CapWorkingTree).Available {
		add("未提交的改动", "working", "", "")
	}
	header("收藏")
	for _, b := range a.sortedBookmarks(s, "收藏") {
		add("★ "+b.Label, b.Kind, b.Target, b.Path)
	}
	header("最近")
	shown := 0
	for _, b := range a.sortedBookmarks(s, "最近") {
		before := len(rows)
		add(b.Label, b.Kind, b.Target, b.Path)
		if len(rows) > before {
			shown++
		}
		if shown >= 8 {
			break
		}
	}

	header("WORKTREES")
	names := worktreeDisplayNames(s.worktrees)
	for _, w := range sortedWorktrees(s) {
		prefix := ""
		if w.Path == s.repo.Path {
			prefix = "HEAD · "
		}
		label := names[w.Path]
		if branch := refLabel(w.Branch); branch != "" {
			label += " · " + branch
		}
		add(prefix+label, "worktree", w.Head, w.Path)
	}
	for _, group := range []struct{ kind, label string }{{"branch", "BRANCHES"}, {"remote", "REMOTES"}, {"tag", "TAGS"}} {
		if group.kind == "remote" {
			remotes := map[string][]gitread.Ref{}
			for _, r := range refs {
				if r.Kind == "remote" {
					name, _, _ := strings.Cut(strings.TrimPrefix(r.Name, "refs/remotes/"), "/")
					remotes[name] = append(remotes[name], r)
				}
			}
			names := make([]string, 0, len(remotes))
			for name := range remotes {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				header("REMOTE / " + name)
				for _, r := range remotes[name] {
					label := strings.TrimPrefix(refLabel(r.Name), name+"/")
					if s.current().hidden[r.Name] {
						label = "隐藏 · " + label
					} else if s.current().included[r.Name] {
						label = "✓ " + label
					}
					add(label, r.Kind, r.Name, "")
				}
			}
			continue
		}
		header(group.label)
		for _, r := range refs {
			if r.Kind != group.kind {
				continue
			}
			label := refLabel(r.Name)
			if s.current().hidden[r.Name] {
				label = "隐藏 · " + label
			} else if s.current().included[r.Name] {
				label = "✓ " + label
			}
			add(label, r.Kind, r.Name, "")
		}
	}
	header("STASHES")
	for _, st := range s.stashes {
		add(st.Name, "stash", st.OID, "")
	}

	header("SUBMODULES · 工作区 HEAD")
	for _, f := range sortedModules(s) {
		add(f.Path+" @ "+a.short(f.OID), "submodule", f.OID, f.Path)
	}

	if s.current().collapsed == nil {
		s.current().collapsed = map[string]bool{"最近": true, "BRANCHES": true, "TAGS": true, "REMOTES": true}
	}
	var grouped []sideRow
	for i := 0; i < len(rows); {
		if !rows[i].Header {
			grouped = append(grouped, rows[i])
			i++
			continue
		}
		end := i + 1
		for end < len(rows) && !rows[end].Header {
			end++
		}
		h := rows[i]
		h.Target = h.Label
		if strings.HasPrefix(h.Target, "REMOTE / ") {
			if _, ok := s.current().collapsed[h.Target]; !ok {
				s.current().collapsed[h.Target] = true
			}
		}
		if end == i+1 {
			i = end
			continue
		}
		arrow := "▾ "
		if sidebarClosed(s, h.Target) {
			arrow = "▸ "
		}
		h.Label = fmt.Sprintf("%s%s  %d", arrow, h.Label, end-i-1)
		grouped = append(grouped, h)
		if !sidebarClosed(s, h.Target) {
			grouped = append(grouped, rows[i+1:end]...)
		}
		i = end
	}
	return treeSideRows(grouped, s)
}

func historyScope(s *session, locale ...string) (string, string) {
	t := localeText(locale)
	p := s.current()
	if p != nil && !p.dynamicReferences() {
		label := t("固定目标")
		switch {
		case len(p.query.Exact) > 0:
			label = fmt.Sprintf(t("精确提交集 · %d"), len(p.query.Exact))
		case p.kind == "todo":
			label = t("Todo · 不按历史范围筛选")
		case p.kind == "working":
			label = t("未提交") + " · " + t(worktreeCommentScopeLabel(p.scope))
		case p.kind == "search":
			label = t("代码搜索结果")
		case p.kind == "blame":
			label = "Blame"
		case p.kind == "tag":
			label = t("标签对象")
			if p.rawGitObject() {
				label = t(p.objectLabel())
			}
		case p.kind == "compare":
			label = t("固定比较")
		case p.kind == "artifact":
			label = t("固定产物")
		default:
			label = t("固定起点")
		}
		target := p.sourceRev
		if (p.kind == "file" || target == "") && len(p.query.Tips) == 1 {
			target = p.query.Tips[0]
		}
		if target == "" {
			target = p.comparison.New
		}
		return label, strings.Join([]string{p.repo.Path, target, p.query.Path, t("此页使用固定目标，不改变历史分支范围")}, "\n")
	}
	label := t("全部引用")
	if s.current().referenceMode == "selected" {
		label = fmt.Sprintf(t("选定 %d 个引用"), len(s.current().included))
		if len(s.current().included) == 1 {
			for name := range s.current().included {
				label = refLabel(name)
			}
		}
	}
	if len(s.current().hidden) > 0 {
		label += fmt.Sprintf(t(" · 隐藏 %d"), len(s.current().hidden))
	}
	var names []string
	for name := range s.current().included {
		names = append(names, t("显示：")+refLabel(name))
	}
	for name := range s.current().hidden {
		names = append(names, t("隐藏：")+refLabel(name))
	}
	sort.Strings(names)
	names = append(names, t("隐藏仅移除该引用入口，共享历史和工作区 HEAD 仍可能显示。"))
	return label, strings.Join(names, "\n")
}

func comparisonIdentity(p *page) string {
	if p.comparison.Old == "" {
		return p.comparison.New
	}
	return p.comparison.Old + " → " + p.comparison.New
}

func jobErrorFor(c *ui.Context, j *job) string {
	if j.executor.SSH.Host != "" {
		if strings.Contains(j.err, "context deadline exceeded") {
			return tr(c, "SSH 读取超时；检查连接后重试")
		}
		if strings.Contains(j.err, gitread.ErrObjectUnavailable.Error()) {
			return tr(c, "远端对象不可用；补全远端对象后刷新重试，不会自动拉取")
		}
		if strings.Contains(j.err, gitread.ErrGitUnavailable.Error()) && !strings.Contains(j.err, gitread.ErrSSH.Error()) {
			return tr(c, "远端 Git 或 Python 不可用，或不支持必需的只读选项")
		}
	}
	return jobErrorLabel(c, j.err)
}
func jobErrorLabel(c *ui.Context, message string) string {
	if strings.Contains(message, gitread.ErrSSH.Error()) {
		lower := strings.ToLower(message)
		if strings.Contains(lower, "host key verification failed") || strings.Contains(lower, "remote host identification has changed") {
			return tr(c, "SSH 主机密钥未受信任或已变化；请先在终端确认主机记录")
		}
		if strings.Contains(lower, "permission denied") {
			return tr(c, "SSH 认证失败；检查已有 SSH 配置或代理密钥")
		}
		return tr(c, "SSH 连接或远端辅助程序失败；查看详情后重试")
	}
	if strings.Contains(message, "context deadline exceeded") {
		return tr(c, "读取超时；可缩小范围后刷新重试")
	}
	if strings.Contains(message, gitread.ErrLimit.Error()) {
		return tr(c, "内容超过读取上限；可缩小范围后刷新重试")
	}
	if strings.Contains(message, gitread.ErrGitUnavailable.Error()) {
		return tr(c, "找不到 Git，或 Git 不支持必需的只读选项；安装新版 Git 后重新打开仓库")
	}
	if strings.Contains(message, gitread.ErrObjectUnavailable.Error()) {
		return tr(c, "本地对象不可用；补全本地对象后刷新重试，不会自动联网")
	}
	return message
}
