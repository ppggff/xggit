package app

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"xggit/internal/diagnostic"
	"xggit/internal/gitread"
	"xggit/internal/historyview"
	"xggit/internal/titlebar"
	"xggit/internal/updatecheck"
	"xggit/internal/workspacesnapshot"

	"github.com/egoist/mygo"
)

// Only reading preferences are copied back: editing settings must never replace
// navigation, bookmarks or pane sizes changed while the dialog is open.
type readingPrefs struct {
	// Retained for lossless v2 workspace round trips only. Never enables v3.
	LegacyAutomation      *bool `json:"AutomationEnabled,omitempty"`
	AutomationEnabled     *bool `json:"localCLIEnabled,omitempty"`
	CLIFeedback           *bool `json:"cliFeedback,omitempty"`
	CLIUsageRecording     *bool `json:"cliUsageRecording,omitempty"`
	AutomationContentRead *bool
	ActivityMotion        *bool
	AutoUpdateChecks      *bool `json:",omitempty"`
	ToolbarSlots          *int
	GitExecutable         string
	RecordOperations      bool
	Diagnostics           diagnostic.Config
	Font                  string
	FontSize              float32
	TabSize               int
	DiffContext           string
	DiffMarkerPosition    string   `json:",omitempty"`
	ListHoverDisabled     []string `json:",omitempty"`
	ShowWhitespace        bool
	Wrap                  bool
	SourceWrap            *bool `json:",omitempty"`
	BlameWrap             bool  `json:",omitempty"`
	SearchContextWrap     bool  `json:",omitempty"`
	MarkdownCodeWrap      bool  `json:",omitempty"`
	CommandOutputWrap     bool  `json:",omitempty"`
	Layout                int
	Theme                 string
	HoverModifier         string
	AvatarSource          string `json:",omitempty"`
	AvatarDirectory       string `json:",omitempty"`
	AvatarShape           string `json:",omitempty"`
	HashLength            int
	GraphLaneSpacing      int `json:",omitempty"`
	Language              string
	HistoryBatch          int
	AutoHistoryLimit      int
	autoLimitText         string

	AutoUpdateCheckIntervalHours int                                      `json:",omitempty"`
	Typefaces                    map[string]workspacesnapshot.AppTypeface `json:",omitzero"`
}

