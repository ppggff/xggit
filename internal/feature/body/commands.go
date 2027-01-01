package body

import (
	"crypto/sha256"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diffreading"
	"xggit/internal/feature"
	"xggit/internal/gitread"

	"xggit/internal/filereading"
	"xggit/internal/preferences"
	"xggit/internal/viewstate"
)

// Page is the state of a document together with the facts it depends on.
type Page struct {
	Unavailable                                             string
	Window                                                  bool
	State                                                   State
	Path, Revision                                          string
	Preview                                                 int
	Restoring, Busy, PrimaryBusy, Markdown, Focused, Hidden bool
	ViewBlocked                                             string
	FittedZoom                                              float32
	DiffID, DefaultContext                                  string
	Options                                                 filereading.DiffOptions
}

// Host binds a single command to the page resolved at admission.
type Host interface {
	feature.Host
	FileSelection() SelectionHost
	Document() DocumentHost
	Place() (string, cmdkernel.Guard)
	CaptureBody() error
	BodyPage() Page
	PublishBody(*cmdexec.Execution, string, feature.PresentationSummary, feature.PresentationSummary, Update) bool
}

// SelectionHost resolves a list entry, hands off edits, and starts the read.
// A selection keeps this smaller capability only until its work is released.
type SelectionHost interface {
	FilePage(path string) FilePage
	HandoffFileInput() error
	BindFile() (*gitread.Binding, error)
	BeginFile(*cmdexec.Execution, *Selection) error
}

// DocumentHost serves the active reader and its find, goto and load requests.
type DocumentHost interface {
	ContentAccess() ContentStatus
	LoadMore(int)
	Reader(ReaderRequest, bool) (Reader, error)
	InstallReader(ReaderRequest, ReaderUpdate)
}

// Update tells the host which native deliveries accompany the state swap.
type Update struct {
	State                   State
	Preview                 int
	Show, Reveal, Configure bool
	Region                  int
	Direction, Edge         string
}

