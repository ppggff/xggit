package detail

import (
	"fmt"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

type Host interface {
	feature.Host
	Place() (string, cmdkernel.Guard)
	DetailPage() Page
	CaptureDetail()
	BeginTransition(*cmdexec.Execution, *Transition, Reading, Reading) bool
	SetLayout(*cmdexec.Execution, State, feature.PresentationSummary, feature.PresentationSummary) bool
	MessageSource(MessageRequest) (Source, error)
	OpenMessage(*cmdexec.Execution, Opening) error
}

type Address struct {
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}
type ModeRequest struct {
	Address
	Mode string `json:"mode,omitempty"`
}
type SideRequest struct {
	Address
	Side string `json:"side,omitempty"`
}
type LayoutRequest struct {
	Address
	Expanded *bool `json:"expanded,omitempty"`
}
type MessageRequest struct {
	Address
	Target string `json:"target,omitempty"`
}

func Feature() feature.Feature[Host] {
	str := func(name, title string, required bool) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: required}
	}
	choice := func(name, title string, values ...string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: true, Enum: values}
	}
	params := func(first feature.Parameter) []feature.Parameter {
		return []feature.Parameter{first, str("repository", "仓库 ID", false), str("page", "页面 ID", false)}
	}
	return feature.Feature[Host]{Name: "detail",
		Parts: []feature.Part{feature.NewPart("AppSavedPage", Restore), feature.NewPart("AppPageReading", RestorePosition), feature.NewPart("AppSavedPanels", RestorePanel)},
		Rules: []feature.Rule[Host]{{ID: feature.AvailableReading, Unavailable: func(h Host, q feature.Question) string { return h.DetailPage().Conditions.Disabled(q.Command) }}},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{ID: "detail.mode", Outcomes: feature.Publishes("reading.applied", "reading.failed", "reading.requested").Reads(), Title: "切换详情模式", Action: "layout", Needs: feature.NeedsPage, Async: true, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailableReading, State: feature.StateFileReading, Result: feature.ResultReading, Parameters: params(choice("mode", "详情模式", "changes", "tree"))}, mode),
			feature.NewCommand(feature.Definition{ID: "file.side", Outcomes: feature.Publishes("reading.applied", "reading.failed", "reading.requested").Reads(), Title: "切换文件版本", Action: "select-file", Needs: feature.NeedsPage, Async: true, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailableReading, State: feature.StateFileReading, Result: feature.ResultReading, Parameters: params(choice("side", "文件版本", "new", "old", "worktree", "base", "ours", "theirs"))}, side),
			feature.NewCommand(feature.Definition{ID: "layout.detail", Outcomes: feature.Publishes("reading.presentation.applied"), Title: "详情放大或返回", Action: "layout", Needs: feature.NeedsPage, Uncovered: true, Admission: feature.AdmitResolved, Availability: feature.AvailableReading, State: feature.StateFileReading, Result: feature.ResultReading, Parameters: params(feature.Parameter{Name: "expanded", Title: "放大详情", Type: "boolean", Required: true})}, layout),
			feature.NewCommand(feature.Definition{ID: "message.open", Windows: feature.DismissCommandPanelAndLibrary, Outcomes: feature.Publishes("message.opened").Reads(), Target: feature.TargetPolicy{Page: feature.NamedPage}, ApplicationControl: true, Title: "完整提交信息", Action: "open-message", Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateCommandPanel, Result: feature.ResultAuxiliary, Parameters: []feature.Parameter{feature.From(str("target", "已读取的完整提交 ID", true), feature.FromCommit), str("repository", "仓库身份", false), str("page", "页面 ID", false)}}, openMessage),
		}}
}

// Position includes the complete applied source. A click can outlive the
// selection that created it even if the file name still looks the same.
type Position struct {
	Comparison                        gitread.Comparison
	Scope, Path, Revision, SourcePath string
	Mode, Side                        int
	Full                              bool
	Selection                         uint64
}

type Page struct {
	Conditions               Conditions
	State                    State
	Position                 Position
	PendingMode, PendingSide *int
	Preview                  int
	Unavailable              string
	Window                   bool
}

type Reading struct {
	Mode           string `json:"mode"`
	Side           string `json:"side"`
	Path           string `json:"path,omitempty"`
	SourceRevision string `json:"sourceRevision,omitempty"`
	SourcePath     string `json:"sourcePath,omitempty"`
	PendingMode    string `json:"pendingMode,omitempty"`
	PendingSide    string `json:"pendingSide,omitempty"`
}

