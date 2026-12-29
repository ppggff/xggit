package discussion

import (
	"context"
	"fmt"
	"time"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/workingcommentread"
)

// WorkingRows exposes no update or map; all consumers use the same
// generation without rebuilding an index for each frame.
type WorkingRows struct {
	byID map[string]workingcommentread.Location
}

func (rows WorkingRows) Ready() bool { return rows.byID != nil }

// WorkingLocations owns the last accepted verification. Its rows are
// shared read-only with UI projections until a replacement is installed.
type WorkingLocations struct {
	key        string
	rows       map[string]workingcommentread.Location
	retryAfter time.Time
	revision   uint64
}

func (v WorkingLocations) Revision() uint64 { return v.revision }
func (v WorkingLocations) Count() int       { return len(v.rows) }
func (v WorkingLocations) Due(key string, now time.Time) bool {
	return key != v.key || !v.retryAfter.IsZero() && !now.Before(v.retryAfter)
}

// Updated takes ownership of the detached map returned by the worker.
func (v WorkingLocations) Updated(key string, rows map[string]workingcommentread.Location, wanted int, now time.Time) WorkingLocations {
	next := WorkingLocations{key: key, rows: rows, revision: v.revision + 1}
	if len(rows) != wanted {
		next.retryAfter = now.Add(15 * time.Second)
	}
	return next
}

func (c *Projection) WorkingKey(repo *gitread.Repo, detail uint64, worktree string) string {
	return cmdkernel.Key([]any{repo.Location(), repo.Head, detail, worktree, c.Generation()})
}
func (v WorkingLocations) Current(dirty, refresh, busy bool, issue string, key func() string) WorkingRows {
	if dirty || refresh || busy || issue != "" || v.key != key() {
		return WorkingRows{}
	}
	return WorkingRows{byID: v.rows}
}
func WorkingRow(rows WorkingRows, id string) workingcommentread.Location {
	if row, ok := rows.byID[id]; ok {
		return row
	}
	return workingcommentread.Location{Status: "pending"}
}

func (v WorkingLocations) Summary(kind pagekind.Kind, notes State, connected, full bool, read func() (*Projection, collaboration.Anchor, string, WorkingRows)) *UIWorkingComments {
	if !ObserveWorking(kind, notes.Open(), connected) {
		return nil
	}
	projection, anchor, location, rows := read()
	return projection.WorkingSummary(notes, anchor, location, rows.byID, v.revision, full)
}

func VerifyWorkingComment(ctx context.Context, repo *gitread.Repo, anchor collaboration.Anchor) (bool, error) {
	row := workingcommentread.Read(ctx, repo, map[string]collaboration.Anchor{"new": anchor})["new"]
	if anchor.Kind == "working" && row.EmptyScope {
		return true, nil
	}
	if row.Status != "current" || anchor.Kind == "line" && (row.Path != anchor.Path || row.Line != anchor.Line || row.End != anchor.EndLine) {
		return false, fmt.Errorf("工作区评论位置已变化或不可核对，原草稿保留")
	}
	return false, nil
}