func settingsDraftFor(p prefs) readingPrefs {
	cfg := diagnostic.Defaults()
	if p.Diagnostics != nil {
		cfg = diagnostic.Normalize(*p.Diagnostics)
	}
	slots := titlebar.SlotCount(p.ToolbarSlots)
	motion := !p.ActivityMotionDisabled
	autoUpdateChecks := !p.AutoUpdateChecksDisabled
	automationEnabled := p.AutomationEnabled
	contentRead := p.AutomationContentRead
	draft := readingPrefs{AutomationEnabled: &automationEnabled, AutomationContentRead: &contentRead, ActivityMotion: &motion, ToolbarSlots: &slots, GitExecutable: p.GitExecutable, DiffContext: defaultDiffContext(p.DiffContext), DiffMarkerPosition: normalizedDiffMarkerPosition(p.DiffMarkerPosition), ShowWhitespace: p.ShowWhitespace, RecordOperations: !p.OperationsDisabled, Diagnostics: cfg, Font: p.Font, FontSize: p.FontSize, TabSize: p.TabSize, Wrap: p.Wrap, SourceWrap: p.SourceWrap, BlameWrap: p.BlameWrap, SearchContextWrap: p.SearchContextWrap, MarkdownCodeWrap: p.MarkdownCodeWrap, CommandOutputWrap: p.CommandOutputWrap, Layout: p.Layout, Theme: p.Theme, HoverModifier: p.HoverModifier, AvatarSource: normalizeAvatarSource(p.AvatarSource), AvatarDirectory: p.AvatarDirectory, AvatarShape: normalizeAvatarShape(p.AvatarShape), HashLength: p.HashLength, GraphLaneSpacing: historyview.NormalizeGraphLaneSpacing(p.GraphLaneSpacing), Language: language(p.Language), HistoryBatch: historyBatch(p.HistoryBatch), AutoHistoryLimit: autoHistoryLimit(p.AutoHistoryLimit)}
	draft.CLIFeedback = &p.CLIFeedback
	draft.CLIUsageRecording = &p.CLIUsageRecording
	draft.autoLimitText = autoLimitText(draft.AutoHistoryLimit, p.Language)
	draft.AutoUpdateChecks = &autoUpdateChecks
	draft.AutoUpdateCheckIntervalHours = updatecheck.Hours(p.AutoUpdateCheckIntervalHours)
	draft.Typefaces = normalizeInterfaceFonts(p.Typefaces)
	draft.ListHoverDisabled = append([]string{}, p.ListHoverDisabled...)
	return draft
}
func readingSettings(base prefs, d readingPrefs) prefs {
	if d.AutoUpdateChecks != nil {
		base.AutoUpdateChecksDisabled = !*d.AutoUpdateChecks
	}
	if d.AutoUpdateCheckIntervalHours != 0 {
		base.AutoUpdateCheckIntervalHours = updatecheck.Hours(d.AutoUpdateCheckIntervalHours)
	}
	if d.Typefaces != nil {
		base.Typefaces = normalizeInterfaceFonts(d.Typefaces)
	}
	if d.AutomationEnabled != nil {
		base.AutomationEnabled = *d.AutomationEnabled
		base.AutomationContentRead = base.AutomationEnabled
	}
	if d.CLIFeedback != nil {
		base.CLIFeedback = *d.CLIFeedback
	}
	if d.CLIUsageRecording != nil {
		base.CLIUsageRecording = *d.CLIUsageRecording
	}
	change := titlebar.Change{}
	if d.ActivityMotion != nil {
		change.SetMotion, change.Motion = true, *d.ActivityMotion
	}
	if d.ToolbarSlots != nil {
		change.SetSlots, change.Slots = true, titlebar.SlotCount(*d.ToolbarSlots)
	}
	configuration, _ := titlebar.Configure(titlebarConfiguration(base), change)
	base = withTitlebarConfiguration(base, configuration)
	base.OperationsDisabled = !d.RecordOperations
	cfg := diagnostic.Normalize(d.Diagnostics)
	base.Diagnostics = &cfg
	base.Font = strings.TrimSpace(d.Font)
	if base.Font == "" {
		base.Font = "monospace"
	}
	base.FontSize = max(9, min(30, d.FontSize))
	base.TabSize = max(1, min(16, d.TabSize))
	base.DiffContext = defaultDiffContext(d.DiffContext)
	if d.DiffMarkerPosition != "" {
		base.DiffMarkerPosition = normalizedDiffMarkerPosition(d.DiffMarkerPosition)
	}
	if d.ListHoverDisabled != nil {
		base.ListHoverDisabled = slices.Clone(d.ListHoverDisabled)
	}
	base.ShowWhitespace = d.ShowWhitespace
	base.Wrap = d.Wrap
	base.SourceWrap = d.SourceWrap
	base.BlameWrap = d.BlameWrap
	base.SearchContextWrap = d.SearchContextWrap
	base.MarkdownCodeWrap = d.MarkdownCodeWrap
	base.CommandOutputWrap = d.CommandOutputWrap
	base.Layout = d.Layout
	base.HashLength = hashLength(d.HashLength)
	if d.GraphLaneSpacing != 0 {
		base.GraphLaneSpacing = historyview.NormalizeGraphLaneSpacing(d.GraphLaneSpacing)
	}
	base.HistoryBatch = historyBatch(d.HistoryBatch)
	base.AutoHistoryLimit = autoHistoryLimit(d.AutoHistoryLimit)
	base.Theme = d.Theme
	base.HoverModifier = normalizeHoverModifier(d.HoverModifier)
	if d.AvatarSource != "" {
		base.AvatarSource, base.AvatarDirectory = normalizeAvatarSource(d.AvatarSource), strings.TrimSpace(d.AvatarDirectory)
	}
	if d.AvatarShape != "" {
		base.AvatarShape = normalizeAvatarShape(d.AvatarShape)
	}
	base.Language = language(d.Language)
	return base
}
func (a *App) syncReadingSettings() {
	a.reconcileAutomation()
	a.reconcileAutomaticUpdateChecks()
	if a.actions != nil {
		a.actions.SetEnabled(!a.prefs.OperationsDisabled)
	}
	if a.win != nil && a.prefs.Diagnostics != nil {
		diagnostic.Default.Configure(*a.prefs.Diagnostics)
	}
	a.refreshTheme()
	a.syncWindowBackground()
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
			out = append(out, historyCondition{"include:" + name, t("显示：") + refLabel(name)})
		}
		refs = nil
		for name := range p.hidden {
			refs = append(refs, name)
		}
		sort.Strings(refs)
		for _, name := range refs {
			out = append(out, historyCondition{"hide:" + name, t("隐藏：") + refLabel(name)})
		}
	}
	if p.query.Text != "" {
		label := t(p.query.Kind) + t("：") + p.query.SearchLabel()
		if p.query.Regexp {
			label = t("正则 · ") + label
		}
		out = append(out, historyCondition{"text", label})
	}
	if p.query.Path != "" && p.kind != "file" {
		out = append(out, historyCondition{"path", t("路径：") + p.query.Path})
	}
	if p.query.Since != "" {
		out = append(out, historyCondition{"since", t("起始：") + p.query.Since})
	}
	if p.query.Until != "" {
		out = append(out, historyCondition{"until", t("结束：") + p.query.Until})
	}
	filters := p.historyFilters
	if filters == nil {
		filters = p.query.Filters
	}
	for _, filter := range filters {
		data, _ := json.Marshal(filter)
		out = append(out, historyCondition{"filter:" + string(data), historyFilterLabel(filter, locale...)})
	}
	return out
}
func removeHistoryCondition(s *session, p *page, key string) {
	switch {
	case strings.HasPrefix(key, "filter:"):
		var f gitread.HistoryFilter
		if json.Unmarshal([]byte(strings.TrimPrefix(key, "filter:")), &f) == nil {
			p.historyFilters = withoutHistoryFilter(p.historyFilters, f)
			p.query.Filters = withoutHistoryFilter(p.query.Filters, f)
		}
	case strings.HasPrefix(key, "include:"):
		delete(p.included, strings.TrimPrefix(key, "include:"))
	case strings.HasPrefix(key, "hide:"):
		delete(p.hidden, strings.TrimPrefix(key, "hide:"))
	case key == "text":
		p.query.Text = ""
		if p.queryKind != "提交 ID / 引用" && p.queryKind != "版本代码" {
			p.queryText = ""
		}
	case key == "path":
		p.queryPath = ""
		p.query.Path = ""
	case key == "since":
		p.since = ""
		p.query.Since = ""
	case key == "until":
		p.until = ""
		p.query.Until = ""
	}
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
			included = append(included, refLabel(strings.TrimPrefix(condition.key, "include:")))
		case strings.HasPrefix(condition.key, "hide:"):
			hidden = append(hidden, refLabel(strings.TrimPrefix(condition.key, "hide:")))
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
