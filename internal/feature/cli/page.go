package cli

import (
	"xggit/internal/cmdexec"
	"xggit/internal/pagekind"
)

// Loaded data and in-flight jobs are independent. A page being restored can
// have an old installed body and a job can finish without loading any data.
type PageContent struct {
	History, Blame, Search, Files, Directory   bool
	Source, Diff, Image, Markdown, Body, Large bool
	Pending                                    bool
}
type PageLoads struct{ History, Detail, File, Tree string }

func (c PageContent) Loads(primary, detail, file, tree cmdexec.LoadStatus, tag func() bool) PageLoads {
	v := PageLoads{
		History: LoadState(primary, c.History || c.Blame || c.Search || tag(), c.Pending),
		Detail:  LoadState(detail, c.Files, c.Pending),
		File:    LoadState(file, c.Source || c.Diff || c.Image || c.Markdown || c.Body, c.Pending),
		Tree:    LoadState(tree, c.Directory || c.Files, c.Pending),
	}
	if c.Large && !file.Busy && file.Err == "" {
		v.File = "deferred"
	}
	return v
}

// All pages supply collection keys. Only commit-list pages contribute a
// history selection and its displayed reading address.
func PageCollections(kind pagekind.Kind, query, selected string, history func()) Collections {
	keys := Collections{Query: query, Selected: selected}
	if kind.Traits().List == pagekind.Commits {
		history()
	}
	return keys
}
