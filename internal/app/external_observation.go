package app

import (
	"context"
	"maps"
	"slices"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

const externalCheckInterval = 5 * time.Second
const externalSSHInterval = 15 * time.Second
const externalEventDebounce = time.Second

type externalMonitor struct {
	foreground bool
	generation uint64
}

// Polls and automatic page redraws belong to a continuous visible selection.
// A page-addressed user read has its own owner and can finish while hidden.
type externalDisplay struct {
	navigationFocus
	window uint64
}

func (a *App) externalDisplay() externalDisplay {
	display := externalDisplay{navigationFocus: a.navigationFocus()}
	if a.externalMonitor != nil {
		display.window = a.externalMonitor.generation
	}
	return display
}

type externalPageRead struct {
	display externalDisplay
	key     string
}

func (a *App) externalPageReadCurrent(read *externalPageRead, s *session, p *page) bool {
	return read == nil || a.externalForeground() && a.foregroundPage(s, p) && read.display == a.externalDisplay() && !a.externalCommandPending() && read.key == externalPageKey(s, p)
}

func externalInterval(repo *gitread.Repo) time.Duration {
	if repo.Endpoint.Host != "" {
		return externalSSHInterval
	}
	return externalCheckInterval
}

func (a *App) externalForeground() bool {
	return a.externalMonitor == nil || a.externalMonitor.foreground
}

// A suspended monitor, or one with no active repository, may never reach
// the next poll. Drop the obsolete owner when the workspace is installed.
func (a *App) releaseRemovedExternalOwner() {
	if a.externalOwner == nil || a.sessions.Contains(a.externalOwner) {
		return
	}
	if state := a.externalOwner.external; state != nil && state.job.Busy {
		state.job.Stop()
	}
	a.externalOwner = nil
	a.observedDisplay = externalDisplay{}
	a.externalPath = ""
}

func (a *App) setExternalForeground(active bool) {
	if a.externalMonitor == nil {
		a.externalMonitor = &externalMonitor{}
	}
	if a.externalMonitor.foreground != active {
		a.externalMonitor.generation++
	}
	a.externalMonitor.foreground = active
	if !active {
		for _, s := range a.sessions.All() {
			if s.external != nil {
				s.external.job.Stop()
			}
		}
	}
}

func (s *externalRepository) failed(repo *gitread.Repo, err error) {
	s.issue = err.Error()
	s.failures++
	delay := min(externalInterval(repo)*time.Duration(1<<min(s.failures-1, 5)), 2*time.Minute)
	s.next = time.Now().Add(delay)
}

type externalRepository struct {
	failures int
	job      cmdexec.Slot
	next     time.Time
	observed gitread.RepositoryObservation
	working  bool
	ready    bool
	checked  time.Time
	issue    string
	location string
}
type UIRepositoryFreshness struct {
	Paused      bool   `json:"paused"`
	NextCheck   string `json:"nextCheck,omitempty"`
	Supported   bool   `json:"supported"`
	Checking    bool   `json:"checking"`
	Pending     bool   `json:"pending"`
	LastChecked string `json:"lastChecked,omitempty"`
	Error       string `json:"error,omitempty"`
}
type externalRead struct {
	display           externalDisplay
	manual            bool
	owner             *session
	repo              *gitread.Repo
	ownerRepo         *gitread.Repo
	page              *page
	state             *externalRepository
	resources         taskResources
	epoch, generation uint64
	working           bool
	path              string
	contentPath       string
	ready             bool
	baseline          gitread.RepositoryObservation
}

func (a *App) repositoryFreshness(s *session) UIRepositoryFreshness {
	v := UIRepositoryFreshness{Supported: s.unavailable == nil, Paused: !a.externalForeground() || a.current() != s}
	if s.external != nil {
		v.Checking, v.Error = s.external.job.Busy, s.external.issue
		if !s.external.next.IsZero() {
			v.NextCheck = s.external.next.UTC().Format(time.RFC3339)
		}
		if !s.external.checked.IsZero() {
			v.LastChecked = s.external.checked.UTC().Format(time.RFC3339)
		}
	}
	for _, p := range s.pages.All() {
		v.Pending = v.Pending || p.externalDirty || p.refreshPending
	}
	return v
}

func (a *App) startExternalMonitor() {
	a.heap = newDesktopHeap()
	a.externalMonitor = &externalMonitor{foreground: a.win.IsFocused() && !a.win.IsMinimized()}
	done := make(chan struct{})
	a.win.OnClosed(func() {
		close(done)
		a.heap.stop()
		for _, s := range a.sessions.All() {
			if s.external != nil {
				s.external.job.Stop()
			}
		}
	})
	a.win.OnFocus(func() {
		a.win.Update(func() {
			a.setExternalForeground(true)
			a.maintainExternalReads()
		})
	})
	pause := func() { a.win.Update(func() { a.setExternalForeground(false) }) }
	a.win.OnBlur(pause)
	a.win.OnMinimize(pause)
	go func() {
		ticker := time.NewTicker(externalCheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				a.win.Update(func() {
					a.maintainDesktopHeap()
					a.maintainExternalReads()
					a.maintainLocalUpdateInbox()
				})
			}
		}
	}()
}

