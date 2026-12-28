package search

import (
	"fmt"
	"strconv"
	"strings"
	"xggit/internal/pagekind"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/searchui"
	"xggit/internal/searchview"
	"xggit/internal/tablecolumns"
)

// Frame is what the application adds to draw a page.
type Frame struct {
	Revision string
	Document string // version of the results
	Typed    Query  // in the field, which may not have been searched for yet
	Records  []Record
	Panel    Panel
	Failed   *Query // the last search, when it failed
	NoRetry  bool
	Saving   bool // results are being exported

	// Values with the scene, the tokens, the fields' keys and what each read has
	// come to.
	Values         searchview.Values
	Style          searchview.Style
	Icons          []searchview.Icon
	Columns        tablecolumns.Columns
	ColumnsVersion uint64
	Split          float32
	Text           func(string) string
}

// Action is the command behind something the component reports. The application
// adds the page that has reported it.
type Action struct {
	Command   string
	Arguments ControlInput
}

// actions are the commands of the controls and menu items of a page by their keys.
type actions map[string]Action

func (v actions) control(label, icon, command string, args ControlInput, disabled, selected bool) searchview.Control {
	key := command + ":" + cmdkernel.Key(args)
	v[key] = Action{command, args}
	return searchview.Control{Key: key, Label: label, Tooltip: label, Icon: icon, Disabled: disabled, Selected: selected}
}

var labels = []struct{ key, text string }{{"↑↓ 选择 · ↵ 执行搜索", "↑↓ 选择 · ↵ 执行搜索"}, {"确认清除本仓库全部未收藏记录", "确认清除本仓库全部未收藏记录"}, {"没有匹配的记录", "没有匹配的记录"}, {"edit-search", "修改搜索词"}, {"open-records", "搜索记录"}, {"empty-help", "检查拼写或正则选项，也可以换个版本。"}, {"revision", "代码内容 @ "}, {"context", "搜索上下文"}, {"file", "文件"}, {"line", "行"}, {"text", "内容"}, {"results", "代码搜索结果"}, {"counts", "%d 个文件 · %d 行匹配"}, {"records", "搜索记录与收藏"}, {"no-records", "没有搜索记录"}, {"clear-record-filter", "清除搜索记录过滤"}, {"actions", "结果操作"}}

// View describes the page, and the commands of its controls by their keys.
func View(s State, f Frame) (searchview.Snapshot, map[string]Action) {
	orders := actions{}
	document := s.Document(searchview.DocumentValues{ID: f.Document, Revision: f.Revision})
	v := f.Values
	v.SelectedRow, v.Files, v.Ready = s.row, s.Files(), s.shown
	v.Stale = f.Typed != s.results.query
	v.RecordsOpen, v.Delivery = f.Panel.open, s.delivery
	v.ContextID, v.ContextReady = s.displayed().name(), s.Ready()

	s.describeControls(&v, f, orders)
	s.describeSelection(&v, f)
	s.describeSearch(&v, f, orders)
	lines, x, y := s.describeFile(&v, document)
	records := describeRecords(&v, f, orders)

	columns := tablecolumns.Of(f.Columns)
	reading := searchview.Reading{Version: s.version, LayoutVersion: f.ColumnsVersion, Position: s.position, ContextX: x, ContextY: y, Split: f.Split, Order: columns.Order, Widths: columns.Widths}
	texts := []searchview.Label{}
	for _, label := range labels {
		texts = append(texts, searchview.Label{Key: label.key, Text: f.Text(label.text)})
	}
	menu, choices := RowMenu(s, f)
	for key, action := range choices {
		orders[key] = action
	}
	return searchview.New(v, f.Style, document, reading, s.chosen.Sorted(), lines, records, menu, texts, f.Icons), orders
}

