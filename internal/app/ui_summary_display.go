package app

// Cross-feature coordination. Project display-only fields around a single revision
// calculation.

import (
	"slices"
	"time"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/external"
	"xggit/internal/pagekind"
)

func maskOutputReader(f *appSummary) {
	v := f.state
	// The result may be this query itself. The output reader has a
	// separate document token and must not invalidate the model revision.
	f.readers = v.Readers
	isOutput := func(r UIReaderState) bool { return r.Scope == "command-output" }
	if slices.ContainsFunc(v.Readers, isOutput) {
		v.Readers = slices.DeleteFunc(slices.Clone(v.Readers), isOutput)
	}
}

func maskOperations(f *appSummary) {
	a := f.app
	v := f.state
	// Descriptive records have their own token. Keep user choices.
	f.operations = v.Operations
	v.Operations = a.operations.Choices(f.operations)
}

func maskOutput(f *appSummary) {
	v := f.state
	f.outputToken = v.CommandOutput.ProjectionToken
	v.CommandOutput.ProjectionToken = ""
}

func maskFreshness(f *appSummary) {
	v := f.state
	f.freshness = make([]external.Freshness, len(v.Repositories))
	for i := range v.Repositories {
		f.freshness[i] = v.Repositories[i].Freshness
		v.Repositories[i].Freshness = external.Freshness{}
	}
}

func unmaskFreshness(f *appSummary) {
	v := f.state
	for i := range v.Repositories {
		v.Repositories[i].Freshness = f.freshness[i]
	}
}

func unmaskOutput(f *appSummary) {
	v := f.state
	v.CommandOutput.ProjectionToken = f.outputToken
}

func unmaskOperations(f *appSummary) {
	v := f.state
	v.Operations = f.operations
}

func unmaskOutputReader(f *appSummary) {
	v := f.state
	v.Readers = f.readers
}

func displayProgress(f *appSummary) {
	a := f.app
	v := f.state
	v.Activity.Progress = a.shellProgressUIState(time.Now())
}

func displayCommands(f *appSummary) {
	a := f.app
	v := f.state
	if f.mode == cli.PublicState {
		v.Commands = a.UICommands()
	}
}

func displayPageTargets(f *pageSummary) {
	a := f.frame.app
	p := f.target.page
	page := f.state
	page.CopyTargets = a.copyTargets(p)
}

func displayPageComments(f *pageSummary) {
	a := f.frame.app
	s := f.target.owner
	p := f.target.page
	page := f.state
	if p.kind == pagekind.Working {
		page.WorkingComments = a.workingCommentsUIState(s, p, true)
	}
}

func displayPageCollections(f *pageSummary) {
	p := f.target.page
	page := f.state
	if f.frame.mode == cli.PublicState {
		page.Applied = p.timeline.Query()
		page.Selected = slices.Clone(p.observation.selected)
	}
}
