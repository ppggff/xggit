package commandui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/commandview"
)

func TestCancelPressSurvivesProgressOnlyForOriginalExecution(t *testing.T) {
	for _, replace := range []bool{false, true} {
		r := New()
		values := commandview.Values{Panel: commandview.Panel{Scene: "scene", Token: "progress-1", Open: true, Running: true, Sequence: "running", SequenceRunning: true, SequenceID: "original"}}
		var actions []Action
		tt := ui.NewTester(func(c *ui.Context) {
			report := r.Panel(c, commandview.New(values, nil, nil))
			actions = append(actions, report.Actions...)
		}, 1000, 700)
		button, ok := tt.Find("取消组合运行")
		if !ok {
			t.Fatal("no cancel control")
		}
		x, y := button.X+button.W/2, button.Y+button.H/2
		tt.Press(x, y)
		values.Panel.Token = "progress-2"
		if replace {
			values.Panel.SequenceID = "replacement"
		}
		tt.Frame()
		tt.Release(x, y)
		if replace {
			if len(actions) != 0 {
				t.Fatal("old press acquired replacement", actions)
			}
		} else if len(actions) != 1 || actions[0].Kind != commandview.CancelSequence || actions[0].Target != "original" {
			t.Fatal("progress polling lost original cancel press", actions)
		}
	}
}
