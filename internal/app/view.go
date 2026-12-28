package app

// Native mount. Assemble the window frame and display the active scope, comparison and task
// errors.

import (
	"fmt"
	"sort"
	"strings"
	"xggit/internal/feature/discussion"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
	"xggit/internal/refname"
	"xggit/internal/viewui"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func (a *App) view(c *ui.Context) {
	c.SetZoom(float32(preferences.Zoom(a.prefs.InterfaceZoom)) / 100)
	a.bindClipboard(c)
	a.beginWorkspaceFrame()
	defer a.endWorkspaceFrame(c)
	if theme := a.colors.Theme(); theme != nil {
		viewui.InstallTheme(c, *theme)
	}
	viewui.ConfigureHover(c, a.prefs.HoverModifier)
	a.advanceHistoryWorkers(c)
	a.registerGlobalShortcuts(c)
	a.shellView(c)
	a.commitMessageView(c)
	a.operationsView(c)
	a.logsView(c)
	a.paletteView(c)
	a.versionsView(c)
	a.updatesView(c)
	a.commandPanelView(c)
	a.commandLibraryView(c)
	a.sshOpenView(c)
	a.themeEditorView(c)
	a.managementView(c)
	a.browseView(c)
	a.aboutView(c)
	a.observeLogSoak(c)
}
func historyScope(s *session, locale ...string) (string, string) {
	t := localeText(locale)
	p := s.current()
	if p != nil && !p.dynamicReferences() {
		label := t(p.Kind().Traits().Fixed)
		switch {
		case p.timeline.ExactCount() > 0:
			label = fmt.Sprintf(t("精确提交集 · %d"), p.timeline.ExactCount())
		case p.Kind() == pagekind.Working:
			label = t("未提交") + " · " + t(discussion.ScopeLabel(p.Scope()))
		case p.Kind() == pagekind.Tag && p.tagContent.Raw():
			label = t(p.tagContent.Label())
		}
		target := p.SourceRevision()
		if (p.Kind() == pagekind.File || target == "") && p.timeline.TipCount() == 1 {
			target = p.timeline.Tip(0)
		}
		if target == "" {
			target = p.Comparison().New
		}
		return label, strings.Join([]string{p.repo.Path, target, p.timeline.Criteria().Path, t("此页使用固定目标，不改变历史分支范围")}, "\n")
	}
	label := t("全部引用")
	if s.current().timeline.ReferenceMode() == "selected" {
		label = fmt.Sprintf(t("选定 %d 个引用"), s.current().timeline.IncludedCount())
		if s.current().timeline.IncludedCount() == 1 {
			for name := range s.current().timeline.Included() {
				label = refname.Label(name)
			}
		}
	}
	if s.current().timeline.HiddenCountRefs() > 0 {
		label += fmt.Sprintf(t(" · 隐藏 %d"), s.current().timeline.HiddenCountRefs())
	}
	var names []string
	for name := range s.current().timeline.Included() {
		names = append(names, t("显示：")+refname.Label(name))
	}
	for name := range s.current().timeline.Hidden() {
		names = append(names, t("隐藏：")+refname.Label(name))
	}
	sort.Strings(names)
	names = append(names, t("隐藏仅移除该引用入口，共享历史和工作区 HEAD 仍可能显示。"))
	return label, strings.Join(names, "\n")
}

func comparisonIdentity(p *page) string {
	if p.Comparison().Old == "" {
		return p.Comparison().New
	}
	return p.Comparison().Old + " → " + p.Comparison().New
}

func jobErrorFor(c *ui.Context, j *cmdexec.Slot) string {
	if j.Executor.SSH.Host != "" {
		if strings.Contains(j.Err, gitread.ErrGitNoLazyFetch.Error()) {
			return tr(c, "远端 Git 需要支持 --no-lazy-fetch（上游 Git 2.45 或更新），请在 SSH 连接中选择兼容的 Git 程序")
		}
		if strings.Contains(j.Err, "context deadline exceeded") {
			return tr(c, "SSH 读取超时；检查连接后重试")
		}
		if strings.Contains(j.Err, gitread.ErrObjectUnavailable.Error()) {
			return tr(c, "远端对象不可用；补全远端对象后刷新重试，不会自动拉取")
		}
		if strings.Contains(j.Err, gitread.ErrGitUnavailable.Error()) && !strings.Contains(j.Err, gitread.ErrSSH.Error()) {
			return tr(c, "远端 Git 或 Python 不可用，或不支持必需的只读选项")
		}
	}
	return jobErrorLabel(c, j.Err)
}
func jobErrorLabel(c *ui.Context, message string) string {
	if strings.Contains(message, gitread.ErrGitNoLazyFetch.Error()) {
		return tr(c, "Git 需要支持 --no-lazy-fetch（上游 Git 2.45 或更新），请选择兼容的 Git 程序")
	}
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
