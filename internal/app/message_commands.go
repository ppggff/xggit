package app

import (
	"fmt"
	"slices"

	"xggit/internal/gitread"
)

// The message is an application snapshot, independent of the active page.
// Expose identity only; the full text remains in the existing saved panel.
type UICommitMessageState struct {
	Open   bool   `json:"open"`
	Commit string `json:"commit"`
	Key    string `json:"key"`
}

func (a *App) commitMessageState() UICommitMessageState {
	v := UICommitMessageState{Open: a.messageOpen, Commit: a.messageCommit.OID}
	if v.Commit != "" {
		v.Key = preferenceKey(a.messageCommit)
	}
	return v
}

func (a *App) resolveMessageOpen(args uiCommandArgs) (*auxiliaryIntent, error) {
	s, p, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil })
	if err != nil {
		return nil, err
	}
	if !s.pages.Contains(p) {
		return nil, fmt.Errorf("页面目标已变化，请重新选择")
	}
	if s.unavailable != nil || p.restore != nil || p.restoreIdentity != nil || !fixedFileRevision(args.Target) {
		return nil, fmt.Errorf("提交尚未读取或已不在该页面")
	}
	co := p.commit
	if co.OID != args.Target {
		co = gitread.Commit{}
		for _, candidate := range p.commits {
			if candidate.OID == args.Target {
				co = candidate
				break
			}
		}
	}
	if co.OID == "" {
		return nil, fmt.Errorf("提交尚未读取或已不在该页面")
	}
	co.Parents = slices.Clone(co.Parents)
	a.captureMessageComponentPose()
	before, _ := a.panelAux("message")
	after := *before
	after.Visible, after.Selected, after.Key = true, co.OID, preferenceKey(co)
	if !before.Visible || before.Key != after.Key {
		after.Session++
	}
	guard := a.historyOwnerGuard(s, p)
	return &auxiliaryIntent{
		before: commandKernelTarget{Auxiliary: before},
		after:  commandKernelTarget{Revision: co.OID, Auxiliary: &after},
		kind:   "message.opened", changed: *before != after,
		validate: func() error {
			if !guard.matches(a.liveOpenPageGuard(s, p)) {
				return fmt.Errorf("页面目标已变化，请重新选择")
			}
			return nil
		},
		swap: func() {
			if before.Key != after.Key {
				a.messageX, a.messageY = 0, 0
			}
			a.messageCommit, a.messageOpen, a.messageSession = co, true, after.Session
		},
	}, nil
}
