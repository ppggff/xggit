package files

import (
	"encoding/json"
	"fmt"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/colors"
	"xggit/internal/filelist"
	"xggit/internal/filetreeview"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

// Frame is what the application adds to draw the list.
type Frame struct {
	Target Target // the page, for the commands of the controls
	// Values with the scene, the tokens and whether the page is still restored.
	Values         filetreeview.Values
	Input          string // identifies the filter field
	Lifetime       string
	Read           string // why the last read of folders failed
	Columns        tablecolumns.Columns
	ColumnsVersion uint64
	Text           func(string) string
}

// Action is the command behind a control or an entry of a menu.
type Action struct {
	Command   string
	Arguments json.RawMessage
}

// Actions collects the commands of what is drawn, by their keys.
type Actions map[string]Action

func (a Actions) Item(label, command string, args any, disabled, checked bool) filetreeview.MenuItem {
	var raw json.RawMessage
	if v, ok := args.(cmdexec.Payload); ok {
		raw = cmdexec.EncodeArgs(v)
	} else {
		raw, _ = json.Marshal(args)
	}
	key := command + ":" + cmdkernel.Key(raw)
	if !disabled {
		a[key] = Action{command, raw}
	}
	return filetreeview.MenuItem{Key: key, Label: label, Disabled: disabled, Checked: checked}
}

func control(v filetreeview.MenuItem, tip, icon string) filetreeview.Control {
	return filetreeview.Control{Key: v.Key, Label: v.Label, Tooltip: tip, Icon: icon, Disabled: v.Disabled, Selected: v.Checked}
}

// View describes the list and its controls. The rows are apart, because they
// change less often.
func View(p Page, f Frame) (filetreeview.Values, Actions) {
	s, o, v, actions := p.State, p.State.options, f.Values, Actions{}
	chosen := s.Tree().Key(p.HighlightedPath)
	v.SelectionToken, v.CurrentPath = chosen, chosen
	v.Directory, v.TreeMode, v.Whole, v.Flat, v.Collapsed = s.directory != nil, p.Revision(), o.Whole(), o.Flat(), s.collapsed
	v.Expanded = s.open.Sorted()
	v.Input = p.field(f)
	p.hints(f, &v)

	all := func(expanded bool, mode string) Expansion {
		return Expansion{Repository: f.Target.Repository, Page: f.Target.Page, Tree: "files", Expanded: cmdexec.Bool(expanded), Mode: mode}
	}
	v.Clear = control(actions.Item(f.Text("清除文件过滤"), "files.filter", FilterRequest{Target: f.Target, Query: cmdexec.Text("")}, false, false), f.Text("清除文件过滤"), "close")
	scope, label, tip := "all", f.Text("查找整个提交"), f.Text("搜索整个提交的文件路径 · 回车；不会搜索代码内容")
	if o.Whole() {
		scope, label = "loaded", f.Text("返回目录浏览")
		tip = label
	}
	v.Scope = control(actions.Item(label, "files.scope", ScopeRequest{Target: f.Target, Scope: scope}, p.Reads, o.Whole()), tip, "search")
	expand := s.AllCollapsed() && !s.reading.Expand
	label, tip, icon := f.Text("折叠文件目录"), f.Text("折叠全部目录"), "collapse"
	if expand {
		label, tip, icon = f.Text("展开文件目录"), f.Text("展开全部目录"), "expand"
	}
	v.Toggle = control(actions.Item(label, "tree.expand", all(expand, ""), !s.HasFolders(), false), tip, icon)
	order := o.Order()
	choices := filelist.SortChoices()
	v.Arrange = make([]filetreeview.MenuItem, 0, 10+len(choices))
	v.Arrange = append(v.Arrange,
		actions.Item(f.Text("折叠全部目录"), "tree.expand", all(false, ""), false, false),
		actions.Item(f.Text("展开全部目录"), "tree.expand", all(true, ""), false, false),
		actions.Item(f.Text("展开已加载目录"), "tree.expand", all(true, "loaded"), false, false),
		actions.Item(f.Text("收起文件栏"), "layout.panel", panelInput{Repository: f.Target.Repository, Page: f.Target.Page, Panel: "files", Visible: cmdexec.Bool(false)}, false, false), filetreeview.MenuItem{Separator: true},
		actions.Item(f.Text("目录树"), "files.layout", LayoutRequest{Target: f.Target, Mode: "tree"}, false, !o.Flat()),
		actions.Item(f.Text("路径列表"), "files.layout", LayoutRequest{Target: f.Target, Mode: "list"}, false, o.Flat()), filetreeview.MenuItem{Separator: true},
	)
	for _, choice := range choices {
		args := SortRequest{Target: f.Target, Sort: choice.Value}
		v.Arrange = append(v.Arrange, actions.Item(f.Text(choice.Label), "files.sort", args, false, order.Sort == choice.Value))
	}
	v.Arrange = append(v.Arrange, filetreeview.MenuItem{Separator: true},
		actions.Item(f.Text("文件夹优先"), "files.sort", SortRequest{Target: f.Target, FoldersFirst: cmdexec.Bool(!order.FoldersFirst)}, o.Flat(), order.FoldersFirst))
	if p.Revision() && s.directory != nil {
		v.Error = f.Read
		if len(s.directory.failed) > 0 {
			v.Retry = control(actions.Item(f.Text("重试目录"), "tree.retry", RetryRequest{Repository: f.Target.Repository, Page: f.Target.Page}, false, false), f.Text("重试目录"), "")
		}
	}
	columns := tablecolumns.Of(f.Columns)
	v.Reading.Installed, v.Reading.Version, v.Reading.RevealSerial = s.place.Known, s.place.Version, s.place.Reveal
	v.Reading.Position, v.Reading.Anchor = s.place.Position, s.place.Anchor
	v.Reading.ColumnsVersion, v.Reading.ColumnOrder, v.Reading.ColumnWidths = f.ColumnsVersion, columns.Order, columns.Widths
	return v, actions
}

func (p Page) field(f Frame) filetreeview.Field {
	s, n := p.State, len(p.State.files)
	placeholder := fmt.Sprintf(f.Text("过滤 %d 个文件"), n)
	if s.partial {
		placeholder = f.Text("过滤已加载路径")
	} else if s.directory != nil {
		placeholder = f.Text("过滤已加载路径 · 回车搜索全部")
		if s.options.Whole() {
			placeholder = f.Text("过滤全部路径")
		}
	}
	v := filetreeview.Field{Key: f.Input, Lifetime: f.Lifetime, Value: s.options.Filter(), Label: f.Text("文件过滤"), Placeholder: placeholder, Short: fmt.Sprintf(f.Text("过滤 %d"), n), Minimal: f.Text("过滤"), Tooltip: f.Text("输入只过滤当前路径范围；回车或搜索图标查找整个提交的文件路径，不搜索代码内容")}
	if s.directory != nil || s.partial {
		v.Short = v.Minimal
	}
	return v
}

// hints says what is still missing from the list.
func (p Page) hints(f Frame, v *filetreeview.Values) {
	s := p.State
	switch {
	case s.partial && p.Counting:
		v.StatisticsHint = f.Text("正在读取完整改动文件清单…")
	case s.partial && !v.Loading:
		v.Error = f.Text("改动文件清单不完整，请刷新详情")
		if s.statistics != "" {
			v.Error += " · " + s.statistics
		}
	case p.Counting:
		v.StatisticsHint = f.Text("正在计算改动行数…")
	case !p.Revision() && len(s.files) > 0 && s.statistics != "":
		v.Error = f.Text("未能取得改动行数") + " · " + s.statistics
	}
}

// Look is how the application paints the rows.
type Look struct {
	Text   func(string) string
	Icon   func(path string) string
	Status func(status string, selected bool) ui.Color
}

// Rows describes the listed files and folders, and the longest numbers of added
// and deleted lines.
func Rows(p Page, look Look) (filetreeview.Snapshot, [2]string) {
	s, tree := p.State, p.State.Tree()
	var widest [2]string
	keys := tree.Keys()
	nodes := make([]filetreeview.Node, 0, len(keys))
	for _, key := range keys {
		path := Path(key)
		children, folder := tree.children[key]
		node := filetreeview.Node{Key: key, Label: tree.Label(key), Tooltip: path, Folder: folder, Children: children, Icon: "folder"}
		if file, ok := s.Listed(path); ok && !folder {
			node.PathHint = s.hints[path]
			file = p.Row(file)
			node.ShowStats = p.Numbered()
			node.Icon = look.Icon(path)
			status := file.Status
			if file.Mode == "160000" {
				node.Icon = "worktree"
				status = "submodule"
			}
			symbol, meaning := colors.Status(status)
			node.Status, node.StatusTooltip = symbol, look.Text(meaning)+" · "+file.Status
			node.StatusColor, node.SelectedStatusColor = look.Status(status, false), look.Status(status, true)
			node.AddedColor, node.SelectedAddedColor = look.Status("A", false), look.Status("A", true)
			node.DeletedColor, node.SelectedDeletedColor = look.Status("D", false), look.Status("D", true)
			if stats := file.Stats; stats != nil {
				node.Stats = filetreeview.Stats{Known: true, Binary: stats.Binary, Added: stats.Added, Deleted: stats.Deleted}
				for i, count := range []int{stats.Added, stats.Deleted} {
					if n := fmt.Sprintf([]string{"+%d", "−%d"}[i], count); count != 0 && len(n) > len(widest[i]) {
						widest[i] = n
					}
				}
			}
		}
		nodes = append(nodes, node)
	}
	return filetreeview.New(filetreeview.Values{}, slices.Clone(tree.roots), nodes, filetreeview.Style{}, nil, nil), widest
}

type panelInput struct {
	cmdexec.Empty
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Panel      string `json:"panel,omitempty"`
	Visible    *bool  `json:"visible,omitempty"`
}
