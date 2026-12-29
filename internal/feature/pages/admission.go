package pages

import (
	"errors"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// ReadStart is captured before resolving the command address. Remapping
// a request to a parent command must not change its original route.
type ReadStart[F any] struct {
	Command, Route string
	Focus          F
}

func StartRead[F any](command string, closing bool, focus func() F) (ReadStart[F], error) {
	if closing {
		return ReadStart[F]{}, errors.New("应用正在关闭")
	}
	return ReadStart[F]{Command: command, Route: command, Focus: focus()}, nil
}

type ReadOwner struct{ Member, Unavailable, Foreground, Focused bool }

func (v ReadOwner) Activate(command string, address cmdexec.Address) (bool, error) {
	if !v.Member {
		return false, errors.New("目标仓库或页面已关闭，请重新选择")
	}
	if v.Unavailable && command != "page.refresh" {
		return false, errors.New("仓库暂不可用，请重试")
	}
	return v.WantsFocus(address), nil
}

func (v ReadOwner) WantsFocus(address cmdexec.Address) bool {
	return v.Foreground && (address.Page == "" || v.Focused)
}

// A saved cross-worktree page can still be backed by a placeholder.
// Discovery has application lifetime. An explicit tree switch must also
// abandon the previous source guard, even when triggered by a saved query.
type ReadBinding struct {
	Location    string
	Application bool
	Guard       cmdkernel.Guard
}
type ReadScope struct {
	Restoring, Unavailable, Across bool
	Worktree                       string
	RecordWorktree                 string
	Recorded                       bool
}

func (v ReadBinding) ForRequest(s ReadScope, origin cmdkernel.Guard, restore, actual func() string) ReadBinding {
	if s.Restoring {
		v.Location = restore()
	}
	if s.Unavailable || s.Restoring && v.Location != actual() {
		v.Application = true
	} else {
		v.Guard = origin
	}
	if s.Across || s.Recorded && s.RecordWorktree != s.Worktree {
		v.Application, v.Guard = true, cmdkernel.Guard{}
	}
	return v
}

type ReadWindow struct{ Mounted, Posted, Presentation, Fold bool }

func (w ReadWindow) Request(command, location string, handoff func() error) (feature.LifecycleSummary, error) {
	if !w.Mounted && !w.Posted && command != "history.main" && !w.Presentation && !w.Fold {
		return feature.LifecycleSummary{}, errors.New("此命令需要应用窗口")
	}
	if err := handoff(); err != nil {
		return feature.LifecycleSummary{}, err
	}
	return feature.RequestedReading(command, location), nil
}

// StartDisplay applies workspace modal priority before capturing focus.
// The same preparation applies to defaults and page-local changes.
func StartDisplay[F any](command string, modal, closing bool, focus func() F) (ReadStart[F], error) {
	if modal {
		return ReadStart[F]{}, errors.New("请先关闭当前面板")
	}
	return StartRead(command, closing, focus)
}

// AdmitNewPage checks the original owner before asking whether the
// newly created page may also become the current one.
func AdmitNewPage(same bool, origin cmdkernel.Guard, live func() cmdkernel.Guard, mayActivate func() bool) (bool, error) {
	if !same || !origin.Matches(live()) {
		return false, errors.New("目标仓库或页面已关闭，请重新选择")
	}
	return mayActivate(), nil
}

// ReadAuthority separates installed-snapshot reads from command reads.
// Both require a live page and source. A snapshot must have neither a
// command nor a parent task. A command may also start a root read.
func ReadAuthority(guard cmdkernel.Guard, snapshot, command, parent bool) bool {
	return guard.PageIncarnation != 0 && guard.SourceEpoch != 0 && snapshot != command && (!snapshot || !parent)
}
