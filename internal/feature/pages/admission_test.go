package pages

import (
	"errors"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

func TestReadStartAndAdmittedOwnerDoNotStealFocus(t *testing.T) {
	if _, err := StartRead[int]("x", true, nil); err == nil || err.Error() != "应用正在关闭" {
		t.Fatal(err)
	}
	v, err := StartRead("file.history", false, func() int { return 37 })
	if err != nil || v.Focus != 37 || v.Route != "file.history" || v.Command != v.Route {
		t.Fatal(v, err)
	}
	args := cmdexec.Address{Page: "p"}
	o := ReadOwner{Unavailable: true, Foreground: true}
	if _, err := o.Activate("page.refresh", args); err == nil || err.Error() != "目标仓库或页面已关闭，请重新选择" {
		t.Fatal(err)
	}
	o.Member = true
	if _, err := o.Activate("file.history", args); err == nil || err.Error() != "仓库暂不可用，请重试" {
		t.Fatal(err)
	}
	if focus, err := o.Activate("page.refresh", args); err != nil || focus {
		t.Fatal("background refresh", focus, err)
	}
	o.Unavailable = false
	if focus, err := o.Activate("x", cmdexec.Address{}); err != nil || !focus {
		t.Fatal("unaddressed", focus, err)
	}
	o.Focused = true
	if focus, _ := o.Activate("x", args); !focus {
		t.Fatal("visible page")
	}
	o.Foreground = false
	if focus, _ := o.Activate("x", args); focus {
		t.Fatal("background repo")
	}
}
func TestBindReadScopeAndGuardUseTheCorrectWorktree(t *testing.T) {
	origin := cmdkernel.Guard{Owner: cmdkernel.Owner{PageID: "origin"}}
	old := ReadBinding{Location: "prior", Guard: cmdkernel.Guard{Owner: cmdkernel.Owner{PageID: "prior"}}}
	for _, tc := range []struct {
		s            ReadScope
		location, id string
		app          bool
	}{
		{ReadScope{}, "prior", "origin", false},
		{ReadScope{Unavailable: true}, "prior", "prior", true},
		{ReadScope{Restoring: true, Worktree: "restored"}, "restored", "origin", false},
		{ReadScope{Restoring: true, Worktree: "placeholder"}, "restored", "prior", true},
		{ReadScope{Restoring: true, Unavailable: true, Across: true}, "restored", "", true},
		{ReadScope{Worktree: "a", Recorded: true, RecordWorktree: "a"}, "prior", "origin", false},
		{ReadScope{Worktree: "a", Recorded: true, RecordWorktree: "b"}, "prior", "", true},
		{ReadScope{Worktree: "a", Recorded: true, RecordWorktree: ""}, "prior", "", true},
	} {
		got := old.ForRequest(tc.s, origin, func() string {
			if !tc.s.Restoring {
				t.Fatal("unexpected snapshot")
			}
			return "restored"
		}, func() string {
			if tc.s.Unavailable || !tc.s.Restoring {
				t.Fatal("unexpected repo")
			}
			return tc.s.Worktree
		})
		if got.Location != tc.location || got.Guard.Owner.PageID != tc.id || got.Application != tc.app {
			t.Error(tc, got)
		}
	}
	if old.Guard.Owner.PageID != "prior" || old.Application || old.Location != "prior" {
		t.Fatal("modified input")
	}
}
func TestReadWindowAndCaptureRejectBeforeInstalling(t *testing.T) {
	var w ReadWindow
	if _, err := w.Request("x", "", nil); err == nil || err.Error() != "此命令需要应用窗口" {
		t.Fatal(err)
	}
	fail := errors.New("handoff failed")
	if v, err := w.Request("history.main", "loc", func() error { return fail }); err != fail || v.Phase != "" {
		t.Fatal(v, err)
	}
	for _, window := range []ReadWindow{{Mounted: true}, {Posted: true}, {Presentation: true}, {Fold: true}} {
		called := 0
		v, err := window.Request("x", "loc", func() error { called++; return nil })
		if err != nil || called != 1 || v.Phase != "requested" || v.Operation != "x" || v.Location != "loc" {
			t.Fatal(v, err)
		}
	}
	for _, bound := range []bool{true, false} {
		for _, err := range []error{nil, fail} {
			saved, read := 0, 0
			got := Capture(bound, func() (int, error) { read++; return 42, err }, func(value int) { saved += value })
			want := 0
			if bound && err == nil {
				want = 42
			}
			if got != err || read != 1 || saved != want {
				t.Error(bound, err, read, saved)
			}
		}
	}
}

func TestDisplayModalPrecedesFocusCapture(t *testing.T) {
	focus := func() int { t.Fatal("focus captured"); return 0 }
	if _, err := StartDisplay("show", true, true, focus); err == nil || err.Error() != "请先关闭当前面板" {
		t.Fatal(err)
	}
	if _, err := StartDisplay("show", false, true, focus); err == nil || err.Error() != "应用正在关闭" {
		t.Fatal(err)
	}
	if v, err := StartDisplay("show", false, false, func() int { return 12 }); err != nil || v.Focus != 12 {
		t.Fatal(v, err)
	}
}

func TestReadAuthorityRejectsBorrowedParentsAndUninstalledOwners(t *testing.T) {
	valid := cmdkernel.Guard{PageIncarnation: 2, SourceEpoch: 1}
	if !ReadAuthority(valid, true, false, false) || !ReadAuthority(valid, false, true, false) || !ReadAuthority(valid, false, true, true) {
		t.Fatal("legitimate owner rejected")
	}
	if ReadAuthority(valid, true, true, false) || ReadAuthority(valid, true, false, true) || ReadAuthority(valid, false, false, false) || ReadAuthority(cmdkernel.Guard{PageIncarnation: 1}, false, true, false) || ReadAuthority(cmdkernel.Guard{SourceEpoch: 1}, true, false, false) {
		t.Fatal("missing or mixed authority")
	}
}
