package workspace

import (
	"encoding/json"
	"maps"
	"reflect"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/workspacesnapshot"
)

// ClosedPage recognizes an actual closure, including legacy snapshots that
// were allowed to load with an invalid insertion point but cannot be run.
type ClosedPage struct{}

func (ClosedPage) Kind() string                      { return string(UndoClosePage) }
func (ClosedPage) Origin() string                    { return "page.closed" }
func (r ClosedPage) Matches(e cmdkernel.Effect) bool { return e.Kind == r.Origin() }
func (ClosedPage) Valid(pageID, savedID string, index int, execute bool) bool {
	return pageID == savedID && index >= 0 && (!execute || index != 0)
}
func (ClosedPage) Blocked(redo, exists, active, unchanged bool) string {
	if !redo && exists {
		return "页面已经存在"
	}
	if redo && (!exists || !active || !unchanged) {
		return "页面已变化，请先返回原页面"
	}
	return ""
}

// SamePage ignores automatic reading geometry. The two neighboring features
// supply their own comparisons for reference selection and filter intent.
func SamePage(a, b workspacesnapshot.AppSavedPage, sameSidebar, sameQuery bool) bool {
	return reflect.DeepEqual(a.ReadingOptions, b.ReadingOptions) && sameSidebar &&
		a.ReferenceMode == b.ReferenceMode && maps.Equal(a.Included, b.Included) && maps.Equal(a.Hidden, b.Hidden) &&
		reflect.DeepEqual(a.Selected, b.Selected) && a.FileFilter == b.FileFilter && a.DiffContext == b.DiffContext &&
		a.Mode == b.Mode && a.Preview == b.Preview && a.Side == b.Side && a.OnlyFile == b.OnlyFile && a.FullContext == b.FullContext &&
		a.FilesHidden == b.FilesHidden && a.DetailsHidden == b.DetailsHidden && reflect.DeepEqual(a.Inputs, b.Inputs) &&
		a.PageID == b.PageID && a.Path == b.Path && a.Kind == b.Kind && a.Commit == b.Commit &&
		a.SourceRev == b.SourceRev && a.CurrentPath == b.CurrentPath && a.Comparison == b.Comparison && sameQuery
}

// ClosedSnapshot preserves the legacy JSON payload and its size limit.
// A page can still close if its reading cannot be kept for undo.
func ClosedSnapshot[T any](v T) *T {
	data, err := json.Marshal(v)
	if err != nil || len(data) > 256<<10 {
		return nil
	}
	var copy T
	if json.Unmarshal(data, &copy) != nil {
		return nil
	}
	return &copy
}

// ValidClosed checks the detached record before reading its page ID.
func ValidClosed[S any](id string, s *S, index int, execute bool, pageID func(*S) string) bool {
	return s != nil && (ClosedPage{}).Valid(id, pageID(s), index, execute)
}

// Reopening clones only an actual reopen. Redo is bound to an existing
// live page, never to a copy of the saved page.
func Reopening[S any](redo bool, closed *S, clone func(S) (S, error)) (*S, error) {
	if redo {
		return nil, nil
	}
	saved, err := clone(*closed)
	if err != nil {
		return nil, err
	}
	return &saved, nil
}
func PageRepository(path string, owner *gitread.Repo) *gitread.Repo {
	repo := gitread.Placeholder(path)
	repo.Common, repo.Endpoint = owner.Common, owner.Endpoint
	return repo
}
