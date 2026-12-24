package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
)

func (a *App) repositoryBrowserView(c *ui.Context) {
	if !a.repoBrowser.open {
		return
	}
	if a.repoBrowserUI == nil {
		a.repoBrowserUI = connectionui.New()
	}
	frame := a.repositoryBrowserProjection(c)
	report := a.repoBrowserUI.Browser(c, frame)
	if err := a.consumeRepositoryBrowser(frame, report); err != nil {
		a.error = err.Error()
	}
}

func (a *App) repositoryBrowserProjection(c *ui.Context) connectionview.Snapshot {
	t := func(key string) string { return localize(c.Locale(), key) }
	state := a.repositoryBrowserState()
	var choices []connectionview.Choice
	selectedSource := t("本地")
	for _, source := range a.repositoryBrowserSources() {
		label := source.label
		if source.id == "local" {
			label = t("本地")
		}
		choices = append(choices, connectionview.Choice{Value: source.id, Label: label})
		if source.id == state.Source {
			selectedSource = label
		}
	}
	if a.repoBrowser.source != "local" && selectedSource == t("本地") {
		selectedSource = a.repoBrowser.cfg.ID()
	}
	canOpen := state.Ready
	if a.repoBrowser.catalog != nil && !a.catalogBrowserCurrent(a.repoBrowser.catalog) {
		canOpen = false
		state.Error = "仓库草稿已变化，请重新浏览"
	}
	scene := fmt.Sprintf("repository-browser:%s:%d", a.commandRun(), a.repoBrowser.session)
	values := connectionview.Values{Open: state.Open, Busy: state.Busy, Error: t(state.Error), Scene: scene, DraftToken: state.Token,
		RowsToken: state.Token, Selected: state.Selected, Style: a.connectionStyle(c), BrowserShowHidden: state.ShowHidden,
		BrowserPicking: state.Catalog != "", OpenDisabled: !canOpen}
	values.Query = state.Query
	values.BrowserPath = state.Path
	values.SelectionLost = state.MissingSelection
	values.AddressPending = state.Address != state.Path
	values.FilterActive = strings.TrimSpace(state.Query) != ""
	values.BrowserCount = fmt.Sprintf(t("%d 个文件夹"), len(state.Entries))
	if values.FilterActive {
		values.BrowserCount = fmt.Sprintf(t("匹配 %d 个文件夹"), len(state.Entries))
	}
	values.BrowserErrorDetail = state.Error
	if values.AddressPending && state.Path != "" {
		values.BrowserHint = t("仍在浏览") + " · " + state.Path
	}
	if values.AddressPending && (!filepath.IsAbs(state.Address) || strings.ContainsAny(state.Address, "\x00\r\n")) {
		values.Error = t("仓库目录须为绝对路径")
		values.AddressInvalid = true
		values.BrowserErrorDetail = values.Error
	} else if state.Error != "" {
		switch {
		case strings.Contains(state.Error, "no such file or directory"):
			values.Error = t("目录不存在")
		case strings.Contains(state.Error, "permission denied"):
			values.Error = t("没有权限读取目录")
		case strings.Contains(state.Error, "not a directory"):
			values.Error = t("此路径不是目录")
		}
	}
	values.BrowserTarget = state.Target
	fields := []connectionview.Field{
		{Name: "source", Kind: connectionview.MenuField, Caption: selectedSource, Accessible: t("仓库位置"), Value: state.Source, Choices: choices},
		{Name: "address", Kind: connectionview.TextField, Caption: t("仓库目录"), Placeholder: t("输入绝对路径"), Value: state.Address, InputKey: "browser/address", Lifetime: scene},
		{Name: "filter", Kind: connectionview.TextField, Caption: t("按名称过滤文件夹"), Placeholder: t("按名称过滤文件夹"), Value: state.Query, InputKey: "browser/filter", Lifetime: scene},
	}
	rows := make([]connectionview.Row, 0, len(state.Entries)+1)
	if a.repoBrowser.hasParent() {
		rows = append(rows, connectionview.Row{ID: "..", Name: ".."})
	}
	for _, entry := range state.Entries {
		kind := t("文件夹")
		if entry.Symlink {
			kind = t("符号链接")
		}
		modified := "—"
		if entry.Modified != 0 {
			modified = time.Unix(entry.Modified, 0).Local().Format("2006-01-02 15:04")
		}
		rows = append(rows, connectionview.Row{ID: entry.Name, Name: entry.Name, Kind: kind, Modified: modified})
	}
	history := make([]connectionview.Choice, 0, len(state.History))
	for _, directory := range state.History {
		history = append(history, connectionview.Choice{Value: directory, Label: directory, Disabled: directory == state.Path})
	}
	fields = append(fields,
		connectionview.Field{Name: "history", Kind: connectionview.MenuField, Caption: t("路径历史"), Choices: history},
		connectionview.Field{Name: "sort", Kind: connectionview.MenuField, Caption: t("目录排序"), Value: state.Sort, Choices: []connectionview.Choice{
			{Value: "name-asc", Label: t("名称升序")}, {Value: "name-desc", Label: t("名称降序")},
			{Value: "modified-desc", Label: t("修改时间从新到旧")}, {Value: "modified-asc", Label: t("修改时间从旧到新")},
		}},
	)
	for _, choice := range fields[4].Choices {
		if choice.Value == state.Sort {
			values.BrowserOrder = choice.Label
		}
	}
	labels := map[string]string{}
	for _, key := range []string{"恢复地址", "清除文件夹过滤", "没有可见的子文件夹", "所选文件夹已不可见，请重新选择", "使用当前目录", "打开当前目录", "选择当前目录", "返回上级", "当前目录", "↵ 进入目录", "打开仓库", "选择仓库目录", "位置", "前往", "刷新", "正在读取目录…", "取消", "打开", "选择", "没有匹配的文件夹", "文件夹", "显示隐藏文件夹", "隐藏文件夹"} {
		labels[key] = t(key)
	}
	var icons []connectionview.Icon
	for _, name := range []string{"up", "forward", "refresh", "eye", "eye-off", "clock", "sort", "folder", "close"} {
		icons = append(icons, connectionview.Icon{Name: name, Image: appIcons[name], Color: paletteIcon(c, name, a)})
	}
	return connectionview.New(values, fields, rows, nil, nil, labels, icons)
}

