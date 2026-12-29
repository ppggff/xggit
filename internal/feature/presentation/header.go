package presentation

import (
	"xggit/internal/cmdexec"
	"xggit/internal/shellview"

	"github.com/egoist/mygo/ui"
)

// Header collects controls for a single frame. Only the detached view and
// registered commands survive the frame. The active repository and page
// are supplied by the host, independently of the ordered tab list.
type Header struct {
	Values                                               shellview.HeaderValues
	Current                                              cmdexec.Address
	HasOwner, HasPage, SidebarCollapsed                  bool
	CanToggleDetails, DetailsHidden, Maximized, CanReset bool
	Text                                                 func(string) string
	Color                                                func(string) ui.Color
	SVG                                                  func(string) *ui.SVG
	Bind                                                 func(key, id string, args []byte)
	repos                                                []shellview.Repository
	order                                                []shellview.Order
	toolbar                                              []shellview.Toolbar
	openMenu, themes, recent                             []shellview.MenuItem
}
type headerInput struct {
	cmdexec.Address
	Target   string `json:"target,omitempty"`
	Panel    string `json:"panel,omitempty"`
	Visible  *bool  `json:"visible,omitempty"`
	Expanded *bool  `json:"expanded,omitempty"`
}

func (h *Header) control(label, icon, id string, args headerInput, disabled bool) shellview.Control {
	data, argumentKey := cmdexec.EncodeControlArgs(args)
	key := id + ":" + argumentKey
	if !disabled {
		h.Bind(key, id, data)
	}
	color := h.Color(icon)
	return shellview.Control{Key: key, Label: h.Text(label), Tooltip: h.Text(label), Icon: icon, Color: color, Disabled: disabled}
}

func (h *Header) Repository(key, label, location, repository string, active bool) {
	desc := "关闭仓库"
	if active {
		desc = "关闭当前仓库"
		h.Values.Active = key
	}
	args := headerInput{Address: cmdexec.Address{Repository: repository}}
	closeTab := h.control(desc, "close", "repo.close", args, false)
	activate := h.control("", "", "repo.activate", args, false)
	h.repos = append(h.repos, shellview.Repository{Key: key, Title: label, Location: location, Activate: activate.Key, Close: closeTab})
}

func (h *Header) Source(id, label string, disabled bool) {
	item := h.control("", "", "catalog.activate", headerInput{Address: cmdexec.Address{Repository: id}}, disabled)
	item.Label = label
	h.openMenu = append(h.openMenu, shellview.MenuItem{Control: item})
}
func (h *Header) Position(id string, recent bool) {
	h.order = append(h.order, shellview.Order{ID: id, Recent: recent})
}
func (h *Header) ToolbarButton(id, icon, title, disabled string) {
	b := h.control("", icon, id, headerInput{}, disabled != "")
	b.Label = h.Text("快捷入口") + " · " + h.Text(title)
	b.Tooltip = h.Text(title)
	if disabled != "" {
		b.Tooltip += "\n" + disabled
	}

	h.toolbar = append(h.toolbar, shellview.Toolbar{ID: id, Control: b})
}
func (h *Header) Theme(id, name string, selected bool) {
	item := h.control("", "", "theme.select", headerInput{Target: id}, false)
	item.Label, item.Tooltip = name, name
	h.themes = append(h.themes, shellview.MenuItem{Control: item, Submenu: h.Text("主题"), Checked: selected})
}
func (h *Header) Recent(id, title string, disabled bool) {
	h.recent = append(h.recent, shellview.MenuItem{Control: h.control(title, "", id, headerInput{}, disabled)})
}