func externalWorkingPage(p *page) bool {
	return p != nil && (p.kind == pagekind.Working || p.Comparison.Scope != "" || p.Comparison.New == "WORKTREE")
}

// Called by application lifecycle maintenance, never by a view projection.
// Only the current repository is polled; inactive pages retain their dirty bit.
func (a *App) maintainExternalReads() {
	if !a.externalForeground() || a.closing || a.win == nil && a.uiPost == nil || a.commands.active != nil || a.openJob.Busy {
		return
	}
	if a.externalCommandPending() {
		return
	}
	s := a.current()
	if s == nil || s.unavailable != nil {
		return
	}
	p := s.current()
	a.maintainCollaborationIndex(s, p)
	a.maintainWorkingCommentLocations(s, p)
	display := a.externalDisplay()
	if a.externalOwner != s || a.observedDisplay != display || p != nil && a.externalPath != p.currentPath {
		if a.externalOwner != nil && a.externalOwner.external != nil {
			a.externalOwner.external.job.Stop()
		}
		a.externalOwner, a.observedDisplay = s, display
		if p != nil {
			a.externalPath = p.currentPath
		}
		if s.external != nil && s.external.issue == "" {
			s.external.next = s.external.checked.Add(externalEventDebounce)
		}
	}
	if p == nil || p.restorePending() || p.primaryJob.Busy || p.detailJob.Busy || p.fileJob.Busy || p.treeJob.Busy {
		return
	}
	if s.external == nil {
		s.external = &externalRepository{}
	}
	state := s.external
	observedRepo := p.repo
	if state.location != observedRepo.Location() {
		if state.job.Busy {
			return
		}
		state.ready = false
		if state.issue == "" {
			state.next = time.Time{}
		}
		state.location = observedRepo.Location()
	}
	// A saved list that could not be read keeps its target for a refresh.
	if p.externalDirty && p.listTarget() == nil && !p.refreshPending && !state.job.Busy && state.issue == "" {
		// A blocked body remains dirty, but must not start another Git read on
		// every frame while the same native input still prevents publication.
		if input, ok := a.captureCollaborationInput(s, p); ok {
			_, pending := a.collaboration.pending[input.Request.DraftID]
			if input.Composing || input.Queued || input.Modified || pending {
				return
			}
		}
		a.readExternalPage(s, p)
		return
	}
	working := externalWorkingPage(p)
	if state.job.Busy || time.Now().Before(state.next) && (state.issue != "" || state.working == working && !p.refreshPending) {
		return
	}
	state.next = time.Now().Add(externalInterval(observedRepo))
	read := &externalRead{display: display, manual: p.refreshPending, owner: s, ownerRepo: s.repo, page: p, repo: observedRepo, state: state, epoch: s.commandEpoch, working: working, path: p.currentPath, ready: state.ready, baseline: state.observed, resources: a.snapshotReadResources(observedRepo.Location())}
	read.contentPath = p.currentPath
	if p.file.Mode == "160000" || p.file.Status == "submodule" || p.module != nil {
		read.contentPath = "" // gitlink changes are covered by Git status, not file reads
	}
	if read.resources.err != nil {
		state.failed(observedRepo, read.resources.err)
		return
	}
	a.runTask(nil, nil, &state.job, s.repo.Location(), "observe-repository", read.resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		ctx, cancel := context.WithTimeout(ctx, max(10*time.Second, externalInterval(read.repo)))
		defer cancel()
		var finger gitread.RepositoryObservation
		var err error
		finger, err = read.repo.Observe(ctx, working, read.contentPath)
		var fresh historyread.Repository
		if err == nil && (read.manual || !read.ready || finger.References != read.baseline.References) {
			fresh, err = historyread.Discover(ctx, read.repo.Location(), read.repo.Identity())
		}
		return func() { a.installExternalObservation(read, finger, fresh, err) }, err
	})
	read.generation = state.job.Seq
}

