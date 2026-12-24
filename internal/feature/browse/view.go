package browse

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
	"xggit/internal/gitread"
)

// Report is the window as callers of the application see it.
type Report struct {
	Ready            bool   `json:"ready"`
	MissingSelection bool   `json:"missingSelection,omitempty"`
	Target           string `json:"target,omitempty"`

	Catalog    string                        `json:"catalogDraft,omitempty"`
	Open       bool                          `json:"open"`
	Busy       bool                          `json:"busy"`
	Source     string                        `json:"source"`
	Path       string                        `json:"path"`
	Address    string                        `json:"address"`
	Query      string                        `json:"query"`
	Selected   string                        `json:"selected"`
	ShowHidden bool                          `json:"showHidden"`
	Sort       string                        `json:"sort"`
	History    []string                      `json:"history"`
	Names      []string                      `json:"names"`
	Entries    []gitread.RepositoryDirectory `json:"entries"`
	Error      string                        `json:"error,omitempty"`
	Token      string                        `json:"token,omitempty"`
}

func (c *Engine) Report(h Host) Report {
	s, slot := c.State, h.Slot()
	if !s.open {
		return Report{}
	}
	entries := s.visible(c.listing)
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name
	}
	target := c.target(h)
	if c.draftGone(h) {
		target = ""
	}
	return Report{Open: true, Ready: target != "", Target: target, MissingSelection: s.lost, Busy: slot.Busy, Source: s.source.id, Path: c.listing.path, Address: s.address, Query: s.query, Catalog: s.draft.Key,
		Selected: s.selected, ShowHidden: s.hidden, Sort: s.sortOrder(), History: c.visits(h), Entries: entries, Names: names, Error: slot.Err, Token: c.token(h)}
}

// The two inputs of the window.
const (
	addressInput = "browser/address"
	filterInput  = "browser/filter"
)

// Inputs are the text fields that the application follows.
func Inputs() []string { return []string{addressInput, filterInput} }

var (
	texts = []string{"恢复地址", "清除文件夹过滤", "没有可见的子文件夹", "所选文件夹已不可见，请重新选择", "使用当前目录", "打开当前目录", "选择当前目录", "返回上级", "当前目录", "↵ 进入目录", "打开仓库", "选择仓库目录", "位置", "前往", "刷新", "正在读取目录…", "取消", "打开", "选择", "没有匹配的文件夹", "文件夹", "显示隐藏文件夹", "隐藏文件夹"}
	// Icons are what the window shows besides.
	Icons = []string{"up", "forward", "refresh", "eye", "eye-off", "clock", "sort", "folder", "close"}
)

// Window draws the window. The caller has filled in its style.
func (c *Engine) Window(h Host, t func(string) string, values connectionview.Values, icons []connectionview.Icon) connectionview.Snapshot {
	r := c.Report(h)
	if c.draftGone(h) {
		r.Error = "仓库草稿已变化，请重新浏览"
	}
	values.Open, values.Busy, values.Error = r.Open, r.Busy, t(r.Error)
	values.Scene = fmt.Sprintf("repository-browser:%s:%d", h.Run(), c.State.session)
	values.DraftToken, values.RowsToken = r.Token, r.Token
	values.Selected, values.SelectionLost, values.Query = r.Selected, r.MissingSelection, r.Query
	values.BrowserShowHidden, values.BrowserPicking = r.ShowHidden, r.Catalog != ""
	values.OpenDisabled, values.BrowserTarget, values.BrowserPath = !r.Ready, r.Target, r.Path
	values.AddressPending = r.Address != r.Path
	values.FilterActive = strings.TrimSpace(r.Query) != ""
	values.BrowserCount = fmt.Sprintf(t("%d 个文件夹"), len(r.Entries))
	if values.FilterActive {
		values.BrowserCount = fmt.Sprintf(t("匹配 %d 个文件夹"), len(r.Entries))
	}
	if values.AddressPending && r.Path != "" {
		values.BrowserHint = t("仍在浏览") + " · " + r.Path
	}
	values.BrowserErrorDetail = r.Error
	if values.AddressPending && !isFolder(r.Address) {
		values.Error, values.AddressInvalid = t("仓库目录须为绝对路径"), true
		values.BrowserErrorDetail = values.Error
	} else if summary := summarize(r.Error); summary != "" {
		values.Error = t(summary)
	}

	fields := c.fields(h, t, r, values.Scene)
	for _, field := range fields {
		if field.Name == "sort" {
			values.BrowserOrder = caption(field)
		}
	}
	labels := map[string]string{}
	for _, key := range texts {
		labels[key] = t(key)
	}
	return connectionview.New(values, fields, c.rows(t, r), nil, nil, labels, icons)
}

