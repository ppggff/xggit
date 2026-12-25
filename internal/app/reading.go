package app

import (
	"encoding/json"
	"sort"
	"strings"
	"xggit/internal/diagnostic"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/refname"

	"github.com/egoist/mygo"
)

func (a *App) syncReadingSettings() {
	a.reconcileAutomation()
	a.updates.Reschedule(a.updatesHost())
	if a.actions != nil {
		a.actions.SetEnabled(!a.prefs.OperationsDisabled)
	}
	if a.win != nil && a.prefs.Diagnostics != nil {
		diagnostic.Default.Configure(*a.prefs.Diagnostics)
	}
	a.refreshTheme()
	for _, session := range a.sessions.All() {
		for _, page := range session.pages.All() {
			a.configurePageDiff(page)
		}
	}
	a.navigator.dirty = true
	if a.win != nil {
		mygo.App.SetLocale(a.prefs.Language)
		if item := a.about.menuItem; item != nil {
			item.SetLabel(a.tr("关于 xggit"))
		}
		a.win.SetTitle(a.tr("xggit — 只读 Git 浏览器"))
	}
}

func sideGroupLabel(label string) string {
	for _, pair := range [][2]string{{"WORKTREES", "工作区"}, {"BRANCHES", "本地分支"}, {"REMOTE / ", "远程 / "}, {"TAGS", "标签"}, {"STASHES", "暂存栈"}, {"SUBMODULES · 工作区 HEAD", "子模块 · 工作区 HEAD"}} {
		label = strings.ReplaceAll(label, pair[0], pair[1])
	}
	return label
}

// Compress directory-only chains, retaining the final directory's real key.
// File identities and actions always use the original repository path.
func (p *page) compactTree() {
	p.treeLabels = map[string]string{}
	if p.fileOptions.Flat() {
		p.roots = nil
		p.children = map[string][]string{}
		for k := range p.fileMap {
			p.roots = append(p.roots, k)
			p.treeLabels[k] = k
		}
		sort.Strings(p.roots)
		return
	}
	var compact func(string, string) string
	compact = func(k, parent string) string {
		for len(p.children[k]) == 1 {
			child := p.children[k][0]
			if _, folder := p.children[child]; !folder {
				break
			}
			k = child
		}
		label := fileRowPath(k)
		if parent != "" {
			label = strings.TrimPrefix(label, parent+"/")
		}
		p.treeLabels[k] = label
		for i, child := range p.children[k] {
			p.children[k][i] = compact(child, k)
		}
		return k
	}
	for i, k := range p.roots {
		p.roots[i] = compact(k, "")
	}
}

type historyCondition struct{ key, label string }

func historyConditions(s *session, p *page, locale ...string) []historyCondition {
	t := localeText(locale)

	var out []historyCondition
	if p.dynamicReferences() {
		var refs []string
		for name := range p.included {
			refs = append(refs, name)
		}
		sort.Strings(refs)
		for _, name := range refs {
			out = append(out, historyCondition{"include:" + name, t("显示：") + refname.Label(name)})
		}
		refs = nil
		for name := range p.hidden {
			refs = append(refs, name)
		}
		sort.Strings(refs)
		for _, name := range refs {
			out = append(out, historyCondition{"hide:" + name, t("隐藏：") + refname.Label(name)})
		}
	}
	if p.query.Text != "" {
		label := t(gitread.SearchKindLabel(p.query.Kind)) + t("：") + p.query.SearchLabel()
		if p.query.Regexp {
			label = t("正则 · ") + label
		}
		out = append(out, historyCondition{"text", label})
	}
	if p.query.Path != "" && p.kind != pagekind.File {
		out = append(out, historyCondition{"path", t("路径：") + p.query.Path})
	}
	if p.query.Since != "" {
		out = append(out, historyCondition{"since", t("起始：") + p.query.Since})
	}
	if p.query.Until != "" {
		out = append(out, historyCondition{"until", t("结束：") + p.query.Until})
	}
	for _, filter := range p.query.Filters {
		data, _ := json.Marshal(filter)
		out = append(out, historyCondition{"filter:" + string(data), filter.Label(t)})
	}
	return out
}

// withoutHistoryConditions returns the query to read next. The applied one
// keeps describing the displayed list until that read succeeds.
func withoutHistoryConditions(p *page, q gitread.Query, keys ...string) gitread.Query {
	q = cloneUIQuery(q)
	for _, key := range keys {
		switch key {
		case "all":
			q.Text, q.Since, q.Until, q.Filters = "", "", "", nil
			if p.kind != pagekind.File {
				q.Path = ""
			}
		case "text":
			q.Text = ""
		case "path":
			q.Path = ""
		case "since":
			q.Since = ""
		case "until":
			q.Until = ""
		default:
			var f gitread.HistoryFilter
			if value, ok := strings.CutPrefix(key, "filter:"); ok && json.Unmarshal([]byte(value), &f) == nil {
				q.Filters = withoutHistoryFilter(q.Filters, f)
			}
		}
	}
	return q
}
func conditionReference(condition historyCondition) string {
	for _, prefix := range []string{"include:", "hide:"} {
		if strings.HasPrefix(condition.key, prefix) {
			return strings.TrimPrefix(condition.key, prefix)
		}
	}
	return ""
}

// Group reference verbs once; the menu retains a label for each removable condition.
func historyConditionsSummary(conditions []historyCondition, locale ...string) string {
	t := localeText(locale)

	var included, hidden, other []string
	for _, condition := range conditions {
		switch {
		case strings.HasPrefix(condition.key, "include:"):
			included = append(included, refname.Label(strings.TrimPrefix(condition.key, "include:")))
		case strings.HasPrefix(condition.key, "hide:"):
			hidden = append(hidden, refname.Label(strings.TrimPrefix(condition.key, "hide:")))
		default:
			other = append(other, condition.label)
		}
	}
	var groups []string
	if len(included) > 0 {
		groups = append(groups, t("引用：")+strings.Join(included, t("、")))
	}
	if len(hidden) > 0 {
		groups = append(groups, t("隐藏：")+strings.Join(hidden, t("、")))
	}
	return strings.Join(append(groups, other...), " · ")
}
