package discussion

import (
	"xggit/internal/collaboration"
	"xggit/internal/feature"
)

// Handoff reconciles only the fields the user changed. The source owner
// and the native mount have already been checked by the application.
func (capture Input) Handoff(store *collaboration.Store, local Local, space, pageID string, modified bool) (collaboration.Request, bool, error) {
	if capture.Queued {
		return collaboration.Request{}, false, &feature.Rejection{Code: "input_pending", Message: "评论输入仍在处理，请等待界面更新后重试"}
	}
	if capture.Composing {
		return collaboration.Request{}, false, &feature.Rejection{Code: "input_in_progress", Message: "评论正在进行输入法组合，请确认或取消候选后重试"}
	}
	if store == nil {
		return collaboration.Request{}, false, &feature.Rejection{Code: "input_save_failed", Message: "评论草稿存储不可用，已保留当前页面"}
	}
	if _, pending := local.Pending(capture.Request.DraftID); pending {
		return collaboration.Request{}, false, &feature.Rejection{Code: "input_save_failed", Message: "评论草稿尚未保存，请先重试保存"}
	}
	if !modified {
		return collaboration.Request{}, false, nil
	}
	state := ReadContext(store, "collaboration.draft", capture.Request, pageID)
	current, _, err := DraftRequest(state, space, pageID, capture.Editing)
	if err != nil || current.DraftID != capture.Request.DraftID {
		return collaboration.Request{}, false, &feature.Rejection{Code: "stale_input", Message: "评论草稿目标已变化，未覆盖原草稿"}
	}
	if current.Title == capture.Request.Title && current.Body == capture.Request.Body {
		return collaboration.Request{}, false, nil
	}
	titleChanged := capture.Request.Title != capture.BeforeTitle
	bodyChanged := capture.Request.Body != capture.BeforeBody
	if (titleChanged && current.Title != capture.BeforeTitle && current.Title != capture.Request.Title) || (bodyChanged && current.Body != capture.BeforeBody && current.Body != capture.Request.Body) {
		return collaboration.Request{}, false, &feature.Rejection{Code: "stale_input", Message: "评论草稿已由其他操作更新，未覆盖新内容"}
	}
	beforeTitle, beforeBody := current.Title, current.Body
	if titleChanged {
		current.Title = capture.Request.Title
	}
	if bodyChanged {
		current.Body = capture.Request.Body
	}
	if current.Title == beforeTitle && current.Body == beforeBody {
		return collaboration.Request{}, false, nil
	}
	return current, true, nil
}

// ReconcileInput can carry an unseen edit through an autosave, but explicit
// publication requires that the displayed fields match the latest draft.
func ReconcileInput(local Local, before, current collaboration.Request, action string, r *collaboration.Request) bool {
	if d, ok := local.Pending(current.DraftID); ok {
		current.Title, current.Body = d.Title, d.Body
	}
	merge := func(value *string, before, latest string) bool {
		if latest == before || latest == *value {
			return true
		}
		if action == "composer.publish" || *value != before {
			return false
		}
		*value = latest
		return true
	}
	return merge(&r.Title, before.Title, current.Title) && merge(&r.Body, before.Body, current.Body)
}

// TodoHandoff returns both the page to protect and whether reuse settled
// the question. A nil page with handled=true means the editor is preserved.
func TodoHandoff[P comparable](route, target string, newTodo, activate bool, anchor collaboration.Anchor, origin P, destination func(P) P, current func() P, notes func(P) State) (P, bool) {
	var none P
	locate := anchor.Kind == "todo"
	if !locate && (route != "todo.open" || newTodo) {
		return none, false
	}
	if locate {
		target = anchor.Todo
	}
	if dest := destination(origin); dest != none {
		active := current()
		if dest != active {
			return active, true
		}
		if target != "" {
			state := notes(dest)
			if target != state.List().Selected || state.Editing() != "" {
				return active, true
			}
		}
		return none, true
	}
	if locate && activate {
		return origin, true
	}
	return none, false
}

// A handoff rejected before a read replaces the display keeps the original
// save error for the user and a shared blocked status for the task and command.
func PublicationFailure(err error) *feature.Rejection {
	if err == nil {
		return nil
	}
	return &feature.Rejection{Code: "input_blocked", Message: err.Error()}
}

func (input Input) Saved(completed bool, stillEditing func(string) bool) error {
	if !completed {
		return &feature.Rejection{Code: "input_save_failed", Message: "评论输入尚未保存，已保留当前页面；请重试保存草稿"}
	}
	if !stillEditing(input.Editing) {
		return &feature.Rejection{Code: "stale_input", Message: "评论输入所属页面已变化，请重试"}
	}
	return nil
}
