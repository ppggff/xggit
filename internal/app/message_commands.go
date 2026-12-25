package app

import (
	"fmt"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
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
		v.Key = cmdkernel.Key(a.messageCommit)
	}
	return v
}

func (a *App) resolveMessageOpen(args cmdexec.Args) (*auxiliaryIntent, error) {
	s, p, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil })
	if err != nil {
		return nil, err
	}
	if !s.pages.Contains(p) {
		return nil, fmt.Errorf("页面目标已变化，请重新选择")
	}
	if s.unavailable != nil || p.restorePending() || !historyread.FixedRevision(args.Target) {
		return nil, fmt.Errorf("提交尚未读取或已不在该页面")
	}
	co := historyRowForMetadata(p, args.Target)
	if co.OID == "" {
		return nil, fmt.Errorf("提交尚未读取或已不在该页面")
	}
	v := a.messageIntent(s, p, co)
	if co.SummaryOnly {
		v.messageRead = &historyMetadataRequest{owner: s, page: p, row: co}
	}
	return v, nil
}

func (a *App) messageIntent(s *session, p *page, co gitread.Commit) *auxiliaryIntent {
	co.Parents = slices.Clone(co.Parents)
	a.captureMessageComponentPose()
	before, _ := a.panelAux("message")
	after := *before
	after.Visible, after.Selected, after.Key = true, co.OID, cmdkernel.Key(co)
	if !before.Visible || before.Key != after.Key {
		after.Session++
	}
	guard := a.historyOwnerGuard(s, p)
	return &auxiliaryIntent{
		before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(before)}},
		after:  cmdkernel.Target{Revision: co.OID, Facts: cmdkernel.Facts{feature.PanelFact.Of(&after)}},
		kind:   "message.opened", changed: *before != after,
		validate: func() error {
			if !guard.Matches(a.liveOpenPageGuard(s, p)) {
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
	}
}

func (a *App) loadMessageIntent(e *cmdexec.Execution, v *auxiliaryIntent) error {
	request := *v.messageRead
	session := a.messageSession
	return a.readHistoryMetadata(e, request, func(co gitread.Commit) error {
		if a.messageSession != session || a.commitMessageState().Key != feature.PanelFact.In(v.before).Key {
			return fmt.Errorf("页面目标已变化，请重新选择")
		}
		if err := a.publishAuxiliary(e, a.messageIntent(request.owner, request.page, co)); err != nil {
			return err
		}
		if err := a.coordinatePanelClose(e, "commands"); err != nil {
			return err
		}
		if e.Result.CommandID == "message.open" {
			return a.coordinatePanelClose(e, "command-library")
		}
		return nil
	})
}
