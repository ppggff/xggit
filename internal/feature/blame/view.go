package blame

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"xggit/internal/blameui"
	"xggit/internal/blameview"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/searchterm"
	"xggit/internal/tablecolumns"
)

// Frame is what the application adds to draw a page.
type Frame struct {
	Path, Revision string
	Document       string // version of the lines
	Error          string // of the last read
	// Values with the scene, the tokens and whether the page is ready.
	Values         blameview.Values
	Options        blameview.Options
	Columns        tablecolumns.Columns
	ColumnsVersion uint64
	Text           func(string) string
}

// Action is the command behind something the component reports. The application
// adds the page that has reported it.
type Action struct {
	Command   string
	Arguments ControlInput
}

var labels = []struct{ key, text string }{{"previous", "上一归因段"}, {"previous-tip", "上一归因段 · ⌥↑"}, {"next", "下一归因段"}, {"next-tip", "下一归因段 · ⌥↓"}, {"open", "定位归因"}, {"open-tip", "打开选中行的归因提交；也可双击或按回车"}, {"commit", "提交"}, {"author", "作者"}, {"line", "行"}, {"text", "内容"}, {"list", "Blame 列表"}, {"uncommitted", "未提交"}, {"open-commit", "定位到提交 · "}, {"search-author", "搜索作者"}, {"search-committer", "搜索提交者"}, {"author-prefix", "作者："}, {"committer-prefix", "\n提交者："}, {"missing", "未记录"}}

// View describes the page, and the commands of its menus by their keys.
func View(s State, f Frame) (blameview.Snapshot, map[string]Action) {
	row := s.row
	values := f.Values
	values.Selected, values.Delivery = row, s.delivery
	values.PreviousDisabled = row < 0 || s.GroupRow(-1) == row
	values.NextDisabled = len(s.content.lines) == 0 || s.GroupRow(1) == row
	line, ok := s.Selected()
	values.OpenDisabled = !ok || !Navigable(line.OID)

	columns := tablecolumns.Of(f.Columns)
	reading := blameview.Reading{Version: s.version, LayoutVersion: f.ColumnsVersion, Position: s.position, Order: columns.Order, Widths: columns.Widths}
	texts := []blameview.Label{{Key: "basename", Text: filepath.Base(f.Path)}, {Key: "error", Text: f.Error}}
	for _, label := range labels {
		texts = append(texts, blameview.Label{Key: label.key, Text: f.Text(label.text)})
	}
	menus, actions := s.menus(f)
	return blameview.New(values, f.Options, s.Document(blameview.DocumentValues{ID: f.Document, Path: f.Path, Revision: f.Revision}), reading, texts, menus), actions
}

func (s State) menus(f Frame) ([]blameview.PersonMenu, map[string]Action) {
	menus, actions := []blameview.PersonMenu{}, map[string]Action{}
	item := func(label, command string, args ControlInput, disabled bool) blameview.MenuItem {
		key := command + ":" + cmdkernel.Key(args)
		actions[key] = Action{command, args}
		return blameview.MenuItem{Key: key, Label: f.Text(label), Disabled: disabled}
	}
	seen := map[string]bool{}
	for _, line := range s.content.lines {
		for _, role := range []string{"author", "committer"} {
			key := personKey(line.OID, role)
			if seen[key] {
				continue
			}
			seen[key] = true
			name, email := line.Author, line.Email
			if role == "committer" {
				name, email = line.Committer, line.CommitterEmail
			}
			search := ControlInput{Kind: role, Query: cmdexec.Text(searchterm.Identity(name, email)), Name: name}
			here, apart := search, search
			here.Mode, apart.Mode = "current", "new"
			menus = append(menus, blameview.PersonMenu{Key: key, Items: []blameview.MenuItem{
				item("在当前页筛选此身份", "identity.search", here, true),
				item("在新标签页搜索此身份", "identity.search", apart, strings.TrimSpace(name+email) == ""),
				{Separator: true},
				item("复制姓名", "clipboard.copy", ControlInput{Kind: role + "-name", Target: line.OID}, name == ""),
				item("复制邮箱", "clipboard.copy", ControlInput{Kind: role + "-email", Target: line.OID}, email == ""),
			}})
		}
	}
	return menus, actions
}

// Order is the command that an action of the component asks for. One gesture
// asks for one command: opening a commit also selects its line. The view and the
// actions of its menus are those that the component has drawn.
func Order(f Frame, view blameview.Snapshot, actions map[string]Action, v blameui.Action) (Action, error) {
	if v.Source != "button" && v.Source != "menu" && v.Source != "shortcut" {
		return Action{}, fmt.Errorf("未知Blame事件来源")
	}
	var args ControlInput
	switch v.Kind {
	case "select", "open":
		if !holds(view.Document(), v) {
			return Action{}, fmt.Errorf("原Blame行不存在")
		}
		args.Line, args.Target = strconv.Itoa(v.Line), v.OID
		if v.Kind == "open" {
			return Action{"blame.open", args}, nil
		}
		args.ProjectionToken, args.SelectionToken, args.Reveal = f.Document, view.Values().SelectionToken, cmdexec.Bool(false)
		return Action{"blame.select", args}, nil
	case "previous-commit", "next-commit":
		args.ProjectionToken, args.SelectionToken, args.Direction = f.Document, view.Values().SelectionToken, v.Kind
		return Action{"blame.move", args}, nil
	case "menu":
		action, ok := actions[v.Key]
		if !ok {
			return Action{}, fmt.Errorf("Blame菜单缺少正式合同")
		}
		return action, nil
	}
	return Action{}, fmt.Errorf("未知Blame语义意图")
}

func holds(d blameview.Document, v blameui.Action) bool {
	for i := range d.Len() {
		if row, _ := d.Row(i); row.Line == v.Line && row.OID == v.OID {
			return true
		}
	}
	return false
}

// Arranged is the command for columns that were dragged into place, given the
// arrangement they were dragged from.
func Arranged(current tablecolumns.Columns, v blameui.Report) Action {
	args := feature.ColumnArguments(tablecolumns.Layout{Order: v.Order, Widths: v.Widths})
	return Action{"blame.columns", ControlInput{ColumnOrder: args.ColumnOrder, ColumnWidths: args.ColumnWidths, Reset: args.Reset, ProjectionToken: feature.NewColumnsState(current).Token}}
}

// ControlInput carries only the choices this view can submit.
type ControlInput struct {
	cmdexec.Empty
	ColumnOrder     []string              `json:"columnOrder,omitempty"`
	ColumnWidths    []cmdexec.ColumnWidth `json:"columnWidths,omitempty"`
	Reset           *bool                 `json:"reset,omitempty"`
	Reveal          *bool                 `json:"reveal,omitempty"`
	ProjectionToken string                `json:"projectionToken,omitempty"`
	SelectionToken  string                `json:"selectionToken,omitempty"`
	Line            string                `json:"line,omitempty"`
	Mode            string                `json:"mode,omitempty"`
	Name            string                `json:"name,omitempty"`
	Direction       string                `json:"direction,omitempty"`
	Repository      string                `json:"repository,omitempty"`
	Page            string                `json:"page,omitempty"`
	Target          string                `json:"target,omitempty"`
	Kind            string                `json:"kind,omitempty"`
	Query           *string               `json:"query,omitempty"`
}
