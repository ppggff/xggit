package sidebar

import (
	"fmt"
	"math"
	"xggit/internal/cmdexec"
	"xggit/internal/navigationview"
)

type ActionInput struct {
	cmdexec.Empty
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Sort            string  `json:"sort,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	Direction       string  `json:"direction,omitempty"`
	Repository      string  `json:"repository,omitempty"`
	Page            string  `json:"page,omitempty"`
	Target          string  `json:"target,omitempty"`
	Query           *string `json:"query,omitempty"`
	Tree            string  `json:"tree,omitempty"`
	Expanded        *bool   `json:"expanded,omitempty"`
}

// AcceptPosition permits the transient negative inset produced by
// upward scrolling but never checkpoints it or installs a stale version.
func AcceptPosition(r navigationview.Reading, current uint64) (bool, error) {
	pos := r.Position
	if pos.Row < 0 || math.IsNaN(pos.Offset) || math.IsInf(pos.Offset, 0) {
		return false, fmt.Errorf("无效侧栏阅读位置")
	}
	return r.Version == current && pos.Offset >= 0, nil
}

// Event excludes repository and page. Only the frame can assign those
// after it has verified both the original token and the current projection.
type Event struct {
	Kind                                                 navigationview.ActionKind
	Scene, Token, Source, Name, Value, Target, Direction string
	Enabled                                              bool
}
type Step struct {
	ID        string
	Input     ActionInput
	Choose    bool
	continues bool
}

func (s Step) Continue(status string) bool { return s.continues && status == "completed" }

func (e Event) Interpret(scene, token, expected string) (Step, error) {
	if e.Scene != scene || e.Token != token {
		return Step{}, fmt.Errorf("侧栏事件已失效")
	}
	if e.Source != "button" && e.Source != "menu" && e.Source != "shortcut" && e.Source != "internal" {
		return Step{}, fmt.Errorf("未知侧栏事件来源")
	}
	var step Step
	switch e.Kind {
	case navigationview.Preference:
		step.ID = "sidebar.configure"
		switch e.Name {
		case "query":
			step.Input.Query = cmdexec.Text(e.Value)
			step.continues = true
		case "sort":
			step.Input.Sort = e.Value
		case "mode":
			step.Input.Mode = e.Value
		default:
			return Step{}, fmt.Errorf("未知侧栏偏好")
		}
	case navigationview.Navigate:
		step.ID = "sidebar.navigate"
		step.Input.Target, step.Input.Direction, step.Input.ProjectionToken = e.Target, e.Direction, expected
	case navigationview.Expand:
		step.ID = "tree.expand"
		step.Input.Tree, step.Input.Expanded, step.Input.ProjectionToken = "sidebar", cmdexec.Bool(e.Enabled), expected
	case navigationview.SidebarMenu, navigationview.SidebarQuick:
		step.Choose = true
	default:
		return Step{}, fmt.Errorf("未知侧栏意图")
	}
	return step, nil
}
