package app

import (
	"errors"
	"reflect"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
)

func TestExternalScheduleReleasesRemovedSession(t *testing.T) {
	for _, route := range []string{"close", "replacement"} {
		t.Run(route, func(t *testing.T) {
			a, s, p := selectionFixture(t, 1, 40)
			a.setExternalForeground(false)
			a.externalOwner, a.observedDisplay, a.externalPath = s, a.externalDisplay(), "file"
			stopped := false
			s.external = &externalRepository{job: cmdexec.Slot{Busy: true, Cancel: func() { stopped = true }}}
			a.workspaceTabs(s).install(a)
			if a.externalOwner != s || a.externalPath != "file" || stopped {
				t.Fatal("live observer was discarded")
			}
			if route == "close" {
				a.workspaceTabs(s).closeRepositories([]*session{s}).install(a)
			} else {
				replacement := &session{repo: p.repo}
				a.installRepositoryOrder([]*session{replacement}, replacement)
			}
			if !stopped || a.externalOwner != nil || a.observedDisplay != (externalDisplay{}) || a.externalPath != "" {
				t.Fatal("retired repository retained by the suspended external observer")
			}
		})
	}
}

func TestExternalScheduleForegroundAndActivation(t *testing.T) {
	a, p, q := historyReadFixture(t)
	s := a.current()
	a.setExternalForeground(false)
	a.maintainExternalReads()
	if s.external != nil {
		t.Fatal("background admitted observation")
	}
	a.setExternalForeground(true)
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	if s.external == nil || s.external.checked.IsZero() {
		t.Fatal("foreground did not check")
	}
	// Finish the first refresh and then establish a stable observation.
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	other := newPage(p.repo, "other", "history")
	s.pages.Append(other)
	s.external.checked = time.Now().Add(-2 * time.Second)
	s.external.next = time.Now().Add(time.Hour)
	s.pages.SelectAt(1)
	a.maintainExternalReads()
	if !s.external.job.Busy {
		t.Fatal("page activation waited for old timer")
	}
	externalDrain(t, a, other, q)
	a.setExternalForeground(false)
	before := s.external.job.Seq
	a.maintainExternalReads()
	if s.external.job.Seq != before || !a.repositoryFreshness(s).Paused {
		t.Fatal("paused scheduler ran")
	}
	a.setExternalForeground(true)
	a.maintainExternalReads()
	if s.external.job.Busy {
		t.Fatal("rapid focus reentry bypassed debounce")
	}
}

func TestExternalScheduleRejectsLateBackgroundObservation(t *testing.T) {
	a, p, q := historyReadFixture(t)
	s := a.current()
	a.setExternalForeground(true)
	before := capturePage(p)
	a.maintainExternalReads()
	if !s.external.job.Busy {
		t.Fatal("not started")
	}
	a.setExternalForeground(false)
	fileSelectionApply(t, q)
	if !s.external.checked.IsZero() || !reflect.DeepEqual(before, capturePage(p)) {
		t.Fatal("background callback published")
	}
}

func TestExternalScheduleBackoffAndSSHSupport(t *testing.T) {
	a, p, _ := historyReadFixture(t)
	s := a.current()
	p.repo.Endpoint = gitread.SSHConfig{Host: "fixture"}
	state := &externalRepository{location: p.repo.Location()}
	s.external = state
	for i := 0; i < 8; i++ {
		state.failed(p.repo, errors.New("offline"))
	}
	if d := time.Until(state.next); d < 119*time.Second || d > 2*time.Minute {
		t.Fatal("retry unbounded", d)
	}
	if !a.repositoryFreshness(s).Supported || externalInterval(p.repo) != 15*time.Second {
		t.Fatal("SSH not scheduled")
	}
	a.externalOwner = s
	a.observedDisplay = a.externalDisplay()
	s.external.checked = time.Now().Add(-time.Hour)
	// Selecting another tab must not bypass a failure backoff.
	other := newPage(p.repo, "other", "working")
	s.pages.Append(other)
	s.pages.SelectAt(1)
	other.refreshPending = true // delayed manual refresh also respects failed-read backoff
	a.maintainExternalReads()
	if s.external.job.Busy {
		t.Fatal("tab switch bypassed backoff")
	}
	different := *p.repo
	different.Path += "-other-worktree"
	other.repo = &different
	a.maintainExternalReads()
	if state.job.Busy || time.Until(state.next) < 119*time.Second {
		t.Fatal("worktree switch bypassed failure backoff")
	}
}

func TestExternalScheduleRepositorySwitchCancelsOldObservation(t *testing.T) {
	a, p, q := historyReadFixture(t)
	s := a.current()
	a.setExternalForeground(true)
	otherApp, other, _ := historyReadFixture(t)
	second := otherApp.current()
	a.sessions.Append(second)
	before := capturePage(p)
	a.maintainExternalReads()
	if !s.external.job.Busy {
		t.Fatal("first repo not checking")
	}
	a.sessions.SelectAt(1)
	a.maintainExternalReads()
	if s.external.job.Busy || second.external == nil || !second.external.job.Busy {
		t.Fatal("switch did not transfer observation")
	}
	// Both queues belong to the same App runner, regardless of fixture origin.
	fileSelectionApply(t, q)
	externalDrain(t, a, other, q)
	if !reflect.DeepEqual(before, capturePage(p)) {
		t.Fatal("old repo received late result")
	}
	if !a.repositoryFreshness(s).Paused || a.repositoryFreshness(second).Paused {
		t.Fatal("wrong current repo eligibility")
	}
}

func TestExternalScheduleProbeDoesNotResetPendingRefreshBackoff(t *testing.T) {
	a, p, q := historyReadFixture(t)
	s := a.current()
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	p.externalDirty = true
	s.external.failed(p.repo, errors.New("body read failed"))
	s.external.next = time.Time{}
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	if s.external.issue != "" || s.external.failures != 1 || !p.externalDirty {
		t.Fatal("successful probe reset pending body failure budget")
	}
	a.prefs.GitExecutable = "/missing/git"
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	if s.external.failures != 2 || time.Until(s.external.next) < 9*time.Second {
		t.Fatal("body failure did not back off", s.external.failures, s.external.issue)
	}
}
