package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/external"
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
)

func TestExternalScheduleReleasesRemovedSession(t *testing.T) {
	for _, route := range []string{"close", "replacement"} {
		t.Run(route, func(t *testing.T) {
			a, s, p := selectionFixture(t, 1, 40)
			a.setExternalForeground(false)
			a.externalWatch = externalWatch{s, external.Watching(a.externalDisplay(), "file")}
			watched := a.externalWatch
			stopped := false
			s.externalJob = cmdexec.Slot{Busy: true, Cancel: func() { stopped = true }}
			a.workspaceTabs(s).install(a)
			if a.externalWatch != watched || stopped {
				t.Fatal("live observer was discarded")
			}
			if route == "close" {
				a.workspaceTabs(s).closeRepositories([]*session{s}).install(a)
			} else {
				replacement := &session{repo: p.repo}
				a.installRepositoryOrder([]*session{replacement}, replacement)
			}
			if !stopped || a.externalWatch != (externalWatch{}) {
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
	if s.externalJob.Busy || !s.external.Next().IsZero() {
		t.Fatal("background admitted observation")
	}
	a.setExternalForeground(true)
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	if s.external.Checked().IsZero() {
		t.Fatal("foreground did not check")
	}
	// Finish the first refresh and then establish a stable observation.
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	other := newPage(p.repo, "other", "history")
	s.pages.Append(other)
	check := s.external.Check(p.repo, false, "", false)
	found, err := check.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	s.external, _ = s.external.Observed(time.Now().Add(-2*time.Second), check, found, nil, s.refs)
	s.external = s.external.CheckAt(time.Now().Add(time.Hour))
	s.pages.SelectAt(1)
	a.maintainExternalReads()
	if !s.externalJob.Busy {
		t.Fatal("page activation waited for old timer")
	}
	externalDrain(t, a, other, q)
	a.setExternalForeground(false)
	before := s.externalJob.Seq
	a.maintainExternalReads()
	if s.externalJob.Seq != before || !a.repositoryFreshness(s).Paused {
		t.Fatal("paused scheduler ran")
	}
	a.setExternalForeground(true)
	a.maintainExternalReads()
	if s.externalJob.Busy {
		t.Fatal("rapid focus reentry bypassed debounce")
	}
}

func TestExternalScheduleRejectsLateBackgroundObservation(t *testing.T) {
	a, p, q := historyReadFixture(t)
	s := a.current()
	a.setExternalForeground(true)
	before := capturePage(p)
	a.maintainExternalReads()
	if !s.externalJob.Busy {
		t.Fatal("not started")
	}
	a.setExternalForeground(false)
	if s.externalJob.Busy {
		t.Fatal("the check goes on while the window is away")
	}
	fileSelectionApply(t, q)
	if !s.external.Checked().IsZero() || !reflect.DeepEqual(before, capturePage(p)) {
		t.Fatal("background callback published")
	}
}

func TestExternalScheduleBackoffAndSSHSupport(t *testing.T) {
	a, p, _ := historyReadFixture(t)
	s := a.current()
	p.repo.Endpoint = gitread.SSHConfig{Host: "fixture"}
	s.external, _ = s.external.At(p.repo.Location()).Observed(time.Now().Add(-time.Hour), s.external.Check(p.repo, false, "", false), external.Found{}, errors.New("offline"), nil)
	for i := 0; i < 8; i++ {
		s.externalFailed(p.repo, errors.New("offline"))
	}
	if d := time.Until(s.external.Next()); d < 119*time.Second || d > 2*time.Minute {
		t.Fatal("retry unbounded", d)
	}
	if !a.repositoryFreshness(s).Supported || external.Interval(p.repo) != 15*time.Second {
		t.Fatal("SSH not scheduled")
	}
	a.externalWatch = externalWatch{owner: s, target: external.Watching(a.externalDisplay(), "")}
	// Selecting another tab must not bypass a failure backoff.
	other := newPage(p.repo, "other", "working")
	s.pages.Append(other)
	s.pages.SelectAt(1)
	other.refreshPending = true // delayed manual refresh also respects failed-read backoff
	a.maintainExternalReads()
	if s.externalJob.Busy {
		t.Fatal("tab switch bypassed backoff")
	}
	different := *p.repo
	different.Path += "-other-worktree"
	other.repo = &different
	a.maintainExternalReads()
	if s.externalJob.Busy || time.Until(s.external.Next()) < 119*time.Second {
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
	if !s.externalJob.Busy {
		t.Fatal("first repo not checking")
	}
	a.sessions.SelectAt(1)
	a.maintainExternalReads()
	if s.externalJob.Busy || !second.externalJob.Busy {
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
	s.externalFailed(p.repo, errors.New("body read failed"))
	s.external = s.external.CheckAt(time.Time{})
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	if s.external.Issue() != "" || s.external.Failures() != 1 || !p.externalDirty {
		t.Fatal("successful probe reset pending body failure budget")
	}
	a.prefs.GitExecutable = "/missing/git"
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	if s.external.Failures() != 2 || time.Until(s.external.Next()) < 9*time.Second {
		t.Fatal("body failure did not back off", s.external.Failures(), s.external.Issue())
	}
}

func TestExternalObservationMarksThePagesItConcerns(t *testing.T) {
	type fixture struct {
		a                               *App
		s                               *session
		history, shown, other, retained *page
		read                            *externalRead
	}
	// The shown page has been checked once, then something changes outside.
	prepare := func(t *testing.T, change func(path string)) (fixture, external.Found) {
		t.Helper()
		a, history, _ := historyReadFixture(t)
		a.setExternalForeground(true)
		s := a.current()
		working := func(id string, repo *gitread.Repo) *page {
			p := newPage(repo, id, "working")
			p.installPageState(p.WithComparison(gitread.Comparison{New: "WORKTREE", Scope: "unstaged"}))
			return p
		}
		elsewhere := *history.repo
		elsewhere.Path += "-other-worktree"
		f := fixture{a: a, s: s, history: history, shown: working("shown", history.repo), other: working("other", &elsewhere), retained: working("retained", history.repo)}
		f.shown.installPageState(f.shown.WithPath("README.md"))
		s.pages.Append(f.shown)
		s.pages.Append(f.other)
		s.pages.SelectAt(1)
		s.workPages = map[string]*page{"retained": f.retained}
		look := func() (external.Check, external.Found) {
			check := s.external.Check(history.repo, true, "README.md", false)
			found, err := check.Run(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			return check, found
		}
		check, found := look()
		s.external, _ = s.external.At(history.repo.Location()).Observed(time.Now(), check, found, nil, s.refs)
		change(history.repo.Path)
		check, found = look()
		history.membership = sidebar.StartMembership("old", 1)
		f.read = &externalRead{display: a.externalDisplay(), working: true, owner: s, ownerRepo: s.repo, page: f.shown, repo: history.repo, epoch: s.commandEpoch, path: "README.md", check: check, resources: a.snapshotReadResources(history.repo.Location()), generation: s.externalJob.Seq}
		a.taskBinding = f.read.resources.binding // as while a finished task publishes
		return f, found
	}
	edit := func(path string) {
		if err := os.WriteFile(filepath.Join(path, "README.md"), []byte("edited outside\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	both := func(path string) {
		edit(path)
		if out, err := exec.Command("git", "-C", path, "branch", "made-outside").CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	dirty := func(f fixture) [4]bool {
		return [4]bool{f.history.externalDirty, f.shown.externalDirty, f.other.externalDirty, f.retained.externalDirty}
	}
	t.Run("a file", func(t *testing.T) {
		f, found := prepare(t, edit)
		f.a.installExternalObservation(f.read, found, nil)
		if dirty(f) != [4]bool{false, true, false, true} || f.history.membership.Key() != "old" {
			t.Fatal(dirty(f), f.history.membership.Key())
		}
	})
	t.Run("a branch", func(t *testing.T) {
		f, found := prepare(t, both)
		f.a.installExternalObservation(f.read, found, nil)
		if dirty(f) != [4]bool{true, true, true, true} || f.history.membership.Key() != "" {
			t.Fatal(dirty(f), f.history.membership.Key())
		}
	})
	t.Run("nothing, but the user asked", func(t *testing.T) {
		f, found := prepare(t, func(string) {})
		f.read.manual, f.shown.refreshPending = true, true
		if !f.a.repositoryFreshness(f.s).Pending {
			t.Fatal("a refresh that waits is not reported")
		}
		f.a.installExternalObservation(f.read, found, nil)
		if dirty(f) != [4]bool{false, true, false, false} || f.shown.refreshPending {
			t.Fatal(dirty(f), f.shown.refreshPending)
		}
	})
	for name, late := range map[string]func(fixture){
		"another file":        func(f fixture) { f.shown.installPageState(f.shown.WithPath("other.txt")) },
		"another command":     func(f fixture) { f.s.commandEpoch++ },
		"another repository":  func(f fixture) { r := *f.s.repo; f.s.repo = &r },
		"another check":       func(f fixture) { f.s.externalJob.Seq++ },
		"another page":        func(f fixture) { f.s.pages.SelectAt(2) },
		"another Git version": func(f fixture) { f.a.taskBinding = &gitread.Binding{} },
	} {
		t.Run(name, func(t *testing.T) {
			f, found := prepare(t, both)
			late(f)
			before := f.s.external
			f.a.installExternalObservation(f.read, found, nil)
			if f.s.external != before || dirty(f) != [4]bool{} || f.history.membership.Key() != "old" {
				t.Fatal("a late result was installed", dirty(f))
			}
		})
	}
}