func (h *Header) actions(closeArgs headerInput) []shellview.MenuItem {
	menu := make([]shellview.MenuItem, 0, len(h.themes)+len(h.recent)+17)
	menu = append(menu, h.themes...)
	if h.CanReset {
		menu = append(menu, shellview.MenuItem{Control: h.control("恢复此类标签的默认布局", "", "layout.reset", headerInput{Address: h.Current}, false)})
	}
	menu = append(menu, shellview.MenuItem{Separator: true})
	if len(h.recent) > 0 {
		menu = append(menu, shellview.MenuItem{Control: shellview.Control{Label: h.Text("最近使用"), Disabled: true}})
		menu = append(menu, h.recent...)
		menu = append(menu, shellview.MenuItem{Separator: true}, shellview.MenuItem{Control: shellview.Control{Label: h.Text("全部功能"), Disabled: true}})
	}
	for _, entry := range []struct{ label, id string }{{"仓库 Todo 与讨论", "todo.open"}, {"仓库管理", "catalog.open"}, {"打开 SSH 仓库…", "repo.ssh.dialog"}, {"关闭当前仓库", "repo.close"}, {"", ""}, {"操作历史", "operations.open"}, {"诊断控制台", "diagnostics.open"}, {"命令与状态", "commands.open"}, {"命令库", "commands.library.open"}, {"", ""}, {"设置", "settings.open"}, {"版本与更新", "app.updates"}} {
		if entry.id == "" {
			menu = append(menu, shellview.MenuItem{Separator: true})
			continue
		}
		args := headerInput{}
		if entry.id == "todo.open" && h.HasOwner {
			args.Address = h.Current
		}
		if entry.id == "repo.close" {
			args = closeArgs
		}
		menu = append(menu, shellview.MenuItem{Control: h.control(entry.label, "", entry.id, args, (entry.id == "repo.close" || entry.id == "todo.open") && !h.HasOwner)})
	}

	return menu
}

// Build finishes the frame after the host supplies tabs, sources, shortcuts,
// themes and recent items, in display order.
func (h *Header) Build() shellview.Header {
	// Preserve the distinction between an installed empty roster/order
	// and the absence of a rendered header.
	if h.repos == nil {
		h.repos = []shellview.Repository{}
	}
	if h.order == nil {
		h.order = []shellview.Order{}
	}
	v := h.Values
	if h.Maximized {
		v.Toggle = h.control("还原布局", "restore-detail", "layout.detail", headerInput{Address: h.Current, Expanded: cmdexec.Bool(false)}, false)
	} else {
		label := "收起侧栏"
		if h.SidebarCollapsed {
			label = "显示侧栏"
		}
		v.Toggle = h.control(label, "panel", "layout.panel", headerInput{Panel: "sidebar", Visible: cmdexec.Bool(h.SidebarCollapsed)}, false)
	}
	closeArgs := headerInput{Address: cmdexec.Address{Repository: h.Current.Repository}}
	v.Close = h.control("关闭当前仓库", "close", "repo.close", closeArgs, !h.HasOwner)
	v.Open = h.control("打开", "plus", "repo.open", headerInput{}, false)
	v.Open.Tooltip = h.Text("打开仓库 · ⌘O")
	create := v.Open
	create.Label = h.Text("新增…")
	openMenu := make([]shellview.MenuItem, 1, len(h.openMenu)+1)
	openMenu[0].Control = create
	openMenu = append(openMenu, h.openMenu...)
	v.Navigate = h.control("快速跳转", "search", "navigation.open", headerInput{}, false)
	v.Navigate.Tooltip = h.Text("快速跳转 · ⌘K")
	detailLabel, args := "收起详情", headerInput{Panel: "details"}
	if h.HasPage {
		args.Address = h.Current
		args.Visible = cmdexec.Bool(h.DetailsHidden)
		if h.DetailsHidden {
			detailLabel = "显示详情"
		}
	}
	v.Details = h.control(detailLabel, "detail", "layout.panel", args, !h.CanToggleDetails)
	v.Menu = shellview.Control{Key: "app-menu", Label: h.Text("应用菜单"), Tooltip: h.Text("应用菜单"), Icon: "more", Color: h.Color("more")}
	menu := h.actions(closeArgs)
	icons := make([]shellview.Icon, 0, 14)
	for _, name := range []string{"panel", "restore-detail", "close", "plus", "search", "more", "folder", "diagnostics", "gear", "recent", "toc", "remote", "export", "detail"} {
		icons = append(icons, shellview.Icon{Name: name, SVG: h.SVG(name)})
	}
	labels := make([]shellview.Label, 0, 3)
	for _, entry := range []struct{ key, text string }{{"title", "仓库与应用工具栏"}, {"seam", "侧栏标题分隔线"}, {"recent", "最近使用"}} {
		labels = append(labels, shellview.Label{Key: entry.key, Text: h.Text(entry.text)})
	}

	return shellview.NewHeader(v, h.repos, h.order, h.toolbar, openMenu, menu, icons, labels)
}
