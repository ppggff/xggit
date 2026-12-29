package app

// Cross-feature coordination. Bind message opening and query state to the commit currently
// shown in details.

import (
	"fmt"

	"xggit/internal/cmdexec"

	"xggit/internal/feature"
	"xggit/internal/feature/detail"
	"xggit/internal/gitread"
)

// The message is an application snapshot, independent of the active page.
// Expose identity only; the full text remains in the existing saved panel.
type UICommitMessageState = detail.Summary

// MessageSource resolves explicit repository and page IDs without making
// a background page current. The panel follows its own application lifetime.
func (h *detailHost) MessageSource(r detail.MessageRequest) (detail.Source, error) {
	a := h.a
	s, p, err := a.commandOwnerPage(cmdexec.Address{Repository: r.Repository, Page: r.Page}, func(p *page) bool { return p != nil })
	if err != nil {
		return detail.Source{}, err
	}
	if !s.pages.Contains(p) {
		return detail.Source{}, fmt.Errorf("页面目标已变化，请重新选择")
	}
	h.owner, h.page = s, p
	co, ok := r.MessageRow(s.unavailable.Present(), p.restorePending(), func(id string) gitread.Commit { return historyRowForMetadata(p, id) })
	if !ok {
		return detail.Source{Unavailable: true}, nil
	}
	a.captureMessageComponentPose()
	return detail.Source{Panel: a.messagePanel, Row: co, Guard: a.historyOwnerGuard(s, p)}, nil
}

func (h *detailHost) OpenMessage(e *cmdexec.Execution, opening detail.Opening) error {
	a := h.a
	v := h.messagePlan(opening)
	if v.messageRead != nil {
		return a.loadMessageIntent(e, v)
	}
	if err := a.publishAuxiliary(e, v); err != nil {
		return err
	}
	if err := a.coordinatePanelClose(e, "commands"); err != nil {
		return err
	}
	return a.coordinatePanelClose(e, "command-library")
}

// Search opening a message uses the same snapshot and publication as a
// direct request, while keeping the lifecycle of the search command.
func (a *App) resolveMessageOpen(args detail.MessageRequest) (*auxiliaryIntent, error) {
	h := &detailHost{pageHost: pageHost{featureHost: featureHost{a}}}
	prepared, err := detail.ResolveMessage(h, args)
	if err != nil {
		return nil, err
	}
	return h.messagePlan(prepared), nil
}
func (h *detailHost) messagePlan(opening detail.Opening) *auxiliaryIntent {
	a, s, p := h.a, h.owner, h.page
	before, after, changed := opening.Targets()
	v := &auxiliaryIntent{before: before, after: after, changed: changed, kind: "message.opened",
		validate: func() error {
			return opening.Check(a.liveOpenPageGuard(s, p))
		},
		swap: func() { a.messagePanel = opening.NewPanel() },
	}
	if co, ok := opening.Metadata(); ok {
		v.messageRead = &historyMetadataRequest{owner: s, page: p, row: co}
	}
	return v
}
func (a *App) messageIntent(s *session, p *page, co gitread.Commit) *auxiliaryIntent {
	a.captureMessageComponentPose()
	h := detailHost{pageHost{featureHost{a}, s, p}}
	return h.messagePlan(a.messagePanel.Showing(co, a.historyOwnerGuard(s, p)))
}
func (a *App) loadMessageIntent(e *cmdexec.Execution, v *auxiliaryIntent) error {
	request := *v.messageRead
	session := a.messagePanel.Session()
	return a.readHistoryMetadata(e, request, func(co gitread.Commit) error {
		if a.messagePanel.Session() != session || a.messagePanel.Summary().Key != feature.PanelFact.In(v.before).Key {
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

func (a *App) installMessagePanel(next detail.Panel) { a.messagePanel = next }
