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
