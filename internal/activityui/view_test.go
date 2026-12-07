package activityui

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/activityview"
)

func TestNativePendingUpdateCannotMoveToNewTarget(t *testing.T) {
	replace := false
	values := activityview.Values{Identity: "frame", Update: activityview.Update{Key: "target:4", Label: "更新"}}
	frame := activityview.New(values, nil, nil, nil, nil)
	r := New()
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) {
		if replace {
			values.Update.Key = "target:5"
			frame = activityview.New(values, nil, nil, nil, nil)
			replace = false
		}
		actions = append(actions, r.Panel(c, frame)...)
	}, 420, 360)
	bounds, ok := tt.Find("更新")
	if !ok {
		t.Fatal("update missing")
	}
	tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	replace = true
	tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	if len(actions) > 0 {
		t.Fatal("pending native click activated replacement", actions)
	}
	if err := tt.Click("更新"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Kind != ActivateUpdate {
		t.Fatal("fresh click did not activate update", actions)
	}
}