func (a *App) installExternalObservation(read *externalRead, fingerprint gitread.RepositoryObservation, fresh historyread.Repository, err error) {
	s := read.owner
	state := read.state
	if !a.externalForeground() || a.closing || !a.foregroundPage(s, read.page) || a.externalDisplay() != read.display || s.repo != read.ownerRepo || read.working && read.page.currentPath != read.path || s.commandEpoch != read.epoch || s.external != state || state.job.Seq != read.generation || a.taskBinding != read.resources.binding || a.commands.active != nil || a.commands.activeTask != nil || a.externalCommandPending() {
		return
	}
	state.checked = time.Now()
	if err != nil {
		state.failed(read.repo, err)
		return
	}
	state.issue = ""
	state.next = time.Now().Add(externalInterval(read.repo))
	if read.manual {
		read.page.refreshPending = false
		read.page.externalDirty = true
	}
	refsChanged := state.ready && fingerprint.References != state.observed.References
	if fresh.Repo != nil {
		if fresh.Repo.Identity() != read.repo.Identity() {
			state.issue = "仓库身份已变化，保留原页面"
			return
		}
		if !state.ready {
			refsChanged = cmdkernel.Key(s.refs) != cmdkernel.Key(fresh.Refs) || read.repo.Head != fresh.Repo.Head || read.repo.Branch != fresh.Repo.Branch
		}
		s.updateWorktreeRepository(fresh.Repo)
		s.refs, s.worktrees, s.stashes = fresh.Refs, fresh.Worktrees, fresh.Stashes
		for _, p := range s.pages.All() {
			p.referenceKey = ""
		}
	}
	workChanged := read.working && (!state.ready || !state.working || fingerprint.Worktree != state.observed.Worktree)
	state.observed, state.ready, state.working = fingerprint, true, read.working
	pages := s.pages.Snapshot()
	for _, p := range s.workPages {
		pages = append(pages, p)
	}
	for _, p := range pages {
		if refsChanged && (hasHistory(p) || externalWorkingPage(p)) || workChanged && externalWorkingPage(p) && p.repo.Location() == read.repo.Location() {
			p.externalDirty = true
		}
	}
	if !read.page.externalDirty {
		state.failures = 0
	}
}

// Includes unsubmitted input and live reading to reject a late result after
// typing, scrolling, changing scope/selection or replacing the original page.
func externalPageKey(s *session, p *page) string {
	saved := capturePage(p)
	slices.Sort(saved.Selected)
	slices.Sort(saved.OpenDirs)
	return cmdkernel.Key([]any{saved, p.included, p.hidden})
}

func (a *App) readExternalPage(s *session, p *page) {
	resources := a.snapshotReadResources(p.repo.Location())
	if resources.err != nil {
		s.external.failed(p.repo, resources.err)
		return
	}
	saved := capturePage(p)
	if p.repo.Path == s.repo.Path {
		p.pageState = p.withRepo(s.repo)
	}
	if hasHistory(p) {
		q := restoreHistoryQuery(s, p, saved, a.historyBatchSize())
		plan := &historyReadPlan{owner: s, page: p, repo: p.repo, guard: a.liveOpenPageGuard(s, p), saved: &saved,
			read:       historyread.WindowRequest{Query: q, All: a.prefs.HistoryBatch == 0, RestoreCount: saved.LoadedCount, AutoLimit: a.prefs.AutoHistoryLimit, Folds: maps.Clone(p.folds), Anchors: append(append([]string{saved.TopCommit, saved.Commit}, saved.Selected...), externalHistoryBoundary(p)...)},
			selectedID: p.commit.OID, restoredCommit: p.commit, requestedFilter: p.historyBaseline(s)}
		plan.snapshot, plan.resources = true, resources
		plan.external = &externalPageRead{display: a.externalDisplay(), key: externalPageKey(s, p)}
		a.beginHistoryRead(plan, nil)
		return
	}
	if externalWorkingPage(p) {
		p.reopenFile(p.currentPath)
		// A worktree directory cache is not immutable across external edits.
		p.directoryCache = nil
		plan, err := a.prepareDetailRead(p, nil)
		if err != nil {
			s.external.failed(p.repo, err)
			return
		}
		plan.snapshot, plan.preserveOnFileError, plan.resources = true, true, resources
		if p.kind == pagekind.Compare && p.ReadingTarget.StandaloneWorktreeFile(p.currentPath) {
			plan.kind = detailSide
			plan.file = p.file
		}
		saved.liveViewport = true
		plan.external = &externalPageRead{display: a.externalDisplay(), key: externalPageKey(s, p)}
		plan.reading = &saved
		a.beginDetailRead(plan, nil)
		return
	}
	p.externalDirty = false
}

func (a *App) externalCommandPending() bool {
	for _, e := range a.commands.executions {
		if e.Kernel != nil && e.Kernel.Running() {
			return true
		}
	}
	return false
}

func externalHistoryBoundary(p *page) []string {
	if len(p.commits) == 0 {
		return nil
	}
	return []string{p.commits[0].OID, p.commits[len(p.commits)-1].OID}
}
