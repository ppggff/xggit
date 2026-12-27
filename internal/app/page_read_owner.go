package app

// Cross-feature coordination. Keep foreground input handoff and restored workspace guards
// with each read.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// bindReadOwner captures a live page and its foreground eligibility without
// changing focus. Deferred reads and unavailable repositories are dealt with
// only after the feature has checked its operation.
func (a *App) bindReadOwner(v *readLifecycleIntent, owner cmdexec.Address) error {

	s, p, err := a.commandOwnerPage(owner, func(p *page) bool { return p != nil })
	if err != nil {
		return err
	}
	focus := s.current()

	visible := false
	for _, candidate := range s.pages.All() {
		visible = visible || candidate == p
	}
	if !visible {
		return fmt.Errorf("目标仓库或页面已关闭，请重新选择")
	}
	if s.unavailable.Present() && v.id != "page.refresh" {
		return fmt.Errorf("仓库暂不可用，请重试")
	}

	v.owner, v.origin, v.location = s, p, p.repo.Location()
	v.focus = focus
	v.activate = a.current() == s && (owner.Page == "" || focus == p)
	return nil
}
func (a *App) guardPageRead(v *readLifecycleIntent, across bool) {
	s, p := v.owner, v.origin
	v.originGuard = a.historyOwnerGuard(s, p)
	restore := p.restorePending()
	if restore {
		v.location = p.restoreLocation()
	}
	if s.unavailable.Present() || restore && p.restoreLocation() != p.repo.Location() {
		// A saved cross-worktree page still has its placeholder repo until
		// discovery succeeds. Coordinate that requested source explicitly.
		v.application = true
	} else {
		v.guard = v.originGuard
	}
	if across || v.record != nil && v.record.Worktree != p.repo.Path {
		v.application, v.guard = true, cmdkernel.Guard{}
	}

}

func (a *App) readyRead(v *readLifecycleIntent) (*readLifecycleIntent, error) {
	id := v.id
	if a.win == nil && a.uiPost == nil && id != "history.main" && v.presentation == nil && v.fold == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	if source := lifecycleCommentHandoffPage(v); source != nil {
		if err := a.handoffCollaborationInput(v.owner, source); err != nil {
			return nil, err
		}
	}
	v.state = feature.LifecycleSummary{Operation: id, Phase: "requested", Location: v.location}
	return v, nil
}

func (a *App) readingOrigin(id string, owner cmdexec.Address) (*readLifecycleIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	v := &readLifecycleIntent{id: id, route: id, startFocus: a.navigationFocus()}
	if err := a.bindReadOwner(v, owner); err != nil {
		return nil, err
	}
	return v, nil
}
func (a *App) finishReadPreparation(v *readLifecycleIntent) (*readLifecycleIntent, error) {
	v.origin.captureBodyComponentPose()
	return a.readyRead(v)
}
