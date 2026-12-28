package cli

import (
	"slices"
)

type PublicJobs struct{ History, Detail, Metadata, File Job }

func (v *View[W]) ProjectJobs(include []string, comparison, history bool, table func() *W, window func() (*W, string), snapshot func() PublicJobs) {
	if !slices.Contains(include, "jobs") {
		return
	}
	if comparison {
		v.HistoryWindow = table()
	} else if history {
		v.HistoryWindow, v.HistoryResult = window()
	}
	jobs := snapshot()
	for _, job := range [...]Job{jobs.History, jobs.Detail, jobs.Metadata, jobs.File} {
		if job.Loading {
			v.Jobs = append(v.Jobs, job.Name)
		}
	}
}

// ViewAccess is borrowed for a single projection. Asking for find alone
// must not disclose filter expressions, complete counts or other scopes.
type ViewAccess struct {
	Include                                             []string
	Local, History, Comparison, Registered, ContentRead bool
	Scope                                               Scope
}

func (v *View[W]) ProjectActions(a ViewAccess, show, mark, find func() string, reading func() bool) {
	if !slices.Contains(a.Include, "actions") || v.View == "" {
		return
	}
	v.Actions = map[string]string{"ui.show": show(), "ui.mark.set": mark()}
	availability := find()
	v.Actions["ui.find"] = availability
	if a.Local && a.History && !a.Comparison {
		v.Actions["ui.filter"], v.Actions["ui.background"] = availability, availability
		if availability == "available" && reading() {
			v.Actions["ui.background"] = "view_not_ready"
		}
	}
}
func (v *View[W]) ProjectSearch(a ViewAccess, observe func() FindView[W], describe func(FindView[W]) Data) {
	search := a.Local && slices.Contains(a.Include, "search") && a.Scope.CanWrite() && a.Registered && a.ContentRead && a.History && !a.Comparison
	find := slices.Contains(a.Include, "find")
	if search || find {
		view := observe()
		if search {
			v.Search = describe(view)
		}
		if find {
			v.Find = &view
		}
	}
}
