package cli

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/historyread"
	"xggit/internal/workspacesnapshot"
)

// The guard belongs to the foreground list. Its lifetime includes leaving
// and returning to the page, including between frames. The page's reader
// token separately protects show, marks and relative file navigation.
type FindOwner struct {
	Source             cmdkernel.Owner
	Scene              string
	Revision, Steering uint64
}

func (o FindOwner) TodoToken(serial, generation uint64, index string, revision uint64, find workspacesnapshot.AppListFind, query, filter, tag, branch, selected string) string {
	return cmdkernel.Key([]any{o, serial, generation, index, revision, find, query, filter, tag, branch, selected})
}

type CommitFindVersion struct {
	Owner                       FindOwner
	Rows, Commit, Cursor        string
	Selection, Revision, Reveal uint64
	Find                        workspacesnapshot.AppListFind
}

// Comparison rows already identify their endpoints, gap and path.
func (v CommitFindVersion) CompareToken(visiting bool) string {
	return cmdkernel.Key([]any{v, visiting})
}

// Identical visible rows may be installed over a different full index. Use
// its identity inside the digest, without traversing the indexed commits.
type HistoryFindVersion struct {
	Table                    CommitFindVersion
	Index, Query             string
	WindowStart              int
	Draft                    historyread.Inputs
	Editing                  string
	Follow                   bool
	Filter, Locate           string
	Read, Intent, Background uint64
}

func (v HistoryFindVersion) Token() string { return cmdkernel.Key(v) }
