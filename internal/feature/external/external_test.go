package external

import (
	"errors"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

var now = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)

func fakeRepo(path string) *gitread.Repo {
	return &gitread.Repo{Path: path, Common: path, Head: "head", Branch: "main"}
}

func found(references, worktree string) Found {
	return Found{seen: gitread.RepositoryObservation{References: references, Worktree: worktree}}
}

// after is a repository that was checked at now with the working tree.
func after(repo *gitread.Repo, references, worktree string) Repository {
	r := Repository{}.At("place")
	r, _ = r.Observed(now, r.Check(repo, true, "", false), found(references, worktree), nil, nil)
	return r
}

func TestWindowStartsAGenerationWhenItComesOrGoes(t *testing.T) {
	var none Window
	if !none.Foreground() {
		t.Fatal("an application without a window was paused")
	}
	w := NewWindow(false)
	front := w.WithForeground(true)
	if w.Foreground() || !front.Foreground() || front.WithForeground(true) != front || front.WithForeground(false).WithForeground(true).Display(1, 2) == front.Display(1, 2) {
		t.Fatal(w, front)
	}
	if front.Display(1, 2) == front.Display(1, 3) || front.Display(1, 2) == front.Display(2, 2) {
		t.Fatal("two selections share a display")
	}
	if none.WithForeground(false).Foreground() || none.WithForeground(true).Display(0, 0) == none.Display(0, 0) {
		t.Fatal("the first report of the window was not a change")
	}
}

func TestDueWaitsForTheIntervalOrTheFailure(t *testing.T) {
	repo := fakeRepo("/one")
	r := after(repo, "refs", "tree")
	if early := now.Add(CheckInterval - 1); r.Due(early, true, false) || !r.Due(early, false, false) || !r.Due(early, true, true) || !r.Due(now.Add(CheckInterval), true, false) {
		t.Fatal(r.Next())
	}
	failed := r.Failed(now, CheckInterval, errors.New("offline"))
	if early := now.Add(CheckInterval - 1); failed.Due(early, false, true) || !failed.Due(now.Add(CheckInterval), true, false) || failed.Issue() != "offline" || r.Issue() != "" {
		t.Fatal("a failure did not delay the check")
	}
	for i, want := range []time.Duration{1, 2, 4, 8, 16} {
		if i > 0 {
			failed = failed.Failed(now, CheckInterval, errors.New("offline"))
		}
		if failed.Next() != now.Add(want*CheckInterval) || failed.Failures() != i+1 {
			t.Fatal(i, failed.Next())
		}
	}
	for range 40 {
		failed = failed.Failed(now, CheckInterval, errors.New("offline"))
	}
	if failed.Next() != now.Add(longestDelay) || failed.Settled().Failures() != 0 || failed.Settled().Next() != failed.Next() {
		t.Fatal(failed.Next())
	}
	ssh := *repo
	ssh.Endpoint = gitread.SSHConfig{Host: "host"}
	if Interval(repo) != 5*time.Second || Interval(&ssh) != 15*time.Second {
		t.Fatal(Interval(repo), Interval(&ssh))
	}
}

func TestSoonAndAnotherPlaceKeepAFailuresDelay(t *testing.T) {
	r := after(fakeRepo("/one"), "refs", "tree")
	if r.Soon().Next() != now.Add(time.Second) || r.At("place") != r {
		t.Fatal(r.Soon().Next())
	}
	if first := (Repository{}).CheckAt(now).Soon(); !first.Next().IsZero() {
		t.Fatal("a repository that was never checked waits", first.Next())
	}
	if moved := r.At("other"); !moved.Next().IsZero() || moved.Location() != "other" {
		t.Fatal("another worktree waits for the last one", moved.Next())
	}
	if repo := fakeRepo("/one"); r.Check(repo, true, "", false).full || !r.At("other").Check(repo, true, "", false).full {
		t.Fatal("another worktree is compared with what was seen in the last one")
	}
	failed := r.Failed(now, time.Minute, errors.New("offline"))
	if failed.Soon() != failed || failed.At("other").Next() != now.Add(time.Minute) {
		t.Fatal("a failure's delay was skipped")
	}
}

