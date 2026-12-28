package sequence

import (
	"testing"
	"xggit/internal/cmdexec"
)

func TestCaptionSeparatesReplayAndUserExecution(t *testing.T) {
	tr := func(s string) string { return s }
	v := cmdexec.Result{CommandID: "user.example", Status: "rejected", Data: Run{Name: "task"}}
	if s := ResultCaption(v, "", false, NoReplay, tr); s != "task · 未执行" {
		t.Fatal(s)
	}
	if s := ResultCaption(v, "name", true, Undo, tr); s != "撤销 · task · 未执行" {
		t.Fatal(s)
	}
	v.Data, v.Status = nil, "future"
	if s := ResultCaption(v, "name", true, NoReplay, tr); s != "name · future" {
		t.Fatal(s)
	}
}

func TestPanelProgress(t *testing.T) {
	run := Run{RequestID: "r", Status: "accepted", Completed: 1, Total: 4}
	caption, id, live := run.PanelProgress(func(s string) string { return s })
	if caption != "进行中 · 1 / 4" || id != "r" || !live {
		t.Fatal(caption, id, live)
	}
	run.Status = "partial"
	if caption, _, live = run.PanelProgress(func(s string) string { return s }); live || caption != "部分完成 · 1 / 4" {
		t.Fatal(caption, live)
	}
}