func (s State) describeControls(v *searchview.Values, f Frame, orders actions) {
	regexp := cmdexec.Bool(f.Typed.Regexp)
	v.Query.Value, v.Query.Label = f.Typed.Text, f.Text("代码搜索输入")
	v.RecordFilter.Value, v.RecordFilter.Label, v.RecordFilter.Placeholder = f.Panel.filter, f.Text("筛选搜索记录"), f.Text("筛选搜索记录…")
	v.Search = orders.control(f.Text("搜索"), "", "history.search", ControlInput{Kind: "code", Query: cmdexec.Text(f.Typed.Text), Regexp: regexp}, false, false)
	v.ClearQuery = orders.control(f.Text("清除代码搜索"), "close", "history.search", ControlInput{Kind: "code", Query: cmdexec.Text(""), Regexp: regexp}, false, false)
	v.ClearQuery.Scope = f.Typed.Text
	v.RegexpControl = orders.control(f.Text("正则表达式"), "", "search.input", ControlInput{Regexp: cmdexec.Bool(!f.Typed.Regexp)}, false, f.Typed.Regexp)
	v.RegexpControl.Caption = ".*"
	v.RegexpControl.Tooltip = f.Text("正则表达式（POSIX ERE）；提交与身份忽略大小写，代码变更区分大小写，版本代码正则忽略大小写")
	v.Records = orders.control(f.Text("搜索记录与收藏"), "clock", "layout.panel", ControlInput{Panel: "search-records", Visible: cmdexec.Bool(!f.Panel.open)}, false, f.Panel.open)

	last := len(s.results.hits) - 1
	v.Previous = orders.control(f.Text("上一个搜索结果"), "up", "search.navigate", ControlInput{Direction: "previous"}, last < 0 || s.row <= 0 || v.Loading, false)
	v.Next = orders.control(f.Text("下一个搜索结果"), "down", "search.navigate", ControlInput{Direction: "next"}, s.row >= last || v.Loading, false)
	v.Previous.Tooltip, v.Next.Tooltip = f.Text("上一个搜索结果 · ⇧F3"), f.Text("下一个搜索结果 · F3")
	v.OpenResults = orders.control(f.Text("所选结果在新标签页打开"), "new-tab", "results.open", ControlInput{}, s.chosen.Len() == 0 || v.Loading, false)
	for _, control := range []*searchview.Control{&v.Previous, &v.Next, &v.OpenResults} {
		control.Scope = v.SelectionToken
	}
}

func (s State) describeSelection(v *searchview.Values, f Frame) {
	n := s.chosen.Len()
	if n < 2 {
		return
	}
	files := s.Files()
	if n < len(s.results.hits) {
		paths := map[string]bool{}
		for _, hit := range s.MarkedMatches() {
			paths[hit.Path] = true
		}
		files = len(paths)
	}
	v.Selection = fmt.Sprintf(f.Text("已选 %d 行 · %d 个文件"), n, files)
	v.OpenResults.Tooltip += " · " + v.Selection
}

// describeSearch says which search the results come from, and why there are none.
func (s State) describeSearch(v *searchview.Values, f Frame, orders actions) {
	searched := s.results.query.Text
	if v.Stale && searched != "" {
		v.Applied = fmt.Sprintf(f.Text("当前结果来自「%s」"), searched)
	}
	if s.shown && !v.Loading && v.Error == "" && len(s.results.hits) == 0 && searched != "" && len(s.subset) == 0 {
		v.EmptyTitle = fmt.Sprintf(f.Text("此版本中没有找到「%s」"), searched)
		v.EmptyFocusKey = orders.control(f.Text("修改搜索词"), "", "ui.focus", ControlInput{Target: "search-input"}, v.Disabled, false).Key
	}
	if f.Failed == nil {
		return
	}
	label, failed := "重试", *f.Failed
	if failed != f.Typed {
		label = "重试原查询"
	}
	v.Retry = orders.control(f.Text(label), "", "page.query.retry", ControlInput{}, f.NoRetry, false)
	v.Retry.Tooltip = fmt.Sprintf(f.Text("重新执行「%s」"), failed.Text)
	if v.Error == "" {
		return
	}
	v.ErrorDetail = v.Error
	if failed.Regexp && strings.Contains(v.Error, "brackets ([ ]) not balanced") {
		v.Error = fmt.Sprintf(f.Text("正则表达式「%s」的方括号不匹配"), failed.Text)
	} else {
		v.Error = fmt.Sprintf(f.Text("查询「%s」失败"), failed.Text) + " · " + v.ErrorDetail
	}
}

// describeFile returns the lines around a match and how far they are scrolled.
func (s State) describeFile(v *searchview.Values, document searchview.Document) (rows []searchview.Row, x, y float32) {
	rows = []searchview.Row{}
	shown := s.displayed()
	x, y = s.file.x, s.file.y
	hit, ok := s.at(s.row)
	if shown.id != 0 {
		hit, ok = shown.hit, true
		x, y = shown.x, shown.y
		v.ContextLine = hit.Line
		for i := max(0, hit.Line-4); i < min(len(shown.lines), hit.Line+3); i++ {
			row := searchview.Row{Line: i + 1, Text: shown.lines[i]}
			if other, found := shown.found[row.Line]; found && other.Text == row.Text {
				row.Ranges = marks(other)
			}
			rows = append(rows, row)
		}
	}
	if ok {
		v.ContextPath, v.ContextTitle = hit.Path, fmt.Sprintf("%s:%d", hit.Path, hit.Line)
	}
	if row, ok := document.Row(s.row); ok && row.Path == v.ContextPath {
		v.ContextHint = row.Hint
	}
	return rows, x, y
}

