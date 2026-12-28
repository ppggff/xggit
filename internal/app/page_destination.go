package app

// Cross-feature coordination. Apply a prepared page operation using the original execution
// and target.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/pagekind"
)

type pageDestination struct {
	a *App
	e *cmdexec.Execution
	v *readLifecycleIntent
}

func (d pageDestination) Working()             { d.a.working(d.v.owner, d.v.origin) }
func (d pageDestination) Worktree(path string) { d.a.switchWorktree(d.v.owner, path, d.v.activate) }
func (d pageDestination) Reload(retry bool) error {
	if retry {
		return d.a.retryQuery(d.v.owner, d.v.origin)
	}
	d.a.refreshPage(d.e, d.v.owner, d.v.origin)
	return nil
}
func (d pageDestination) File(revision, path string, blame bool) {
	kind := pagekind.File
	if blame {
		kind = pagekind.Blame
	}
	d.a.filePage(d.v.owner, d.v.origin, revision, path, kind)
}
func (d pageDestination) Code(query string, regexp bool) {
	d.a.codeSearch(d.v.owner, d.v.origin, query, regexp)
}
func (d pageDestination) Match(path, line string) error {
	p := d.v.origin
	row, err := p.search.Named(path, line)
	if err != nil {
		return err
	}
	return d.a.openMatchedFile(d.v, p.search.Match(row))
}
func (d pageDestination) Stash(revision string) { d.a.stashPage(d.v.owner, d.v.origin, revision) }
func (d pageDestination) Module(revision, path string) {
	d.a.openSubmodulePage(d.v.owner, d.v.origin, revision, path)
}
func (d pageDestination) Pin() {
	p := d.v.origin
	q := newReadingPage(p.repo, "比较", p.Pinned(p.comparison().Commits()))
	if d.a.addReadingPage(d.v.owner, q) {
		d.a.readCommandDetail(d.e, q)
	}
}
func (d pageDestination) Artifact(kind string) error {
	if d.v.artifact == nil {
		return fmt.Errorf("缺少产物准备合同")
	}
	d.a.artifactPage(d.v.owner, d.v.artifact, kind)
	return nil
}
func (d pageDestination) Results() {
	if d.v.origin.Kind() == pagekind.Search {
		d.a.selectedSearchTab(d.v.owner, d.v.origin)
	} else {
		d.a.selectedHistoryTab(d.v.owner, d.v.origin)
	}
}
func (d pageDestination) Replay() { d.a.replaySearch(d.v.owner, d.v.origin, *d.v.record) }