func TestObservedNamesWhatChanged(t *testing.T) {
	repo := fakeRepo("/one")
	refs := []gitread.Ref{{Name: "refs/heads/main", OID: "head"}}
	same := historyread.Repository{Repo: fakeRepo("/one"), Refs: refs}
	moved := historyread.Repository{Repo: fakeRepo("/one"), Refs: refs}
	moved.Repo.Head = "next"
	branch := historyread.Repository{Repo: fakeRepo("/one"), Refs: refs}
	branch.Repo.Branch = "topic"
	first := func(fresh historyread.Repository, shown []gitread.Ref, working bool) Change {
		r := Repository{}.At("place")
		f := found("refs", "tree")
		f.fresh = fresh
		_, change := r.Observed(now, r.Check(repo, working, "", false), f, nil, shown)
		return change
	}
	for name, test := range map[string]struct {
		change               Change
		references, worktree bool
	}{
		"first look, same":      {first(same, refs, true), false, true},
		"first look, no tree":   {first(same, refs, false), false, false},
		"first look, new refs":  {first(same, nil, false), true, false},
		"first look, new head":  {first(moved, refs, false), true, false},
		"first look, on branch": {first(branch, refs, false), true, false},
	} {
		if test.change.References != test.references || test.change.Worktree != test.worktree || test.change.Fresh == nil {
			t.Errorf("%s: %+v", name, test.change)
		}
	}
	r := after(repo, "refs", "tree")
	for name, test := range map[string]struct {
		found                         Found
		working, references, worktree bool
	}{
		"nothing":       {found("refs", "tree"), true, false, false},
		"references":    {found("later", "tree"), true, true, false},
		"worktree":      {found("refs", "edited"), true, false, true},
		"tree not read": {found("refs", ""), false, false, false},
	} {
		next, change := r.Observed(now, r.Check(repo, test.working, "", false), test.found, nil, nil)
		if change.References != test.references || change.Worktree != test.worktree || next.Seen() != test.found.seen {
			t.Errorf("%s: %+v", name, change)
		}
	}
	untracked, _ := r.Observed(now, r.Check(repo, false, "", false), found("refs", ""), nil, nil)
	if _, change := untracked.Observed(now, untracked.Check(repo, true, "", false), found("refs", ""), nil, nil); !change.Worktree {
		t.Error("the tree was not looked at in between")
	}
}

func TestObservedKeepsWhatWasSeenWhenTheCheckFails(t *testing.T) {
	repo := fakeRepo("/one")
	r := after(repo, "refs", "tree")
	later := now.Add(time.Hour)
	next, change := r.Observed(later, r.Check(repo, true, "", false), Found{}, errors.New("offline"), nil)
	if next.Seen() != r.Seen() || next.Issue() != "offline" || next.Checked() != later || next.Failures() != 1 || change != (Change{}) {
		t.Fatal(next, change)
	}
	f := found("later", "tree")
	f.fresh = historyread.Repository{Repo: fakeRepo("/replaced")}
	next, change = r.Observed(later, r.Check(repo, true, "", false), f, nil, nil)
	if next.Seen() != r.Seen() || next.Issue() != errReplaced.Error() || next.Failures() != 0 || next.Next() != later.Add(CheckInterval) || change != (Change{}) {
		t.Fatal("another repository took the place of the first", next, change)
	}
}

func TestChangeAffectsPagesThatShowIt(t *testing.T) {
	for _, test := range []struct {
		change                 Change
		history, working, same bool
		want                   bool
	}{
		{Change{References: true}, true, false, false, true},
		{Change{References: true}, false, true, false, true},
		{Change{References: true}, false, false, true, false},
		{Change{Worktree: true}, false, true, true, true},
		{Change{Worktree: true}, false, true, false, false},
		{Change{Worktree: true}, true, false, true, false},
		{Change{}, true, true, true, false},
	} {
		if got := test.change.Affects(test.history, test.working, test.same); got != test.want {
			t.Errorf("%+v: %v", test, got)
		}
	}
}

func TestFreshnessLeavesOutTimesThatAreNotKnown(t *testing.T) {
	if v := (Repository{}).Freshness(true, false, false, false); v != (Freshness{Supported: true}) {
		t.Fatal(v)
	}
	r := after(fakeRepo("/one"), "refs", "tree").Failed(now, time.Second, errors.New("offline"))
	if v := r.Freshness(false, true, true, true); v != (Freshness{Paused: true, Checking: true, Pending: true, Error: "offline", NextCheck: "2030-01-02T03:04:06Z", LastChecked: "2030-01-02T03:04:05Z"}) {
		t.Fatal(v)
	}
}

func TestCommandFreshnessRetainsResultsAndAvailability(t *testing.T) {
	display := Freshness{Supported: true, Paused: true, Pending: true, Error: "offline",
		Checking: true, NextCheck: "next", LastChecked: "last"}
	target := Freshness{Supported: true, Paused: true, Pending: true, Error: "offline"}
	if got := display.ForCommand(); got != target || target.ForCommand() != target {
		t.Fatal("check status changed the command target", got)
	}
}

func TestCheckReadsReferencesOnlyWhenTheyChanged(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=T", "-c", "user.email=t@example.org"}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
	}
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "one")
	repo, err := gitread.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	r := Repository{}.At(repo.Location())
	look := func(refresh bool) (Found, Change) {
		t.Helper()
		c := r.Check(repo, true, "", refresh)
		f, err := c.Run(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		var change Change
		r, change = r.Observed(now, c, f, nil, f.fresh.Refs)
		return f, change
	}
	if f, _ := look(false); f.fresh.Repo == nil || len(f.fresh.Refs) == 0 {
		t.Fatal("the first look did not list references")
	}
	if f, change := look(false); f.fresh.Repo != nil || change.References || change.Worktree {
		t.Fatal("nothing changed", change)
	}
	if f, change := look(true); f.fresh.Repo == nil || change.References {
		t.Fatal("a refresh did not list references", change)
	}
	git("tag", "v1")
	if f, change := look(false); f.fresh.Repo == nil || !change.References || change.Fresh == nil {
		t.Fatal("a new tag was not noticed", change)
	}
	if _, err := (Check{repo: &gitread.Repo{Path: filepath.Join(dir, "gone")}}).Run(t.Context()); err == nil {
		t.Fatal("a missing repository was checked")
	}
}
