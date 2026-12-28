package app

// Cross-feature coordination. Connect the versions window to its selected repository and
// guarded file-list read.

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/versions"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/navigationview"
)

// versionsHost serves the window that opens a file of one version.
type versionsHost struct{ featureHost }

func (a *App) versionsHost() versions.Host { return versionsHost{featureHost{a}} }

func (h versionsHost) Versions() *versions.Engine { return &h.a.versions }
func (h versionsHost) HasWindow() bool            { return h.a.win != nil || h.a.uiPost != nil }

func (h versionsHost) Selection() string {
	focus := h.a.navigationFocus()
	return fmt.Sprintf("%d:%d", focus.repository, focus.page)
}

func (h versionsHost) Front() (versions.Repository, bool) {
	s := h.a.current()
	return versionsRepository{h.a, s}, s != nil && s.repo != nil && s.current() != nil
}

func (h versionsHost) Repository(id uint64) (versions.Repository, bool) {
	for _, s := range h.a.sessions.All() {
		if s.repo != nil && s.commandIdentity() == id {
			return versionsRepository{h.a, s}, true
		}
	}
	return nil, false
}

func (h versionsHost) Reading(scene string) (navigationview.Reading, bool) {
	if h.a.navigationUI == nil {
		return navigationview.Reading{}, false
	}
	report, ok := h.a.navigationUI.FilePickerReading(scene)
	return report.Reading, ok
}

func (h versionsHost) Uncover(e *cmdexec.Execution) {
	h.a.coordinatePanelClose(e, "navigator")
	h.a.coordinatePanelClose(e, "commands")
}

type versionsRepository struct {
	a *App
	s *session
}

func (r versionsRepository) ID() uint64             { return r.s.commandIdentity() }
func (r versionsRepository) Front() bool            { return r.a.current() == r.s }
func (r versionsRepository) Available() bool        { return !r.s.unavailable.Present() }
func (r versionsRepository) Is(name string) bool    { return r.a.catalogSessionMatches(r.s, name) }
func (r versionsRepository) Name() string           { return repoName(r.s) }
func (r versionsRepository) Slot() *cmdexec.Slot    { return &r.s.versionFilesJob }
func (r versionsRepository) Guard() cmdkernel.Guard { return r.a.liveOpenPageGuard(r.s, r.s.current()) }
func (r versionsRepository) Source() versions.Source {
	v := versions.Source{Common: r.s.repo.Identity(), Worktree: r.s.repo.Path}
	if ref, ok := r.a.catalogLookup(r.s.repo.Location()); ok {
		v.Catalog = ref.SourceID
	}
	return v
}

func (r versionsRepository) Shown() string {
	if p := r.s.current(); p != nil {
		if historyread.FixedRevision(p.CommitID()) {
			return p.CommitID()
		}
		if rev := codeSearchRevision(r.s, p); historyread.FixedRevision(rev) {
			return rev
		}
	}
	return r.s.repo.Head
}

func (r versionsRepository) Configuration() string {
	executor, err := r.a.configuredExecutionForLocation(r.s.repo.Location())
	message := ""
	if err != nil {
		message = err.Error()
	}
	return cmdkernel.Key([]any{executor, message})
}

func (r versionsRepository) Reader() (versions.Reader, error) {
	repo := r.s.repo
	binding, err := r.a.bindingForTask(r.a.executionForLocation(repo.Location()))
	return versions.Reader{Binding: binding, Location: repo.Location(), Files: func(ctx context.Context, revision string) (string, []gitread.File, error) {
		commit, err := repo.Resolve(ctx, revision)
		if err != nil {
			return "", nil, err
		}
		files, err := repo.Tree(ctx, commit)
		return commit, files, err
	}}, err
}

func (s *session) stopVersionFilesRead()               { s.versionFilesJob.Stop() }
func (s *session) versionFilesReadSlot() *cmdexec.Slot { return &s.versionFilesJob }

func (a *App) deferVersionFocus() {
	a.versions.State = a.versions.State.WithQueryFocus()
}