func (a *App) consumeRepositoryBrowser(frame connectionview.Snapshot, report connectionui.Report) error {
	v := frame.Values()
	if token := a.repositoryBrowserToken(); token == "" || token != v.DraftToken {
		return nil
	}
	for _, input := range report.Inputs {
		if input.Key == "browser/address" || input.Key == "browser/filter" {
			a.registerNativeInput(input.Key, input.Element)
		}
	}
	for _, action := range report.Actions {
		if action.Scene != v.Scene || action.DraftToken != a.repositoryBrowserToken() {
			return nil
		}
		id := "repo.browse"
		args := cmdexec.Args{Mode: action.Name, ProjectionToken: action.DraftToken}
		switch action.Kind {
		case connectionview.OpenBrowsedRepository:
			if v.OpenDisabled || v.Selected != a.repoBrowser.selected || v.BrowserPath != a.repoBrowser.directory.Path {
				return nil
			}
			if v.BrowserPicking {
				args.Mode = "choose"
			} else {
				var ready bool
				id, args, ready = a.repositoryBrowserOpenRequest()
				if !ready {
					return nil
				}
			}
		case connectionview.BrowseFolder:
			args.Target = action.Value
		case connectionview.EditField:
			switch action.Name {
			case "address", "filter":
				args.Value = action.Value
			case "source":
				args.Target = action.Value
			case "hidden":
				args.Enabled = cmdexec.Bool(action.Value == "true")
			default:
				return fmt.Errorf("未知仓库浏览操作")
			}
		default:
			return fmt.Errorf("未知仓库浏览操作")
		}
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: action.Source})
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
	}
	return nil
}