// summarize says in short why a folder cannot be read.
func summarize(message string) string {
	switch {
	case strings.Contains(message, "no such file or directory"):
		return "目录不存在"
	case strings.Contains(message, "permission denied"):
		return "没有权限读取目录"
	case strings.Contains(message, "not a directory"):
		return "此路径不是目录"
	}
	return ""
}

func (c *Engine) fields(h Host, t func(string) string, r Report, scene string) []connectionview.Field {
	places := connectionview.Field{Name: "source", Kind: connectionview.MenuField, Accessible: t("仓库位置"), Value: r.Source}
	for _, s := range c.sources(h) {
		label := s.label
		if s.id == local {
			label = t("本地")
		}
		places.Choices = append(places.Choices, connectionview.Choice{Value: s.id, Label: label})
	}
	places.Caption = caption(places)
	if places.Caption == "" { // its profile has been removed
		places.Caption = c.State.source.server.Config().ID()
	}
	history := connectionview.Field{Name: "history", Kind: connectionview.MenuField, Caption: t("路径历史"), Choices: []connectionview.Choice{}}
	for _, folder := range r.History {
		history.Choices = append(history.Choices, connectionview.Choice{Value: folder, Label: folder, Disabled: folder == r.Path})
	}
	sort := connectionview.Field{Name: "sort", Kind: connectionview.MenuField, Caption: t("目录排序"), Value: r.Sort, Choices: []connectionview.Choice{
		{Value: "name-asc", Label: t("名称升序")}, {Value: "name-desc", Label: t("名称降序")},
		{Value: "modified-desc", Label: t("修改时间从新到旧")}, {Value: "modified-asc", Label: t("修改时间从旧到新")},
	}}
	return []connectionview.Field{
		places,
		{Name: "address", Kind: connectionview.TextField, Caption: t("仓库目录"), Placeholder: t("输入绝对路径"), Value: r.Address, InputKey: addressInput, Lifetime: scene},
		{Name: "filter", Kind: connectionview.TextField, Caption: t("按名称过滤文件夹"), Placeholder: t("按名称过滤文件夹"), Value: r.Query, InputKey: filterInput, Lifetime: scene},
		history, sort,
	}
}

// caption is the label of what a menu has chosen.
func caption(f connectionview.Field) string {
	i := slices.IndexFunc(f.Choices, func(c connectionview.Choice) bool { return c.Value == f.Value })
	if i < 0 {
		return ""
	}
	return f.Choices[i].Label
}

func (c *Engine) rows(t func(string) string, r Report) []connectionview.Row {
	rows := make([]connectionview.Row, 0, len(r.Entries)+1)
	if c.listing.hasParent() {
		rows = append(rows, connectionview.Row{ID: parent, Name: parent})
	}
	for _, entry := range r.Entries {
		kind, modified := t("文件夹"), "—"
		if entry.Symlink {
			kind = t("符号链接")
		}
		if entry.Modified != 0 {
			modified = time.Unix(entry.Modified, 0).Local().Format("2006-01-02 15:04")
		}
		rows = append(rows, connectionview.Row{ID: entry.Name, Name: entry.Name, Kind: kind, Modified: modified})
	}
	return rows
}

// Order is a command that a control asks for.
type Order struct {
	Command   string
	Arguments any
}

// Order says what a control of the window asks for. It is false when the window
// has changed since the control was drawn.
func (c *Engine) Order(h Host, frame connectionview.Snapshot, action connectionui.Action) (Order, bool, error) {
	v := frame.Values()
	if action.DraftToken != c.token(h) {
		return Order{}, false, nil
	}
	args := Request{Mode: action.Name, Token: action.DraftToken}
	switch {
	case action.Kind == connectionview.OpenBrowsedRepository:
		if v.OpenDisabled || v.Selected != c.State.selected {
			return Order{}, false, nil
		}
		if v.BrowserPicking {
			args.Mode = "choose"
			break
		}
		opening, ok := c.Opening(h)
		return Order{opening.Command, opening}, ok, nil
	case action.Kind == connectionview.BrowseFolder:
		args.Target = action.Value
	case action.Kind == connectionview.EditField && (action.Name == "address" || action.Name == "filter"):
		args.Value = action.Value
	case action.Kind == connectionview.EditField && action.Name == "source":
		args.Target = action.Value
	case action.Kind == connectionview.EditField && action.Name == "hidden":
		shown := action.Value == "true"
		args.Enabled = &shown
	default:
		return Order{}, false, fmt.Errorf("未知仓库浏览操作")
	}
	return Order{command, args}, true, nil
}