var ReadingFact = cmdkernel.NewFact[Reading](310, "reading")

func ModeName(n int) string {
	if n == 1 {
		return "tree"
	}
	return "changes"
}
func SideName(scope string, n int) string {
	if scope == "conflicts" {
		return []string{"worktree", "base", "ours", "theirs"}[min(max(n, 0), 3)]
	}
	if n == 1 {
		return "old"
	}
	return "new"
}
func Sides(scope, old string) []string {
	if scope == "conflicts" {
		return []string{"worktree", "base", "ours", "theirs"}
	}
	if old != "" {
		return []string{"new", "old"}
	}
	return []string{}
}

func (p Position) Reading() Reading {
	return Reading{Mode: ModeName(p.Mode), Side: SideName(p.Scope, p.Side), Path: p.Path, SourceRevision: p.Revision, SourcePath: p.SourcePath}
}
func (p Page) Reading() Reading {
	r := p.Position.Reading()
	if p.PendingMode != nil {
		r.PendingMode = ModeName(*p.PendingMode)
	}
	if p.PendingSide != nil {
		r.PendingSide = SideName(p.Position.Scope, *p.PendingSide)
	}
	return r
}

// Transition leaves the installed target in place while another mode or
// side is being read. The page coordinates its own runtime wait slot.
type Transition struct {
	id                 string
	start              Position
	nextMode, nextSide int
	guard              cmdkernel.Guard
}

func (t *Transition) ModeChange() bool        { return t.id == "detail.mode" }
func (t *Transition) Mode() int               { return t.nextMode }
func (t *Transition) Side() int               { return t.nextSide }
func (t *Transition) Matches(p Position) bool { return t.start == p }

