package undo

import (
	"testing"
)

func TestProgressPreservesPublicationWhenSaveFails(t *testing.T) {
	var empty Progress
	refused := empty.Pushed(false)
	if refused.Notice() == "" || empty.Notice() != "" || refused.Pushed(true).Notice() != "" {
		t.Fatal("push result")
	}
	running := refused.Begin()
	if !running.Busy() || running.Generation() != 1 || running.Notice() != "" || running.ForCheckpoint() != (Progress{busy: true}) {
		t.Fatal(running)
	}
	applied := running.Moved()
	if applied.Busy() || applied.Generation() != 1 || applied.Notice() != "" || !running.Busy() {
		t.Fatal(applied)
	}
	failed := applied.Finished("failed")
	if failed.Busy() || failed.Generation() != 1 || failed.Notice() != "逆向执行未完成，已发布的实际效果已保留" || failed.ForCheckpoint() != empty {
		t.Fatal(failed)
	}
	again := failed.Begin()
	if again.Generation() != 2 || again.Notice() != "" || !again.Busy() || again.Finished("canceled").Busy() {
		t.Fatal(again)
	}
	if done := again.Finished("completed"); done.Busy() || done.Notice() != "" || done.Generation() != 2 {
		t.Fatal(done)
	}
}
