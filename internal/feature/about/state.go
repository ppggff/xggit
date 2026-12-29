// Package about is the About window: what it shows and the links it opens.
package about

import (
	"fmt"
	"strings"

	"xggit/internal/feature"
)

// State is what the window shows in this run. Methods named With return a
// changed copy. Nothing of it is saved.
type State struct {
	notes, failure string
	session        uint64
	open           bool
}

// New keeps the release notes bundled with the running build.
func New(notes string) State { return State{notes: notes} }

func (s State) Open() bool      { return s.open }
func (s State) Session() uint64 { return s.session }
func (s State) Notes() string   { return s.notes }
func (s State) HasNotes() bool  { return strings.TrimSpace(s.notes) != "" }

// Failure is why the last action in the window did not work.
func (s State) Failure() string { return s.failure }

func (s State) WithFailure(text string) State { s.failure = text; return s }

// WithOpen shows or closes the window. Each change has a session of its own, so
// actions from an earlier window are recognized.
func (s State) WithOpen(open bool, session uint64) State {
	s.open, s.session, s.failure = open, session, ""
	return s
}

// Token names the window now open in this run of the application.
func (s State) Token(run string) string {
	if !s.open {
		return ""
	}
	return fmt.Sprintf("about:%s:%d", run, s.session)
}

// StateID names the contract below.
const StateID feature.StateID = "about"

var contract = feature.StateContract{
	ID: string(StateID), Owners: []string{"current-run"}, Fields: []string{"panels.about", "about", "appVersion", "build", "channel"},
	Default:     "面板关闭；版本、构建、渠道和发布说明来自运行中的应用包",
	Save:        "面板与滚动位置不保存；浏览器交接只记录真实收据",
	SaveFailure: "无法读取发布说明时仍显示版本与链接；浏览器交接失败报告实际错误",
	Restore:     "每次启动读取当前包内说明；重新打开从顶部阅读，不重放链接",
}

// WindowFact is the minimal identity for a companion open or close.
// Full panel projections may include unrelated selection or display data.
func (s State) WindowFact() *feature.PanelSummary {
	return &feature.PanelSummary{Panel: "about", Visible: s.open, Session: s.session}
}
