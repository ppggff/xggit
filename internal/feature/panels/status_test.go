package panels

import (
	"encoding/json"
	"testing"
	"time"
	"xggit/internal/shellview"

	"github.com/egoist/mygo/ui"
)

func TestStatusProjectsControlsFromVisibleRecords(t *testing.T) {
	now := time.Unix(100, 0)
	id := func() string { return "new" }
	type action struct {
		id   string
		args statusInput
	}
	requests := map[string]action{}
	show := func(n State) shellview.Status {
		clear(requests)
		var v shellview.Status
		n.Status(&v, now, StatusControls{
			Text: func(s string) string { return "!" + s }, Icon: func(string) ui.Color { return ui.Color{} },
			Token: func() string { return n.Token("run") },
			Bind: func(key, id string, raw []byte) {
				var args statusInput
				if raw != nil {
					if err := json.Unmarshal(raw, &args); err != nil {
						t.Fatal(err)
					}
				}
				requests[key] = action{id, args}
			},
		})
		return v
	}
	var empty State
	if v := show(empty); v.Active.ID != "" || len(requests) != 0 {
		t.Fatal(v)
	}
	n := empty.Restore([]Record{{ID: "old", Message: "无效历史组件阅读位置", At: now}})
	update := n.Feedback(Update, "2", now, id)
	v := show(update)
	if !v.Unread || v.UnreadError || v.Summary != "!通知：有未读消息" || v.Active.Message != "!xggit 2 可用" || v.Seconds != 4 || v.History[0].Summary != "!阅读位置校验提示" {
		t.Fatal(v)
	}
	if requests[v.ReadHistory.Key] != (action{"notification.history", statusInput{Mode: "read", ProjectionToken: update.Token("run")}}) || requests[v.ClearRead.Key].args.Mode != "clear-read" || requests[v.Active.Action.Key].id != "app.updates" || requests[v.History[0].Copy.Key] != (action{"clipboard.copy", statusInput{Kind: "notification", Target: "old"}}) {
		t.Fatal(requests)
	}
	v = show(update.Observe("problem", "", "", "", now, func() string { return "failure" }))
	if !v.UnreadError || v.Summary != "!通知：有未读错误" || !v.Active.Failure || v.Active.Message != "problem" || v.Seconds != 0 || requests[v.Close.Key].args.Panel != "notification" || requests[v.Close.Key].args.ProjectionToken != "failure" {
		t.Fatal(v, requests)
	}
	v = show(n.WithExport("file", now, id))
	if v.Active.Message != "!已导出：file" || requests[v.Close.Key] != (action{"panel.close", statusInput{Panel: "export-notice", ProjectionToken: "new"}}) || requests[v.Active.Copy.Key].args.Target != "new" {
		t.Fatal(v, requests)
	}
	v = show(n.Feedback("copied", "file", now, id))
	if v.Active.Message != "!已复制" || v.Active.Copy.Key != "" || v.ReadHistory.Key != "" || v.ClearRead.Key == "" {
		t.Fatal(v)
	}
}