type Address struct {
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}
type ZoomRequest struct {
	Address
	Direction string `json:"direction,omitempty"`
	Value     string `json:"value,omitempty"`
}
type DiagramRequest struct {
	Address
	Target   string `json:"target,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Revision string `json:"revision,omitempty"`
}
type OutlineRequest struct {
	Address
	Visible *bool   `json:"visible,omitempty"`
	Query   *string `json:"query,omitempty"`
	Target  string  `json:"target,omitempty"`
}
type ViewRequest struct {
	Address
	Mode string `json:"mode,omitempty"`
}
type HunkRequest struct {
	Address
	Direction string `json:"direction,omitempty"`
}
type ContextRequest struct {
	Address
	Context         string `json:"context,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}
type ExpandRequest struct {
	Address
	Direction       string `json:"direction,omitempty"`
	Region          string `json:"region,omitempty"`
	Edge            string `json:"edge,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

type change struct {
	before, after feature.PresentationSummary
	update        Update
	kind          string
}
type plan func(Page) (change, error)
type intent struct {
	id     string
	plan   plan
	target feature.PresentationSummary
	guard  cmdkernel.Guard
	token  string
}

func prepare(h Host, id string, makePlan plan) (feature.Intent[Host], error) {
	if err := h.CaptureBody(); err != nil {
		return nil, err
	}
	p := h.BodyPage()
	c, err := makePlan(p)
	if err != nil {
		return nil, err
	}
	v := &intent{id: id, plan: makePlan, target: c.after}
	if c.update.Configure {
		v.token = p.DiffToken()
	}
	return v, nil
}

func (*intent) ReadsPage() {}
func (v *intent) Start(h Host) (feature.Start, error) {
	loc, g := h.Place()
	v.guard = g
	target := v.target
	return feature.ReadingStart(v.id, loc, g, feature.PresentationFact.Of(&target)), nil
}
func (v *intent) Apply(h Host, e *cmdexec.Execution) error {
	_, g := h.Place()
	if h.Closing() || !v.guard.Matches(g) {
		return fmt.Errorf("阅读目标已变化，请重新选择")
	}
	p := h.BodyPage()
	if v.token != "" && (p.Busy || p.Preview != 0 || p.DiffToken() != v.token) {
		return fmt.Errorf("Diff阅读目标已变化，请重新选择")
	}
	c, err := v.plan(p)
	if err != nil {
		return err
	}
	if v.target.Path != "" && (c.after.Path != v.target.Path || c.after.Revision != v.target.Revision) {
		return fmt.Errorf("阅读目标已变化，请重新选择")
	}
	if c.before == c.after {
		return nil
	}
	if !h.PublishBody(e, c.kind, c.before, c.after, c.update) {
		if c.update.Configure {
			return fmt.Errorf("Diff阅读操作已失效")
		}
		return fmt.Errorf("阅读操作已失效")
	}
	return nil
}

func (p Page) change(next State, describe func(State) feature.PresentationSummary) change {
	return change{before: describe(p.State), after: describe(next), update: Update{State: next}, kind: "reading.presentation.applied"}
}
func (p Page) Zoomed(r ZoomRequest) (change, error) {
	if p.Restoring {
		return change{}, errRestore
	}
	if p.State.image == "" || p.Preview != 2 || p.Busy || p.PrimaryBusy {
		return change{}, fmt.Errorf("请先打开图片预览")
	}
	scale := p.State.zoom
	if p.State.fit && (r.Direction == "in" || r.Direction == "out") && p.FittedZoom > 0 && viewstate.ValidCoordinate(float64(p.FittedZoom)) {
		scale = p.FittedZoom
	}
	next := p.State.WithZoom(p.State.zoom, false)
	switch r.Direction {
	case "fit":
		next.fit = true
	case "in":
		if scale >= 4 {
			next = p.State
		} else {
			next.zoom = max(.25, min(4, scale*1.25))
		}
	case "out":
		if scale <= .25 {
			next = p.State
		} else {
			next.zoom = min(4, max(.25, scale/1.25))
		}
	case "reset":
		next.zoom = 1
	case "set":
		n, err := strconv.ParseFloat(r.Value, 32)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < .25 || n > 4 {
			return change{}, fmt.Errorf("图片缩放须为 0.25 到 4")
		}
		next.zoom = float32(n)
	}
	if r.Direction != "set" && r.Value != "" {
		return change{}, fmt.Errorf("仅设置缩放时接受数值")
	}
	return p.change(next, func(s State) feature.PresentationSummary {
		return feature.PresentationSummary{Kind: "image", Path: p.Path, Revision: p.Revision, Zoom: s.zoom, ImageFit: s.fit}
	}), nil
}

var errRestore = fmt.Errorf("请等待页面恢复完成")
var errMarkdown = fmt.Errorf("请先打开 Markdown 预览")

func (p Page) DiagramChange(r DiagramRequest) (change, error) {
	if p.Restoring {
		return change{}, errRestore
	}
	if p.State.outline == nil || !p.Markdown || p.Preview != 2 {
		return change{}, errMarkdown
	}
	for _, d := range p.State.outline.source.Diagrams {
		if strconv.Itoa(d.Index) != r.Target {
			continue
		}
		if r.Revision != "" && r.Revision != d.Key {
			break
		}
		if r.Mode != "source" && r.Mode != "graph" {
			return change{}, fmt.Errorf("未知图表显示模式")
		}
		key := DiagramKey(d.Index, d.Key)
		if r.Mode == "source" && p.State.diagrams[key] != "source" && len(p.State.diagrams) >= 128 {
			return change{}, fmt.Errorf("图表阅读状态已达到128项，请先将其他图表切回图形")
		}
		return p.change(p.State.WithDiagram(key, r.Mode), func(s State) feature.PresentationSummary {
			return feature.PresentationSummary{Kind: "diagram-mode", Field: key, Value: s.Diagram(d.Index, d.Key), Path: p.Path, Revision: p.Revision}
		}), nil
	}
	return change{}, fmt.Errorf("图表内容已变化，请重新查询")
}
func (p Page) PanelChange(r OutlineRequest) (change, error) {
	if p.Restoring {
		return change{}, errRestore
	}
	o := p.State.outline
	if p.Preview != 2 || o == nil || !p.Markdown || !strings.EqualFold(filepath.Ext(p.Path), ".md") || p.Busy || p.PrimaryBusy {
		return change{}, errMarkdown
	}
	if r.Visible == nil && r.Query == nil && r.Target == "" {
		return change{}, fmt.Errorf("请指定目录显示、过滤或标题")
	}
	open, filter, target := o.open, o.filter, o.target
	if r.Visible != nil {
		open = *r.Visible
	}
	if r.Query != nil {
		filter = *r.Query
	}
	if r.Target != "" {
		n, err := strconv.Atoi(r.Target)
		found := false
		for _, heading := range o.source.Headings {
			if heading.Start == n {
				found = true
				break
			}
		}
		if err != nil || !found {
			return change{}, fmt.Errorf("标题已变化，请重新查询")
		}
		if r.Visible != nil && *r.Visible {
			return change{}, fmt.Errorf("跳转标题时目录将关闭")
		}
		target, open = n, false
	}
	c := p.change(p.State.WithPanel(open, filter, target), func(s State) feature.PresentationSummary {
		o := s.outline
		return feature.PresentationSummary{Kind: "markdown", Field: "filter", Bytes: len(o.filter), TextKey: fmt.Sprintf("%x", sha256.Sum256([]byte(o.filter))), Path: p.Path, Revision: p.Revision, Visible: o.open, HeadingCount: len(o.source.Headings), Target: o.target}
	})
	if r.Target != "" {
		c.kind = "reading.navigation.requested"
	}
	return c, nil
}
func (p Page) ViewChange(r ViewRequest) (change, error) {
	if p.Restoring {
		return change{}, errRestore
	}
	if p.ViewBlocked != "" {
		return change{}, fmt.Errorf("%s", p.ViewBlocked)
	}
	next := 0
	switch r.Mode {
	case "diff":
		if !p.State.model.HasPatch() {
			return change{}, fmt.Errorf("此文件没有可用的文本 Diff")
		}
	case "source":
		if !p.State.model.HasSource() {
			return change{}, fmt.Errorf("此文件没有可用的文本源码")
		}
		next = 1
	case "preview":
		if !p.State.CanPreview(p.Path, p.Markdown) {
			return change{}, fmt.Errorf("此文件没有可用的渲染预览")
		}
		next = 2
	}
	describe := func(mode int, hidden bool) feature.PresentationSummary {
		return feature.PresentationSummary{Kind: "file.view", DetailsVisible: !hidden, Focused: p.Focused, Value: []string{"diff", "source", "preview"}[min(max(mode, 0), 2)]}
	}
	return change{before: describe(p.Preview, p.Hidden), after: describe(next, false), kind: "reading.presentation.applied", update: Update{State: p.State, Show: true, Preview: next}}, nil
}
func (p Page) Hunk(r HunkRequest) (change, error) {
	if p.Restoring {
		return change{}, errRestore
	}
	if !p.State.model.HasPatch() || p.Preview != 0 || p.Busy || p.PrimaryBusy {
		return change{}, fmt.Errorf("请先打开文本 Diff")
	}
	pose := p.State.Reading()
	current, _ := p.State.model.CurrentHunk(pose, p.Options.Layout)
	next := current + 1
	if r.Direction == "previous" {
		next = max(0, current-1)
	}
	reading, err := p.State.model.PlanHunk(next, pose)
	if err != nil {
		return change{}, err
	}
	describe := func(i int) feature.PresentationSummary {
		return feature.PresentationSummary{Kind: "diff-navigation", Path: p.Path, Revision: p.Revision, Target: i}
	}
	return change{before: describe(current), after: describe(next), kind: "reading.navigation.requested", update: Update{State: p.State.WithReading(reading), Reveal: true}}, nil
}

func (s State) Diff() diffreading.State {
	return s.DiffAt(s.Reading())
}
func (p Page) DiffSummary(s diffreading.State) feature.PresentationSummary {
	context := s.EffectiveContext(p.DefaultContext)
	return feature.PresentationSummary{Kind: "diff-reading", Field: p.DiffID, Path: p.Path, Revision: p.Revision, Value: context, Visible: context == "full", TextKey: cmdkernel.Key(s), Target: len(s.Revealed)}
}
func (p Page) DiffToken() string { return p.DiffTokenAt(p.State.Reading()) }
func (p Page) diff(req diffreading.Request, token string, context bool) (change, error) {
	if !p.State.model.HasPatch() || p.Preview != 0 || p.Busy || p.Restoring {
		return change{}, fmt.Errorf("请先打开文本Diff并等待读取完成")
	}
	if token != "" && token != p.DiffToken() {
		return change{}, fmt.Errorf("Diff内容或展开状态已变化，请重新查询")
	}
	pose := p.State.Reading()
	derived, err := p.State.model.DiffView(pose, p.Options)
	if err != nil {
		return change{}, err
	}
	var regions []diffreading.Region
	for _, r := range derived.Regions {
		regions = append(regions, diffreading.Region{Start: r.Start, HiddenStart: r.HiddenStart, HiddenLines: r.HiddenLines})
	}
	if context && ValidContext(req.Context) == "" {
		return change{}, fmt.Errorf("无效的Diff上下文")
	}
	before := p.State.Diff()
	next, err := diffreading.Prepare(before, p.DefaultContext, regions, req)
	if err != nil {
		return change{}, err
	}
	pose.Diff.Revealed = next.Revealed
	start, _ := strconv.Atoi(req.Region)
	u := Update{State: p.State.WithContext(next.Context, next.Full).WithReading(pose), Configure: true}
	if req.Region != "" && req.Edge != "" {
		u.Region, u.Direction, u.Edge = start, req.Direction, req.Edge
	}
	return change{before: p.DiffSummary(before), after: p.DiffSummary(next), kind: "reading.diff.applied", update: u}, nil
}
func (p Page) ContextChange(r ContextRequest) (change, error) {
	return p.diff(diffreading.Request{Context: r.Context}, r.ProjectionToken, true)
}
func (p Page) Expansion(r ExpandRequest) (change, error) {
	return p.diff(diffreading.Request{Direction: r.Direction, Region: r.Region, Edge: r.Edge}, r.ProjectionToken, false)
}

const AvailableDiff feature.AvailabilityID = "diff-context"

const readerState feature.StateID = "reader"
const availableContent feature.AvailabilityID = "content"
const availableDiagnostic feature.AvailabilityID = "diagnostic"

func Feature() feature.Feature[Host] {
	target := feature.Parameter{Name: "target", Title: "文本区域", Type: "string", Required: true, Enum: []string{"source", "old", "new"}}
	boolean := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "boolean"}
	}

	str := func(name, title string, required bool) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: required}
	}
	choice := func(name, title string, values ...string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: true, Enum: values}
	}
	return feature.Feature[Host]{
		Name:  "body",
		Parts: []feature.Part{feature.NewPart("AppSavedPage", Restore), feature.NewPart("AppPageReading", RestorePreview)},
		Rules: []feature.Rule[Host]{{ID: feature.AvailablePresentation, Unavailable: documentUnavailable}, {ID: availableContent, First: true, Unavailable: func(h Host, _ feature.Question) string { return h.Document().ContentAccess().Reason() }}, {ID: AvailableDiff, Unavailable: func(h Host, _ feature.Question) string {
			// Availability needs no projection key or diff index.
			p := h.Document().ContentAccess()
			if !p.State.model.HasPatch() || p.Busy || p.Preview != 0 {
				return "请先打开文本 Diff"
			}
			return ""
		}}},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{ID: "file.load", Outcomes: feature.PageRead(), Title: "加载大文件", Action: "select-file", Needs: feature.NeedsPage, Async: true, Uncovered: true, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailablePresentation, State: feature.StateFileReading, Result: feature.ResultReading, Parameters: []feature.Parameter{str("repository", "仓库 ID", false), str("page", "页面 ID", false)}}, prepareLoad),
			feature.NewCommand(feature.Definition{ID: "file.select", Outcomes: feature.Publishes("file.selected").Reads(), Exports: feature.FileExports(), Title: "选择文件", Action: "select-file", Needs: feature.NeedsPage, Async: true, Admission: feature.AdmitResolved, Availability: feature.AvailableReading, State: feature.StateFileReading, Result: feature.ResultSelection, Parameters: []feature.Parameter{feature.From(str("path", "文件路径", true), feature.FromPath), str("repository", "仓库 ID", false), str("page", "页面 ID", false)}}, prepareSelect),
			feature.NewCommand(feature.Definition{ID: "reader.control", Outcomes: feature.Publishes("reader.changed"), Target: feature.TargetPolicy{Page: feature.CurrentIfOmitted, WhenPage: feature.ByPageScope, Subject: readerSubject}, Exports: feature.PageExports(), Title: "操作已加载的阅读区域", Action: "content-reading", ApplicationControl: true, Admission: feature.AdmitForeground, Availability: feature.AvailableBase, State: readerState, Result: feature.ResultReader, Parameters: []feature.Parameter{choice("scope", "阅读区域", "page", "diagnostic", "definition", "command-output"), choice("mode", "阅读操作", "find.open", "find.edit", "find.seed", "find.selection", "find", "find.move", "find.close", "find.all", "goto", "goto.apply", "goto.close", "folds.set"), str("folds", "折叠范围 JSON", false), str("target", "文本侧", false), str("source", "编辑器来源", false), str("repository", "仓库身份", false), str("page", "页面 ID", false), str("projectionToken", "阅读内容版本", false), str("query", "查找文本", false), str("line", "行[:列]", false), feature.Parameter{Name: "direction", Title: "匹配方向", Type: "string", Enum: []string{"next", "previous"}}, feature.Parameter{Name: "caseSensitive", Title: "区分大小写", Type: "boolean"}, feature.Parameter{Name: "wholeWord", Title: "全词匹配", Type: "boolean"}, feature.Parameter{Name: "regexp", Title: "正则表达式", Type: "boolean"}, feature.Parameter{Name: "inSelection", Title: "仅选中范围", Type: "boolean"}}}, prepareReader),
			feature.NewCommand(feature.Definition{ID: "content.find", Outcomes: feature.Publishes("reader.changed"), Title: "查找当前文件", Action: "content-reading", Needs: feature.NeedsPage, ApplicationControl: true, Admission: feature.AdmitForeground, Availability: availableContent, State: readerState, Result: feature.ResultReader, Parameters: []feature.Parameter{target, feature.Parameter{Name: "query", Title: "查找文本", Type: "string"}, boolean("caseSensitive", "区分大小写"), boolean("wholeWord", "全词匹配"), boolean("regexp", "正则表达式"), boolean("inSelection", "仅选中范围")}}, prepareContentFind),
			feature.NewCommand(feature.Definition{ID: "content.find.move", Outcomes: feature.Publishes("reader.changed"), Title: "移动文件内匹配", Action: "content-reading", Needs: feature.NeedsPage, ApplicationControl: true, Admission: feature.AdmitForeground, Availability: availableContent, State: readerState, Result: feature.ResultReader, Parameters: []feature.Parameter{target, feature.Parameter{Name: "direction", Title: "方向", Type: "string", Required: true, Enum: []string{"next", "previous"}}}}, prepareContentFindMove),
			feature.NewCommand(feature.Definition{ID: "content.find.close", Outcomes: feature.Publishes("reader.changed"), Title: "关闭文件内查找", Action: "content-reading", Needs: feature.NeedsPage, ApplicationControl: true, Admission: feature.AdmitForeground, Availability: availableContent, State: readerState, Result: feature.ResultReader, Parameters: []feature.Parameter{target}}, prepareContentFindClose),
			feature.NewCommand(feature.Definition{ID: "content.goto", Outcomes: feature.Publishes("reader.changed"), Title: "编辑跳行草稿", Action: "content-reading", Needs: feature.NeedsPage, ApplicationControl: true, Admission: feature.AdmitForeground, Availability: availableContent, State: readerState, Result: feature.ResultReader, Parameters: []feature.Parameter{target, feature.Parameter{Name: "line", Title: "行[:列]或相对行，留空不跳转", Type: "string"}}}, prepareContentGoto),
			feature.NewCommand(feature.Definition{ID: "content.goto.apply", Outcomes: feature.Publishes("reader.changed"), Title: "执行文件跳行", Action: "content-reading", Needs: feature.NeedsPage, ApplicationControl: true, Admission: feature.AdmitForeground, Availability: availableContent, State: readerState, Result: feature.ResultReader, Parameters: []feature.Parameter{target}}, prepareContentGotoApply),
			feature.NewCommand(feature.Definition{ID: "content.goto.close", Outcomes: feature.Publishes("reader.changed"), Title: "关闭文件跳行", Action: "content-reading", Needs: feature.NeedsPage, ApplicationControl: true, Admission: feature.AdmitForeground, Availability: availableContent, State: readerState, Result: feature.ResultReader, Parameters: []feature.Parameter{target}}, prepareContentGotoClose),
			feature.NewCommand(feature.Definition{ID: "diagnostics.find", Outcomes: feature.Publishes("reader.changed"), Title: "查找日志输出", Action: "diagnostics", ApplicationControl: true, Admission: feature.AdmitForeground, Availability: availableDiagnostic, State: feature.StateLog, Result: feature.ResultReader, Parameters: []feature.Parameter{feature.Parameter{Name: "query", Title: "查找文本", Type: "string"}, boolean("caseSensitive", "区分大小写"), boolean("wholeWord", "全词匹配"), boolean("regexp", "正则表达式"), boolean("inSelection", "仅选中范围")}}, prepareDiagnosticsFind),
			feature.NewCommand(feature.Definition{ID: "diagnostics.find.move", Outcomes: feature.Publishes("reader.changed"), Title: "上一个或下一个日志匹配", Action: "diagnostics", ApplicationControl: true, Admission: feature.AdmitForeground, Availability: availableDiagnostic, State: feature.StateLog, Result: feature.ResultReader, Parameters: []feature.Parameter{feature.Parameter{Name: "direction", Title: "方向", Type: "string", Required: true, Enum: []string{"next", "previous"}}}}, prepareDiagnosticsFindMove),
			feature.NewCommand(feature.Definition{ID: "diagnostics.find.close", Outcomes: feature.Publishes("reader.changed"), Title: "关闭日志输出查找", Action: "diagnostics", ApplicationControl: true, Admission: feature.AdmitForeground, Availability: availableDiagnostic, State: feature.StateLog, Result: feature.ResultReader, Parameters: []feature.Parameter{}}, prepareDiagnosticsFindClose),
			feature.NewCommand(feature.Definition{ID: "image.zoom", Outcomes: feature.Publishes("reading.presentation.applied"), Title: "图片缩放", Action: "layout", Parameters: []feature.Parameter{choice("direction", "缩放方式", "in", "out", "reset", "set", "fit"), str("value", "缩放比例", false), str("repository", "仓库 ID", false), str("page", "页面 ID", false)}, Needs: feature.NeedsPage, Uncovered: true, Admission: feature.AdmitResolved, Availability: feature.AvailablePresentation, State: feature.StateFileReading, Result: feature.ResultReading}, prepareZoom),
			feature.NewCommand(feature.Definition{ID: "markdown.toc", Outcomes: feature.Publishes("reading.presentation.applied", "reading.navigation.requested"), Title: "Markdown 目录", Action: "layout", Parameters: []feature.Parameter{feature.Parameter{Name: "visible", Title: "显示", Type: "boolean"}, str("query", "筛选标题", false), str("target", "标题位置", false), str("repository", "仓库 ID", false), str("page", "页面 ID", false)}, Needs: feature.NeedsPage, Uncovered: true, Admission: feature.AdmitResolved, Availability: feature.AvailablePresentation, State: feature.StateFileReading, Result: feature.ResultReading}, prepareOutline),
			feature.NewCommand(feature.Definition{ID: "markdown.diagram", Outcomes: feature.Publishes("reading.presentation.applied"), Title: "设置图表显示模式", Action: "layout", Parameters: []feature.Parameter{str("target", "图表块索引", true), choice("mode", "显示模式", "graph", "source"), str("revision", "图表内容摘要", false), str("repository", "仓库身份", false), str("page", "页面 ID", false)}, Needs: feature.NeedsPage, Uncovered: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateFileReading, Result: feature.ResultReading}, prepareDiagram),
			feature.NewCommand(feature.Definition{ID: "diff.context", Outcomes: feature.Publishes("reading.diff.applied"), Title: "Diff 上下文", Action: "layout", Parameters: []feature.Parameter{choice("context", "上下文行数", preferences.DiffContexts...), str("repository", "仓库身份", false), str("page", "页面 ID", false), str("projectionToken", "Diff 阅读版本", false)}, Needs: feature.NeedsPage, Uncovered: true, Admission: feature.AdmitResolved, Availability: AvailableDiff, State: feature.StateFileReading, Result: feature.ResultReading}, prepareContext),
			feature.NewCommand(feature.Definition{ID: "diff.expand", Outcomes: feature.Publishes("reading.diff.applied"), Title: "展开或折叠 Diff", Action: "layout", Parameters: []feature.Parameter{choice("direction", "展开方式", "up", "down", "all", "collapse"), str("region", "折叠段起点", false), feature.Parameter{Name: "edge", Title: "保持位置的代码侧", Type: "string", Enum: []string{"above", "below"}}, str("repository", "仓库身份", false), str("page", "页面 ID", false), str("projectionToken", "Diff 阅读版本", false)}, Needs: feature.NeedsPage, Uncovered: true, Admission: feature.AdmitResolved, Availability: AvailableDiff, State: feature.StateFileReading, Result: feature.ResultReading}, prepareExpand),
			feature.NewCommand(feature.Definition{ID: "diff.navigate", Outcomes: feature.Publishes("reading.navigation.requested"), Title: "跳转 Diff 改动", Action: "content-reading", Parameters: []feature.Parameter{choice("direction", "方向", "previous", "next"), str("repository", "仓库 ID", false), str("page", "页面 ID", false)}, Needs: feature.NeedsPage, Uncovered: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateFileReading, Result: feature.ResultReading}, prepareHunk),
			feature.NewCommand(feature.Definition{ID: "file.view", Outcomes: feature.Publishes("reading.presentation.applied"), Title: "切换文件视图", Action: "layout", Parameters: []feature.Parameter{choice("mode", "文件视图", "diff", "source", "preview"), str("repository", "仓库 ID", false), str("page", "页面 ID", false)}, Needs: feature.NeedsPage, Uncovered: true, Admission: feature.AdmitResolved, Availability: feature.AvailableReading, State: feature.StateFileReading, Result: feature.ResultReading}, prepareView),
		},
	}
}

func prepareZoom(h Host, r ZoomRequest) (feature.Intent[Host], error) {
	return prepare(h, "image.zoom", func(p Page) (change, error) { return p.Zoomed(r) })
}

func prepareOutline(h Host, r OutlineRequest) (feature.Intent[Host], error) {
	return prepare(h, "markdown.toc", func(p Page) (change, error) { return p.PanelChange(r) })
}

func prepareDiagram(h Host, r DiagramRequest) (feature.Intent[Host], error) {
	return prepare(h, "markdown.diagram", func(p Page) (change, error) { return p.DiagramChange(r) })
}

func prepareContext(h Host, r ContextRequest) (feature.Intent[Host], error) {
	return prepare(h, "diff.context", func(p Page) (change, error) { return p.ContextChange(r) })
}

func prepareExpand(h Host, r ExpandRequest) (feature.Intent[Host], error) {
	return prepare(h, "diff.expand", func(p Page) (change, error) { return p.Expansion(r) })
}

func prepareHunk(h Host, r HunkRequest) (feature.Intent[Host], error) {
	return prepare(h, "diff.navigate", func(p Page) (change, error) { return p.Hunk(r) })
}

func prepareView(h Host, r ViewRequest) (feature.Intent[Host], error) {
	return prepare(h, "file.view", func(p Page) (change, error) { return p.ViewChange(r) })
}

func documentUnavailable(h Host, q feature.Question) string {
	p := h.Document().ContentAccess()
	switch q.Command {
	case "image.zoom":
		if p.State.Image() == "" || p.Preview != 2 {
			return "请先打开图片预览"
		}
	case "markdown.toc":
		if p.State.Outline() == nil || !p.Markdown || p.Preview != 2 {
			return "请先打开 Markdown 预览"
		}
	case "file.load":
		return p.State.LoadDisabled(p.DocumentPath)
	}
	return ""
}

func readerSubject(p feature.CommandInput) feature.Subject {
	if p.Scope == "command-output" {
		return feature.CommandOutput
	}
	return feature.NoSubject
}
