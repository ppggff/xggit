package history

import (
	"context"
	"errors"
	"slices"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

// A metadata read observes one fixed revision. It never selects a row,
// changes detail mode or steers the page while completing the commit.
type MetadataRead struct {
	guard cmdkernel.Guard
	row   gitread.Commit
}

func MetadataFor(g cmdkernel.Guard, row gitread.Commit) (MetadataRead, error) {
	if g.PageIncarnation == 0 || !historyread.FixedRevision(row.OID) {
		return MetadataRead{}, errors.New("提交尚未读取或已不在该页面")
	}
	row.Parents = slices.Clone(row.Parents)
	return MetadataRead{g, row}, nil
}
func (m MetadataRead) Read(ctx context.Context, repo *gitread.Repo) (gitread.Commit, error) {
	return repo.CompleteCommit(ctx, m.row)
}
func (m MetadataRead) Matches(live cmdkernel.Guard, sameRepo bool, oid string) bool {
	return m.guard.Matches(live) && sameRepo && m.row.OID == oid
}
