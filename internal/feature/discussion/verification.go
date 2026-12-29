package discussion

import (
	"context"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/workingcommentread"
)

// Verification is a frozen worker request. The command candidate stays on the
// UI thread. Only its matching result may authorize a publication or delete.
type Verification struct {
	anchor   collaboration.Anchor
	thread   string
	deleting bool
}

func (v *Change) Verification() (Verification, bool) {
	if a, ok := v.verifyPublish(); ok {
		return Verification{anchor: a}, true
	}
	if id, a, ok := v.verifyDelete(); ok {
		return Verification{anchor: a, thread: id, deleting: true}, true
	}
	return Verification{}, false
}
func (v Verification) Task() string {
	if v.deleting {
		return "verify-historical-comment"
	}
	return "verify-comment-location"
}
func (v Verification) FailureCode() string {
	if v.deleting {
		return "comment_delete_failed"
	}
	return "comment_publish_failed"
}

type Evidence struct {
	check     Verification
	status    string
	scopeOnly bool
}

func (v Verification) Read(ctx context.Context, repo *gitread.Repo) (Evidence, error) {
	result := Evidence{check: v}
	if v.deleting {
		row := workingcommentread.Read(ctx, repo, map[string]collaboration.Anchor{v.thread: v.anchor})[v.thread]
		result.status = row.Status
		return result, nil
	}
	only, err := VerifyWorkingComment(ctx, repo, v.anchor)
	result.scopeOnly = only
	return result, err
}

// Accept checks against the latest displayed contents, never the worker's
// copy of the document. Deletion additionally requires the exact repository.
func (v *Change) Accept(result Evidence, sameRepository bool, notes State, content func() Content) *feature.Rejection {
	check, ok := v.Verification()
	if result.check.deleting {
		if !ok || check != result.check || !sameRepository || !v.verifiedDelete(notes, result.status) {
			return &feature.Rejection{Code: "comment_location_changed", Message: "原位置已变化或暂不可核对，未删除话题"}
		}
	} else if !ok || check != result.check || !v.verifiedPublish(content(), result.scopeOnly) {
		return &feature.Rejection{Code: "stale_comment_anchor", Message: "评论位置已变化，草稿保留"}
	}
	return nil
}
