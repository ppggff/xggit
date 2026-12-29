package workspace

import (
	"xggit/internal/gitread"
	"xggit/internal/shellview"
)

// ShowUnavailable fills only the offline portion of a shell frame. Returning
// true lets the host bind an open command to its own current repository.
func (o Offline[S]) ShowUnavailable(v *shellview.Layout, repo *gitread.Repo, busy bool, text func(string) string) bool {
	if !o.Present() {
		return false
	}
	v.Unavailable = true
	v.UnavailableTitle = text("仓库暂不可用")
	v.Hint = text("检查仓库是否仍在原位置，以及当前连接是否可用。")
	v.Path, v.Error = repo.Path, o.Reason()
	v.Retry = shellview.Control{Key: "retry", Label: text("重试"), Disabled: busy}
	return !busy
}