func describeRecords(v *searchview.Values, f Frame, orders actions) []searchview.Record {
	records, recent := []searchview.Record{}, 0
	for _, r := range f.Records {
		if !r.Starred {
			recent++
		}
	}
	for _, starred := range []bool{true, false} {
		for _, r := range f.Records {
			kind, detail := f.Text(gitread.SearchKindLabel(r.Query.Kind)), r.Where(f.Text)
			if r.Starred != starred || !strings.Contains(strings.ToLower(kind+" "+r.Query.Kind+" "+r.Query.SearchLabel()+" "+detail), strings.ToLower(f.Panel.filter)) {
				continue
			}
			mode, label := "star", "收藏搜索"
			if starred {
				mode, label = "unstar", "取消收藏搜索"
			}
			records = append(records, searchview.Record{
				Key: r.ID, Title: kind + " · " + r.Query.SearchLabel(), Detail: detail,
				Replay: orders.control(f.Text("执行搜索：")+r.Query.SearchLabel(), "", "search.replay", ControlInput{Target: r.ID}, false, false),
				Star:   orders.control(f.Text(label), "star", "search.record.manage", ControlInput{Target: r.ID, Mode: mode}, false, starred),
				Delete: orders.control(f.Text("删除搜索记录"), "trash", "search.record.manage", ControlInput{Target: r.ID, Mode: "delete"}, false, false),
			})
		}
	}
	v.CanClearRecords = recent > 0
	v.ClearRecords = orders.control(fmt.Sprintf("%s (%d)", f.Text("清除未收藏记录"), recent), "", "search.record.manage", ControlInput{Mode: "clear-recent"}, recent == 0, false)
	v.ClearRecords.Scope = cmdkernel.Key(f.Records)
	return records
}

// RowMenu is the menu of the results as they are selected now. A disabled item has
// no command.
func RowMenu(s State, f Frame) ([]searchview.MenuItem, map[string]Action) {
	orders := actions{}
	busy, empty, none := f.Values.Loading, len(s.results.hits) == 0, s.chosen.Len() == 0
	scoped := func(label string) string {
		if n := s.chosen.Len(); n > 1 {
			return fmt.Sprintf("%s (%d)", label, n)
		}
		return label
	}
	item := func(label, command string, args ControlInput, disabled bool) searchview.MenuItem {
		control := orders.control(label, "", command, args, disabled, false)
		if disabled {
			delete(orders, control.Key)
		}
		return searchview.MenuItem{Key: control.Key, Label: label, Disabled: disabled}
	}
	export := func(label, mode, format string, disabled bool) searchview.MenuItem {
		return item(label, "results.export", ControlInput{Mode: mode, Format: format}, disabled || busy || f.Saving)
	}
	return []searchview.MenuItem{
		item(scoped(f.Text("所选结果在新标签页打开")), "results.open", ControlInput{}, none || busy),
		{Separator: true},
		export(f.Text("导出全部结果 · CSV…"), "all", "csv", empty),
		export(scoped(f.Text("导出所选结果 · CSV…")), "selected", "csv", none),
		export(f.Text("导出全部结果 · JSON…"), "all", "json", empty),
		export(scoped(f.Text("导出所选结果 · JSON…")), "selected", "json", none),
	}, orders
}

// Order is the command that an action of the component asks for. The view and
// the actions of its controls are those that the component has drawn.
func Order(view searchview.Snapshot, drawn map[string]Action, v searchui.Action) (Action, error) {
	if v.Source != "button" && v.Source != "menu" && v.Source != "shortcut" {
		return Action{}, fmt.Errorf("未知搜索事件来源")
	}
	switch v.Kind {
	case "control":
		action, ok := drawn[v.Key]
		if !ok {
			return Action{}, fmt.Errorf("搜索控件缺少正式命令")
		}
		return action, nil
	case "edit":
		args := ControlInput{Query: cmdexec.Text(v.Value)}
		switch v.Name {
		case "search-records":
			args.Target = v.Name
		case "query":
		default:
			return Action{}, fmt.Errorf("未知搜索输入")
		}
		return Action{"search.input", args}, nil
	case "submit":
		return Action{"history.search", ControlInput{Kind: "code", Query: cmdexec.Text(v.Value), Regexp: cmdexec.Bool(view.Values().RegexpControl.Selected)}}, nil
	case "records":
		return Action{"layout.panel", ControlInput{Panel: "search-records", Visible: cmdexec.Bool(v.Enabled)}}, nil
	case "open":
		return Action{"search.open", ControlInput{Path: v.Name, Line: v.Value}}, nil
	}
	return Action{}, fmt.Errorf("未知搜索语义意图")
}

