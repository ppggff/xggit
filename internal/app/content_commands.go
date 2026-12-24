package app

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/feature"
	"xggit/internal/feature/logs"
)

func contentCommandDefinitions() []commandDefinition {
	target := feature.Parameter{Name: "target", Title: "文本区域", Type: "string", Required: true, Enum: []string{"source", "old", "new"}}
	boolean := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "boolean"}
	}
	def := func(id string, handler commandHandler, admission feature.Admission, undo commandUndo, contract commandContract, title string, args ...feature.Parameter) commandDefinition {
		return commandDefinition{handler: handler, contract: contract, admission: admission, undo: undo, UICommandSpec: UICommandSpec{ID: "content." + id, Title: title, Parameters: append([]feature.Parameter{target}, args...)}, repository: true, page: true, action: "content-reading"}
	}
	return []commandDefinition{
		def("find", handleReader, feature.AdmitForeground, undoNone, contract(availableContent, stateReader, feature.ResultReader), "查找当前文件", feature.Parameter{Name: "query", Title: "查找文本", Type: "string"}, boolean("caseSensitive", "区分大小写"), boolean("wholeWord", "全词匹配"), boolean("regexp", "正则表达式"), boolean("inSelection", "仅选中范围")),
		def("find.move", handleReader, feature.AdmitForeground, undoNone, contract(availableContent, stateReader, feature.ResultReader), "移动文件内匹配", feature.Parameter{Name: "direction", Title: "方向", Type: "string", Required: true, Enum: []string{"next", "previous"}}),
		def("find.close", handleReader, feature.AdmitForeground, undoNone, contract(availableContent, stateReader, feature.ResultReader), "关闭文件内查找"),
		def("goto", handleReader, feature.AdmitForeground, undoNone, contract(availableContent, stateReader, feature.ResultReader), "编辑跳行草稿", feature.Parameter{Name: "line", Title: "行[:列]或相对行，留空不跳转", Type: "string"}),
		def("goto.apply", handleReader, feature.AdmitForeground, undoNone, contract(availableContent, stateReader, feature.ResultReader), "执行文件跳行"),
		def("goto.close", handleReader, feature.AdmitForeground, undoNone, contract(availableContent, stateReader, feature.ResultReader), "关闭文件跳行"),
	}
}

func contentAvailable(p *page) bool {
	return readingPage(p) && !detailTargetPending(p) && p.currentPath != "" && !p.detailsHidden && !p.restoreUnfinished() && !p.placePending() && !p.loadingSnapshot && p.fileJob.Err == "" && !p.fileJob.Busy && !p.detailJob.Busy && !historyReadReplacesDetail(p) && p.module == nil && !p.largeFile && (p.preview == 1 && p.hasSource() || p.preview == 0 && p.hasDiff())
}
func (a *App) contentCommandDisabled() string {
	if a.workspaceModalOpen() {
		return a.tr("请先关闭当前面板")
	}
	if a.current() == nil || !contentAvailable(a.current().current()) {
		return a.tr("请先打开已加载的文本源码或 Diff")
	}
	return ""
}

// No buffer text is returned. Positions are one-based; columnByte counts UTF-8
// bytes, matching MyGo Pos. Goto input columns count characters instead.
type UIContentPosition struct {
	Line       int `json:"line"`
	ColumnByte int `json:"columnByte"`
}
type UIContentGoTo struct {
	Open   bool               `json:"open"`
	Draft  string             `json:"draft"`
	Valid  bool               `json:"valid"`
	Target *UIContentPosition `json:"target,omitempty"`
}
type UIContentSide struct {
	Target     string             `json:"target"`
	Active     bool               `json:"active"`
	LineCount  int                `json:"lineCount"`
	Cursor     UIContentPosition  `json:"cursor"`
	Selections []editor.Selection `json:"selections"`
	FindScope  []editor.Selection `json:"findScope"`
	Find       logs.Find          `json:"find"`
	GoTo       UIContentGoTo      `json:"goto"`
}
type UIContentState struct {
	Sides []UIContentSide `json:"sides"`
}

func (a *App) contentUIState(p *page) *UIContentState {
	if !contentAvailable(p) {
		return nil
	}
	reading := p.fileBodyReadingValue()
	targets := []string{"source"}
	active := "source"
	if p.preview == 0 {
		targets = []string{"new"}
		active = "new"
		if a.effectiveReadingOptions(p).Layout == 0 {
			targets = []string{"old", "new"}
			if reading.Diff.OldActive {
				active = "old"
			}
		}
	}
	v := &UIContentState{Sides: make([]UIContentSide, 0, len(targets))}
	for _, target := range targets {
		view, err := p.body.ReaderView(target, reading)
		if err != nil {
			continue
		}
		r, pos := view.Reading, view.Cursor
		side := UIContentSide{Target: target, Active: target == active, LineCount: view.LineCount, Cursor: UIContentPosition{pos.Line + 1, pos.Col + 1}, Selections: r.Selections, FindScope: r.FindScope, Find: logs.Find{Open: r.FindOpen, Query: r.Find, CaseSensitive: r.CaseSensitive, WholeWord: r.WholeWord, Regexp: r.Regex, InSelection: r.InSelection, Current: -1}, GoTo: UIContentGoTo{Open: r.GoToOpen, Draft: r.GoToText}}
		if r.FindOpen {
			side.Find.Matches, side.Find.Current, side.Find.Error = view.Matches, view.Current, view.FindError
		}
		if pos, ok := view.GoTo, view.HasGoTo; ok {
			side.GoTo.Valid = true
			side.GoTo.Target = &UIContentPosition{pos.Line + 1, pos.Col + 1}
		}
		v.Sides = append(v.Sides, side)
	}
	return v
}
func (a *App) contentPanelValues(id string, panels ...*uiCommandPanel) {
	if !strings.HasPrefix(id, "content.") || a.current() == nil {
		return
	}
	v := a.contentUIState(a.current().current())
	if v == nil {
		return
	}
	for _, s := range v.Sides {
		if s.Active {
			p := &a.commands.panel
			if len(panels) > 0 {
				p = panels[0]
			}
			p.values["target"] = s.Target
			p.values["query"] = s.Find.Query
			p.values["line"] = s.GoTo.Draft
			p.values["direction"] = "next"
			p.values["caseSensitive"] = strconv.FormatBool(s.Find.CaseSensitive)
			p.values["wholeWord"] = strconv.FormatBool(s.Find.WholeWord)
			p.values["regexp"] = strconv.FormatBool(s.Find.Regexp)
			p.values["inSelection"] = strconv.FormatBool(s.Find.InSelection)
		}
	}
}
