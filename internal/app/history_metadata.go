package app

// Cross-feature coordination. Read metadata for a command without steering history selection
// or its detail job.

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

type historyMetadataRequest struct {
	owner *session
	page  *page
	row   gitread.Commit
}

// Resolve an unselected row without steering the current selection or its
// detail job. Publication remains on the requesting command and page lifetime.
func (a *App) readHistoryMetadata(e *cmdexec.Execution, request historyMetadataRequest, apply func(gitread.Commit) error) error {
	s, p := request.owner, request.page
	guard := a.liveOpenPageGuard(s, p)
	if guard.PageIncarnation == 0 || !historyread.FixedRevision(request.row.OID) {
		return fmt.Errorf("提交尚未读取或已不在该页面")
	}
	repo := p.repo
	a.taskRepo(p.metadataReadSlot(), repo, "load-commit-info", func(ctx context.Context) (func(), error) {
		full, err := repo.CompleteCommit(ctx, request.row)
		if err != nil {
			return nil, err
		}
		return func() {
			if a.commands.active != e || !guard.Matches(a.liveOpenPageGuard(s, p)) || p.repo != repo || full.OID != request.row.OID {
				e.Kernel.Cancel("superseded", "页面目标已变化，请重新选择")
				return
			}
			if err := apply(full); err != nil {
				e.Fail("commit_metadata_failed", err.Error())
			}
		}, nil
	})
	return nil
}