func mode(h Host, r ModeRequest) (feature.Intent[Host], error) {
	p := h.DetailPage()
	if p.Unavailable != "" {
		return nil, fmt.Errorf("%s", p.Unavailable)
	}
	if p.Conditions.Disabled("detail.mode") != "" {
		return nil, fmt.Errorf("%s", p.Conditions.Disabled("detail.mode"))
	}
	next := 0
	if r.Mode == "tree" {
		next = 1
	}
	return prepare(h, p, &Transition{id: "detail.mode", start: p.Position, nextMode: next, nextSide: p.Position.Side})
}
func side(h Host, r SideRequest) (feature.Intent[Host], error) {
	p := h.DetailPage()
	if p.Unavailable != "" {
		return nil, fmt.Errorf("%s", p.Unavailable)
	}
	if p.Conditions.Disabled("file.side") != "" {
		return nil, fmt.Errorf("%s", p.Conditions.Disabled("file.side"))
	}
	n := slices.Index(Sides(p.Position.Scope, p.Position.Comparison.Old), r.Side)
	if n < 0 {
		return nil, fmt.Errorf("当前文件不支持此版本")
	}
	return prepare(h, p, &Transition{id: "file.side", start: p.Position, nextMode: p.Position.Mode, nextSide: n})
}
func prepare(h Host, p Page, t *Transition) (feature.Intent[Host], error) {
	h.CaptureDetail()
	if !p.Window {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	return t, nil
}

func (*Transition) ReadsPage() {}
func (t *Transition) Start(h Host) (feature.Start, error) {
	location, g := h.Place()
	t.guard = g
	target := Reading{Mode: ModeName(t.nextMode), Side: SideName(t.start.Scope, t.nextSide), Path: t.start.Path}
	return feature.ReadingStart(t.id, location, g, ReadingFact.Of(&target)), nil
}
func (t *Transition) Apply(h Host, e *cmdexec.Execution) error {
	p := h.DetailPage()
	_, g := h.Place()
	if !t.Matches(p.Position) || !t.guard.Matches(g) {
		return fmt.Errorf("阅读目标已变化，请重新选择")
	}
	if t.nextMode == t.start.Mode && t.nextSide == t.start.Side {
		return nil
	}
	before := p.Reading()
	if t.ModeChange() {
		p.PendingMode = &t.nextMode
	} else {
		p.PendingSide = &t.nextSide
	}
	if !h.BeginTransition(e, t, before, p.Reading()) {
		return fmt.Errorf("阅读请求已失效")
	}
	return nil
}

type focusing struct {
	expanded bool
	guard    cmdkernel.Guard
	target   feature.PresentationSummary
}

func (s State) Layout(preview int) feature.PresentationSummary {
	return feature.PresentationSummary{Kind: "layout.detail", DetailsVisible: !s.hidden, Focused: s.focused, Value: []string{"diff", "source", "preview"}[min(max(preview, 0), 2)]}
}
func (s State) FocusedLayout(expanded bool) State { return s.WithHidden(false).WithFocused(expanded) }
func layout(h Host, r LayoutRequest) (feature.Intent[Host], error) {
	p := h.DetailPage()
	if p.Unavailable != "" {
		return nil, fmt.Errorf("%s", p.Unavailable)
	}
	h.CaptureDetail()
	if p.Conditions.Disabled("layout.detail") != "" {
		return nil, fmt.Errorf("%s", p.Conditions.Disabled("layout.detail"))
	}
	if r.Expanded == nil {
		return nil, fmt.Errorf("请指定是否放大详情")
	}
	return &focusing{expanded: *r.Expanded, target: p.State.FocusedLayout(*r.Expanded).Layout(p.Preview)}, nil
}
func (*focusing) ReadsPage() {}
func (v *focusing) Start(h Host) (feature.Start, error) {
	location, g := h.Place()
	v.guard = g
	next := v.target
	return feature.ReadingStart("layout.detail", location, g, feature.PresentationFact.Of(&next)), nil
}
func (v *focusing) Apply(h Host, e *cmdexec.Execution) error {
	_, g := h.Place()
	if h.Closing() || !v.guard.Matches(g) {
		return fmt.Errorf("阅读目标已变化，请重新选择")
	}
	p := h.DetailPage()
	if p.Conditions.Disabled("layout.detail") != "" {
		return fmt.Errorf("%s", p.Conditions.Disabled("layout.detail"))
	}
	next := p.State.FocusedLayout(v.expanded)
	before, after := p.State.Layout(p.Preview), next.Layout(p.Preview)
	if before != after && !h.SetLayout(e, next, before, after) {
		return fmt.Errorf("阅读操作已失效")
	}
	return nil
}

// A message may need the rest of a summary-only commit. Keep its source
// stable and reject completion if the user has since opened another message.
type Source struct {
	Panel       Panel
	Row         gitread.Commit
	Guard       cmdkernel.Guard
	Unavailable bool
}
type Opening struct {
	before, after Panel
	guard         cmdkernel.Guard
}

func (p Panel) Fact() feature.PanelSummary {
	v := p.Summary()
	return feature.PanelSummary{Panel: "message", Visible: p.open, Selected: v.Commit, Session: p.session, Key: v.Key}
}
func (p Panel) Showing(co gitread.Commit, g cmdkernel.Guard) Opening {
	next := p.WithCommit(co).WithOpen(true)
	changed := p.Summary().Key != next.Summary().Key
	if !p.open || changed {
		next.session++
	}
	if changed {
		next = next.At(0, 0)
	}
	return Opening{p, next, g}
}
func (v Opening) NewPanel() Panel                { return v.after }
func (v Opening) Matches(g cmdkernel.Guard) bool { return v.guard.Matches(g) }
func (v Opening) Targets() (cmdkernel.Target, cmdkernel.Target, bool) {
	b, a := v.before.Fact(), v.after.Fact()
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&b)}}, cmdkernel.Target{Revision: v.after.commit.OID, Facts: cmdkernel.Facts{feature.PanelFact.Of(&a)}}, a != b
}
func PrepareMessage(src Source, target string) (Opening, error) {
	if src.Unavailable || !historyread.FixedRevision(target) || src.Row.OID == "" {
		return Opening{}, fmt.Errorf("提交尚未读取或已不在该页面")
	}
	return src.Panel.Showing(src.Row, src.Guard), nil
}
func ResolveMessage(h Host, r MessageRequest) (Opening, error) {
	src, err := h.MessageSource(r)
	if err != nil {
		return Opening{}, err
	}
	return PrepareMessage(src, r.Target)
}

func openMessage(h Host, r MessageRequest) (feature.Intent[Host], error) {
	v, err := ResolveMessage(h, r)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (v *Opening) Start(Host) (feature.Start, error) {
	_, after, _ := v.Targets()
	return feature.Start{Target: after, Release: func() { *v = Opening{} }}, nil
}
func (v *Opening) TaskGuard(generation uint64) cmdkernel.Guard {
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "auxiliary-job", Generation: generation}}}
}
func (v *Opening) Apply(h Host, e *cmdexec.Execution) error { return h.OpenMessage(e, *v) }

// HistoryMessage addresses the selected result, including a background tab.
func HistoryMessage(owner cmdexec.Address, row int, visible func(int) string) MessageRequest {
	return MessageRequest{Address: Address{Repository: owner.Repository, Page: owner.Page}, Target: visible(row)}
}
