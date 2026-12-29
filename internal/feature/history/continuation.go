package history

import (
	"fmt"
	"xggit/internal/gitread"
)

// Continuation retains no execution. Remembering the search and the page
// precedes navigation; navigation takes precedence over detail and recents.
type Continuation struct{ Search, Page, Advance, Recent, Detail bool }

func AfterRead(record, more, visit, advance, recent, needsFiles bool) Continuation {
	return Continuation{Search: record && !more, Page: visit, Advance: advance, Recent: !advance && recent, Detail: !advance && needsFiles}
}
func (q Queries) Retry(page RetryContext) (*QueryFailure, error) {
	if reason := q.RetryDisabled(page); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	return q.Failed(), nil
}
func (q *QueryFailure) CodeSearch() bool { return q.Kind == "code" }

type InputRoute struct{ Convert, OpenCode, Search, Record bool }

func (v *InputChange) Route(id, mode, route string) InputRoute {
	open := route == "code.search"
	search := !open && id == "history.search" && v.Kind() == "版本代码"
	return InputRoute{Convert: mode == "convert", OpenCode: open, Search: search, Record: !open && !search && id == "history.search"}
}
func (s State) MetadataRow(id string, idx *gitread.HistoryIndex, e Enrichment) gitread.Commit {
	for _, co := range s.All() {
		if co.OID == id {
			return e.Full(idx, co)
		}
	}
	return gitread.Commit{}
}

// Only the command lifecycle and the original undo coordinator are permitted
// to dispatch a new history read. Snapshot loading has a distinct entry.
func CommandRead(command, undo bool) bool { return command || undo }
