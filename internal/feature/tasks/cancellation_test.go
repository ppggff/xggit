package tasks

import (
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/pagekind"
)

func TestCancellationRetainsTheOriginalGenerationAndOwner(t *testing.T) {
	args := Arguments("history", 42, "source", "page")
	if string(cmdexec.EncodeArgs(args)) != `{"job":"history","generation":"42","repository":"source","page":"page"}` || string(cmdexec.EncodeArgs(Arguments("open-repository", 0, "", ""))) != `{"job":"open-repository","generation":"0"}` {
		t.Fatal(args)
	}
	for _, g := range []cmdkernel.Guard{
		CancelGuard(3, 3, false, nil, nil), CancelGuard(3, 4, true, nil, nil), CancelGuard(3, 3, true, func() bool { return false }, nil),
	} {
		if !reflect.DeepEqual(g, cmdkernel.Guard{}) {
			t.Fatal(g)
		}
	}
	owner := cmdkernel.Guard{SourceEpoch: 12, Requests: []cmdkernel.RequestFence{{Lane: "old"}}}
	g := CancelGuard(3, 3, true, func() bool { return true }, func() cmdkernel.Guard { return owner })
	if g.SourceEpoch != 12 || len(g.Requests) != 1 || g.Requests[0].Lane != "cancel-job" || g.Requests[0].Generation != 3 || owner.Requests[0].Lane != "old" {
		t.Fatal(g, owner)
	}
	repo := func() string { return "source" }
	if f := Fact("tree", 42, "e", "p", true, repo); f.Name != "tree" || f.Generation != 42 || f.ExecutionID != "e" || f.Owner != "p" {
		t.Fatal(f)
	}
	if Fact("tree", 42, "e", "", true, repo).Owner != "" || Fact("tree", 42, "", "", false, repo).Owner != "source" || Fact("job", 0, "", "", false, nil).Owner != "" {
		t.Fatal("owner precedence")
	}
	before := "run:" + cmdkernel.Key(struct {
		Slot, Name, Execution   string
		Epoch, Page, Generation uint64
	}{"slot", "history", "e", 2, 3, 4})
	if got := Identity("run", "slot", "history", "e", 2, 3, 4); got != before || got == Identity("run", "slot", "history", "e", 2, 3, 5) {
		t.Fatal(got)
	}
}
func TestCancellationSelectsOneJobAndTheExactCascade(t *testing.T) {
	for _, v := range []struct {
		name          string
		cascade, page bool
		want          StopAction
	}{
		{"file", true, true, StopPage}, {"tree", true, true, StopPage}, {"detail", false, true, StopPage},
		{"history", false, true, StopHistory}, {"history", true, true, StopHistoryAndFiles},
		{"file", false, true, StopFile}, {"tree", false, true, StopTree}, {"tree", true, false, StopTree},
		{"open-repository", false, false, StopOpening}, {"other", true, true, StopJob},
	} {
		if got := Cancellation(v.name, v.cascade, v.page); got != v.want {
			t.Fatal(v, got)
		}
	}
	check := func(i int) (string, bool) { return "name", i > 1 }
	q := Named("name", check)
	if q.Add([]int{1}) || !q.Add([]int{2, 3}) {
		t.Fatal("stopped at an idle job or missed the first busy job")
	}
	if i, ok := q.Match(); i != 2 || !ok {
		t.Fatal(i, ok)
	}
	q = Named("other", check)
	q.Add([]int{1, 2, 3})
	if _, ok := q.Match(); ok {
		t.Fatal("another job")
	}
}

func TestPageCancellationPriorityAndNotices(t *testing.T) {
	for _, tc := range []struct {
		jobs PageJobs
		want PageStop
	}{
		{PageJobs{Mode: true, Tree: true, File: true, Detail: true, Kind: pagekind.Artifact}, PageStop{DropMode: true}},
		{PageJobs{Tree: true, Kind: pagekind.Artifact}, PageStop{Directory: true}},
		{PageJobs{File: true, Kind: pagekind.History}, PageStop{File: true}},
		{PageJobs{Detail: true, File: true, Kind: pagekind.Artifact}, PageStop{File: true, Notice: RetryNotice}},
		{PageJobs{Tree: true, Detail: true, File: true, Kind: pagekind.Compare}, PageStop{KeepIdentity: true, Notice: RetryNotice}},
		{PageJobs{Detail: true, Kind: pagekind.File}, PageStop{}},
	} {
		if got := tc.jobs.Stop(); got != tc.want {
			t.Error(tc, got)
		}
	}
	if HistoryNotice(false, false) != "" || HistoryNotice(true, false) != RetryNotice || HistoryNotice(false, true) != RetryNotice || FileNotice(pagekind.File) != "" || FileNotice(pagekind.Artifact) != RetryNotice {
		t.Fatal("task notices")
	}
}
