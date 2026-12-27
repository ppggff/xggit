package app

// Cross-feature coordination. Give repository-scoped commands the live session, page and
// ownership guard.

import (
	"fmt"

	"xggit/internal/cmdkernel"
)

// repositoryHost serves the features that keep something for one repository. It
// is bound to the repository and page that a command names.
type repositoryHost struct {
	featureHost
	owner *session
	page  *page
}

func (t availabilityContext) repositoryHost() repositoryHost {
	return repositoryHost{featureHost{t.App}, t.owner, t.page}
}

func (h repositoryHost) Ready() error {
	if h.owner == nil || h.owner.repo == nil || h.page == nil {
		return fmt.Errorf("目标仓库或页面已关闭，请重新选择")
	}
	if h.owner.unavailable.Present() {
		return fmt.Errorf("仓库暂不可用，请重试")
	}
	return nil
}

func (h repositoryHost) Guard() cmdkernel.Guard {
	s := h.owner
	if s == nil || !h.a.sessions.Contains(s) {
		return cmdkernel.Guard{}
	}
	s.commandIdentity()
	owner := cmdkernel.Owner{RepoIdentity: s.repo.Identity(), Worktree: s.repo.Path}
	if ref, ok := h.a.catalogRefForSession(s); ok {
		owner.SourceID = ref.SourceID
	}
	return cmdkernel.Guard{Owner: owner, SourceEpoch: s.commandEpoch}
}
