package activity

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"

	"xggit/internal/activityui"
	"xggit/internal/activityview"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

// Engine is the panel with the component that draws it.
type Engine struct {
	State   State
	mounted Component
}

// Component draws the button and the panel, and measures them.
type Component interface{ Metrics() activityui.Metrics }

func (l *Engine) Mount(c Component) { l.mounted = c }

// Summary is what queries report. The clock of the animation is not in it, so
// that a frame does not look like a change.
type Summary struct {
	NameVisible      bool     `json:"nameVisible"`
	Width            float32  `json:"width"`
	Open             bool     `json:"open"`
	AnimationEnabled bool     `json:"animationEnabled"`
	Mode             string   `json:"mode"`
	UpdateAvailable  bool     `json:"updateAvailable"`
	Jobs             []Job    `json:"jobs"`
	Progress         *Job     `json:"progress,omitempty"`
	Recent           []Recent `json:"recent"`
}

func (l *Engine) Summary(h Host) Summary {
	offered, busy := h.Updating()
	v := Summary{Open: l.State.open, AnimationEnabled: h.Animated(), Mode: "idle", UpdateAvailable: offered, Jobs: Jobs(h), Recent: append([]Recent{}, h.Recents()...)}
	if l.mounted != nil {
		m := l.mounted.Metrics()
		v.NameVisible, v.Width = m.NameVisible, m.Width
	}
	if busy || len(v.Jobs) > 0 {
		v.Mode = "tasks"
	}
	return v
}

// Frame is what the application adds to draw the panel.
type Frame struct {
	Text          func(key string) string
	Font          string
	FontSize      float32
	NoRecentHover bool
	Update        activityview.Update
	Recents       []Recent // of the repository in front, latest first
	// Icon gives a picture, and its colors by itself and on a button.
	Icon func(name string) (picture *ui.SVG, plain, button ui.Color)
}

// Panel is the panel as one frame offers it. What it offers to do is kept here;
// the component sees only names.
type Panel struct {
	Model   activityview.Snapshot
	run     string
	state   State
	front   string
	cancels map[string]Request
	recents map[string]Recent
}

// controls name the pictures of what the panel always has.
var controls = []string{"diagnostics", "close", "check", "recent", "stop", "update", "update-arrow", "refresh"}

var labels = []string{"后台空闲", "后台任务", "有可用更新", "待重启", "活动与最近浏览", "当前事项", "诊断控制台", "关闭活动面板", "关闭", "另有 %d 项任务", "任务图标", "取消", "最近浏览", "暂无最近浏览", "浏览类型图标", "应用更新"}

func (l *Engine) Panel(h Host, f Frame, jobs []Job) Panel {
	offered, busy := h.Updating()
	p := Panel{run: h.Run(), state: l.State, front: h.Front(), cancels: map[string]Request{}, recents: map[string]Recent{}}
	v := activityview.Values{
		NoRecentHover: f.NoRecentHover, Open: l.State.open, Active: len(jobs) > 0 || busy, HasUpdate: offered, Motion: h.Animated(),
		Font: f.Font, FontSize: f.FontSize, Update: f.Update,
		Identity: p.run + ":" + cmdkernel.Key(struct {
			Panel uint64
			Open  bool
			Front string
		}{l.State.session, l.State.open, p.front}),
	}
	names := slices.Clone(controls)
	rows, places := []activityview.Job{}, []activityview.Recent{}
	for _, j := range jobs {
		rows = append(rows, activityview.Job{Action: j.Action, Key: j.Identity, Icon: j.Icon, Title: j.Title, Context: j.Context, Cancel: j.Cancel != nil})
		names = append(names, j.Icon)
		if j.Cancel != nil {
			request := *j.Cancel
			request.Arguments = slices.Clone(request.Arguments)
			p.cancels[j.Identity] = request
		}
	}
	for _, r := range f.Recents {
		places = append(places, activityview.Recent{ID: r.ID, Icon: r.Icon, PageKind: r.PageKind, Summary: r.Summary, Title: r.Title, Detail: r.Detail, Disabled: r.Disabled})
		names = append(names, r.Icon)
		p.recents[r.ID] = r
	}
	pictures := []activityview.Icon{}
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		picture, plain, button := f.Icon(name)
		pictures = append(pictures, activityview.Icon{Name: name, Image: picture, Color: plain}, activityview.Icon{Name: "button:" + name, Image: picture, Color: button})
	}
	text := map[string]string{}
	for _, key := range labels {
		text[key] = f.Text(key)
	}
	p.Model = activityview.New(v, rows, places, pictures, text)
	return p
}

// Action is the command behind a control.
type Action struct {
	Command   string
	Arguments json.RawMessage
	Recent    string // the place that it returns to
}

// Resolve returns the command of a control that was used in this frame. The
// panel must still be the one that was drawn, over the same repository.
func (l *Engine) Resolve(h Host, p Panel, used activityui.Action) (Action, error) {
	if h.Closing() || h.Run() != p.run || l.State != p.state || h.Front() != p.front {
		return Action{}, fmt.Errorf("活动面板目标已变化，请重新选择")
	}
	switch used.Kind {
	case activityui.PanelVisibility:
		raw, err := json.Marshal(PanelRequest{Visible: &used.Visible})
		return Action{Command: panelCommand, Arguments: raw}, err
	case activityui.OpenDiagnostics:
		return Action{Command: "diagnostics.open", Arguments: json.RawMessage(`{}`)}, nil
	case activityui.ActivateUpdate:
		return Action{Command: "app.updates", Arguments: json.RawMessage(`{}`)}, nil
	case activityui.CancelJob:
		request, ok := p.cancels[used.Key]
		if !ok || !running(Jobs(h), used.Key) {
			return Action{}, fmt.Errorf("活动任务已变化")
		}
		return Action{Command: request.ID, Arguments: request.Arguments}, nil
	case activityui.OpenRecent:
		recent, ok := p.recents[used.Key]
		if !ok || recent.Disabled != "" {
			return Action{}, fmt.Errorf("最近浏览目标已变化")
		}
		return Action{Command: recent.Command, Arguments: cmdexec.EncodeArgs(recent.Arguments), Recent: recent.ID}, nil
	}
	return Action{}, fmt.Errorf("未知活动面板语义事件")
}