// Selected is the command for a selection made in the table, and what the page
// has selected once it is done.
func Selected(p Page, v searchview.Selection) (Action, feature.SelectionSummary, error) {
	if v.Projection != p.List || v.Base != p.Selection || v.Source != "button" && v.Source != "menu" {
		return Action{}, feature.SelectionSummary{}, fmt.Errorf("搜索选择来源已变化")
	}
	if reason := p.Blocked(); reason != "" {
		return Action{}, feature.SelectionSummary{}, fmt.Errorf("%s", reason)
	}
	args := ControlInput{ProjectionToken: v.Projection, SelectionToken: v.Base, Mode: v.Mode, Path: v.Path, Reveal: cmdexec.Bool(false)}
	if v.Line > 0 {
		args.Line = strconv.Itoa(v.Line)
	}
	if v.Cursor > 0 {
		args.Cursor = strconv.Itoa(v.Cursor)
	}
	for _, span := range v.Ranges {
		args.Ranges = append(args.Ranges, cmdexec.SelectionRange{First: strconv.Itoa(span.First), Last: strconv.Itoa(span.Last), Operation: span.Operation})
	}
	row, rows, err := p.State.chosenBy(SelectRequest{Mode: args.Mode, Path: args.Path, Line: args.Line, ProjectionToken: args.ProjectionToken, Cursor: args.Cursor, Ranges: args.Ranges})
	if err != nil {
		return Action{}, feature.SelectionSummary{}, err
	}
	return Action{"search.select", args}, p.State.summary(p.Revision, row, rows), nil
}

// Arranged is the command for columns that were dragged into place, given the
// arrangement they were dragged from.
func Arranged(current tablecolumns.Columns, v searchui.Report) Action {
	args := feature.ColumnArguments(tablecolumns.Layout{Order: v.Order, Widths: v.Widths})
	return Action{"search.columns", ControlInput{ColumnOrder: args.ColumnOrder, ColumnWidths: args.ColumnWidths, Reset: args.Reset, ProjectionToken: feature.NewColumnsState(current).Token}}
}

// Divided is the command for the list and the file sharing the height anew.
func Divided(split float32) Action {
	return Action{"layout.resize", ControlInput{Panel: "search-results", Value: strconv.FormatFloat(float64(split), 'f', -1, 32)}}
}

// FormValues are what the forms of the commands of a page start with.
func (s State) FormValues() map[string]string {
	v := map[string]string{}
	if hit, ok := s.at(s.row); ok {
		v["path"], v["line"] = hit.Path, strconv.Itoa(hit.Line)
	}
	return v
}

// ControlInput carries only the choices this view can submit.
type ControlInput struct {
	cmdexec.Empty
	ColumnOrder     []string                 `json:"columnOrder,omitempty"`
	ColumnWidths    []cmdexec.ColumnWidth    `json:"columnWidths,omitempty"`
	Format          string                   `json:"format,omitempty"`
	Reset           *bool                    `json:"reset,omitempty"`
	Value           string                   `json:"value,omitempty"`
	Reveal          *bool                    `json:"reveal,omitempty"`
	Ranges          []cmdexec.SelectionRange `json:"ranges,omitempty"`
	Cursor          string                   `json:"cursor,omitempty"`
	ProjectionToken string                   `json:"projectionToken,omitempty"`
	SelectionToken  string                   `json:"selectionToken,omitempty"`
	Line            string                   `json:"line,omitempty"`
	Mode            string                   `json:"mode,omitempty"`
	Direction       string                   `json:"direction,omitempty"`
	Repository      string                   `json:"repository,omitempty"`
	Page            string                   `json:"page,omitempty"`
	Target          string                   `json:"target,omitempty"`
	Path            string                   `json:"path,omitempty"`
	Kind            string                   `json:"kind,omitempty"`
	Query           *string                  `json:"query,omitempty"`
	Panel           string                   `json:"panel,omitempty"`
	Visible         *bool                    `json:"visible,omitempty"`
	Regexp          *bool                    `json:"regexp,omitempty"`
}

func InputField(field string, v map[string]string, owner func() pagekind.List) bool {
	if field == "kind" && owner() == pagekind.Matches {
		return false
	}
	if field == "kind" || field == "regexp" {
		return v["target"] == "" || v["target"] == "text"
	}
	return true
}

func SelectionDefaults(v map[string]string, list pagekind.List, current func() (string, string)) {
	v["mode"] = "replace"
	if list == pagekind.Matches {
		v["projectionToken"], v["selectionToken"] = current()
	}
}
func RecordDefaults(v map[string]string, records []Record) {
	v["mode"], v["target"] = "star", ""
	if len(records) > 0 {
		v["target"] = records[0].ID
	}
}
func InitialKind(v map[string]string, kind pagekind.Kind) {
	if kind == pagekind.Search {
		v["kind"] = "code"
	}
}
