package app

// Cross-feature coordination. Hand off native input before leaving a page.

import (
	"xggit/internal/collaboration"
	"xggit/internal/collaborationui"
	"xggit/internal/feature"
	"xggit/internal/feature/discussion"
)

// Handoff runs during formal preparation, before steering or navigation effects.
// UI owns live native input; only detached text returns here. The ordinary draft
// command remains the sole writer (including its failed-save pending state).
func (a *App) handoffCollaborationInput(s *session, p *page) error {
	if s == nil || p == nil || a.current() != s || s.current() != p {
		return nil
	}
	p.captureBodyComponentPose()
	if p.notes.Editing() == "" {
		return nil
	}
	capture, ok := a.captureCollaborationInput(s, p)
	if !ok {
		return nil
	}
	if capture.Page != p.ID() || capture.Repository != a.repositoryCommandKey(s) || capture.Editing != p.notes.Editing() {
		return &feature.Rejection{Code: "stale_input", Message: "评论输入目标已变化，请等待界面更新后重试"}
	}
	input := discussion.Input{Request: capture.Request, Editing: capture.Editing, BeforeTitle: capture.BeforeTitle, BeforeBody: capture.BeforeBody, Composing: capture.Composing, Queued: capture.Queued}
	current, save, err := input.Handoff(a.collaboration.store, a.collaboration.local, a.collaborationSpace(s), p.ID(), capture.Modified)
	if err != nil || !save {
		return err
	}
	current.Repository = a.repositoryCommandKey(s)
	result := a.submitCollaboration("collaboration.draft", current)
	return input.Saved(result.Error == nil && result.Status == "completed", func(editing string) bool {
		return a.current() == s && s.current() == p && p.notes.Editing() == editing
	})
}

// The native observation cannot address a repository, page or draft. Bind it
// back to the exact host projection from which that observation originated.
type collaborationInput struct {
	collaborationui.InputCapture
	Request                                                      collaboration.Request
	Document, Repository, Page, Editing, BeforeTitle, BeforeBody string
}

func (a *App) captureCollaborationInput(s *session, p *page) (collaborationInput, bool) {
	if s == nil || p == nil || a.current() != s || s.current() != p {
		return collaborationInput{}, false
	}
	mount := a.collaborationInputMount
	input, ok := a.collaborationUI.ReadInput()
	if !ok || input.Scene != mount.scene || !mount.live(a) {
		if a.fileBodyMount.page != p || a.fileBodyUI == nil {
			return collaborationInput{}, false
		}
		input, ok = a.fileBodyUI.ReadCommentInput(a.fileBodyScene(s, p))
		mount = commentMountForScene(a.inlineCommentMounts, input.Scene)
	}
	if !ok || input.Scene != mount.scene || mount.controls.Publish == "" || !mount.live(a) {
		return collaborationInput{}, false
	}
	r := mount.controls.Draft
	r.Title, r.Body = input.Title, input.Body
	return collaborationInput{InputCapture: input, Request: r, Document: mount.document, Repository: mount.repository,
		Page: p.ID(), Editing: mount.editor.Editing, BeforeTitle: mount.controls.Draft.Title, BeforeBody: mount.controls.Draft.Body}, true
}

// This explicit list covers only resolved, page-owned navigation. Catalog
// mutation, background refresh and application-wide discovery have separate
// lifetimes and must not inherit a foreground-input barrier implicitly.
func lifecycleCommentHandoffPage(v *readLifecycleIntent) *page {
	if v == nil || v.owner == nil || v.origin == nil {
		return nil
	}
	var anchor collaboration.Anchor
	if v.commentLocation != nil {
		anchor = v.commentLocation.anchor
	}
	if p, handled := discussion.TodoHandoff(v.route, v.noteTarget, v.newTodo, v.activate, anchor, v.origin, v.owner.todoDestination, v.owner.current, func(p *page) discussion.State { return p.notes }); handled {
		return p
	}
	if v.recentPage != nil && recentPageMatch(v.owner, *v.recentPage) != v.owner.current() {
		return v.owner.current()
	}
	if v.pageAction.LeavesOrigin(v.activate, v.route, v.historyPlan.Mode, v.owner.navigation.Can, func() bool {
		return v.owner.pages.Len() > 0 && v.origin != v.owner.pages.At(0)
	}) {
		return v.origin
	}
	return nil
}

// Called outside kernel swaps, on the UI thread, immediately before replacing
// displayed state. A refused read is settled by its original completion path.
func (a *App) allowCommentPublication(s *session, p *page) bool {
	blocked := discussion.PublicationFailure(a.handoffCollaborationInput(s, p))
	if blocked == nil {
		return true
	}
	a.reportError(blocked.Message)
	if task := a.commands.activeTask; task != nil && task.Slot != nil {
		task.Slot.Invalidate(blocked.Code)
	}
	if e := a.commands.active; e != nil {
		e.Fail(blocked.Code, blocked.Message)
	}
	return false
}
