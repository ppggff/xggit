package app

import (
	"xggit/internal/collaboration"
	"xggit/internal/collaborationui"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
)

// Handoff runs during formal preparation, before steering or navigation effects.
// UI owns live native input; only detached text returns here. The ordinary draft
// command remains the sole writer (including its failed-save pending state).
func (a *App) handoffCollaborationInput(s *session, p *page) error {
	if s == nil || p == nil || a.current() != s || s.current() != p {
		return nil
	}
	p.captureBodyComponentPose()
	if p.collaboration.Editing == "" {
		return nil
	}
	capture, ok := a.captureCollaborationInput(s, p)
	if !ok {
		return nil
	}
	if capture.Page != p.id || capture.Repository != a.repositoryCommandKey(s) || capture.Editing != p.collaboration.Editing {
		return &feature.Rejection{Code: "stale_input", Message: "评论输入目标已变化，请等待界面更新后重试"}
	}
	if capture.Queued {
		return &feature.Rejection{Code: "input_pending", Message: "评论输入仍在处理，请等待界面更新后重试"}
	}
	if capture.Composing {
		return &feature.Rejection{Code: "input_in_progress", Message: "评论正在进行输入法组合，请确认或取消候选后重试"}
	}
	if a.collaboration.store == nil {
		return &feature.Rejection{Code: "input_save_failed", Message: "评论草稿存储不可用，已保留当前页面"}
	}
	if _, pending := a.collaboration.pending[capture.Request.DraftID]; pending {
		return &feature.Rejection{Code: "input_save_failed", Message: "评论草稿尚未保存，请先重试保存"}
	}
	if !capture.Modified {
		return nil
	}
	state := a.collaborationReadContext("collaboration.draft", capture.Request, p)
	current, _, err := collaborationDraft(state, a.collaborationSpace(s), p.id, p.collaboration.Editing)
	if err != nil || current.DraftID != capture.Request.DraftID {
		return &feature.Rejection{Code: "stale_input", Message: "评论草稿目标已变化，未覆盖原草稿"}
	}
	if current.Title == capture.Request.Title && current.Body == capture.Request.Body {
		return nil
	}
	titleChanged := capture.Request.Title != capture.BeforeTitle
	bodyChanged := capture.Request.Body != capture.BeforeBody
	if (titleChanged && current.Title != capture.BeforeTitle && current.Title != capture.Request.Title) || (bodyChanged && current.Body != capture.BeforeBody && current.Body != capture.Request.Body) {
		return &feature.Rejection{Code: "stale_input", Message: "评论草稿已由其他操作更新，未覆盖新内容"}
	}
	beforeTitle, beforeBody := current.Title, current.Body
	if titleChanged {
		current.Title = capture.Request.Title
	}
	if bodyChanged {
		current.Body = capture.Request.Body
	}
	if current.Title == beforeTitle && current.Body == beforeBody {
		return nil
	}
	current.Repository = a.repositoryCommandKey(s)
	result := a.submitCollaboration("collaboration.draft", current)
	if result.Error != nil || result.Status != "completed" {
		return &feature.Rejection{Code: "input_save_failed", Message: "评论输入尚未保存，已保留当前页面；请重试保存草稿"}
	}
	if a.current() != s || s.current() != p || p.collaboration.Editing != capture.Editing {
		return &feature.Rejection{Code: "stale_input", Message: "评论输入所属页面已变化，请重试"}
	}
	return nil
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
	if !ok || input.Scene != mount.scene || mount.publish == "" || !mount.live(a) {
		return collaborationInput{}, false
	}
	r := mount.draft
	r.Title, r.Body = input.Title, input.Body
	return collaborationInput{InputCapture: input, Request: r, Document: mount.document, Repository: mount.repository,
		Page: p.id, Editing: mount.editing, BeforeTitle: mount.draft.Title, BeforeBody: mount.draft.Body}, true
}

// This explicit list covers only resolved, page-owned navigation. Catalog
// mutation, background refresh and application-wide discovery have separate
// lifetimes and must not inherit a foreground-input barrier implicitly.
func lifecycleCommentHandoffPage(v *readLifecycleIntent) *page {
	if v == nil || v.owner == nil || v.origin == nil {
		return nil
	}
	// Todo reuse activates its existing page even for a background origin.
	// Guard the page it actually replaces; new Todo creation respects activate.
	target := v.args.Target
	locateTodo := v.commentLocation != nil && v.commentLocation.anchor.Kind == "todo"
	if locateTodo {
		target = v.commentLocation.anchor.Todo
	}
	if locateTodo || v.route == "todo.open" && v.args.Mode != "new" {
		if dest := v.owner.todoDestination(v.origin); dest != nil {
			current := v.owner.current()
			if dest != current || target != "" && (target != dest.todo.Selected || dest.collaboration.Editing != "") {
				return current
			}
			return nil
		}
		if locateTodo && v.activate {
			return v.origin
		}
	}
	if v.recentPage != nil && recentPageMatch(v.owner, *v.recentPage) != v.owner.current() {
		return v.owner.current()
	}
	if !v.activate {
		return nil
	}
	switch v.route {
	case "todo.open", "workspace.open", "file.history", "file.blame", "history.related.open", "code.search", "stash.open", "submodule.open", "comparison.pin", "comparison.inspect", "artifact.open", "results.open", "search.replay":
		return v.origin
	case "identity.search":
		if v.args.Mode == "new" {
			return v.origin
		}
	case "search.open":
		if v.origin.kind == pagekind.Search {
			return v.origin
		}
	case "navigation.back":
		if v.owner.navigation.can(-1) {
			return v.origin
		}
	case "navigation.forward":
		if v.owner.navigation.can(1) {
			return v.origin
		}
	case "history.main":
		if v.owner.pages.Len() > 0 && v.origin != v.owner.pages.At(0) {
			return v.origin
		}
	}
	return nil
}

// Called outside kernel swaps, on the UI thread, immediately before replacing
// displayed state. A refused read is settled by its original completion path.
func (a *App) allowCommentPublication(s *session, p *page) bool {
	if err := a.handoffCollaborationInput(s, p); err != nil {
		a.error = err.Error()
		if task := a.commands.activeTask; task != nil {
			if task.Slot != nil {
				task.Slot.Result = "input_blocked"
				task.Slot.Completed = false
			}
		}
		if e := a.commands.active; e != nil {
			e.Fail("input_blocked", err.Error())
		}
		return false
	}
	return true
}
