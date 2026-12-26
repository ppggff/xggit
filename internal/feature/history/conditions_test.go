package history

import (
	"errors"
	"testing"
	"time"

	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

func TestLocationChecksRepositoryRefAndRevision(t *testing.T) {
	refs := []gitread.Ref{{Kind: "branch", Name: "refs/heads/main", OID: mid}, {Kind: "tag", Name: "refs/tags/tree", TargetType: "tree", OID: side}}
	for _, c := range []struct {
		r    LocateRequest
		want Destination
	}{
		{LocateRequest{Target: " HEAD ", Worktree: "/w", Revision: tip}, Destination{Target: "HEAD", OID: tip}},
		{LocateRequest{Target: mid, Revision: mid}, Destination{Target: mid, OID: mid}},
		{LocateRequest{Target: "refs/heads/main", Revision: mid}, Destination{Target: "refs/heads/main", OID: mid, RefKind: "branch"}},
		{LocateRequest{Target: "main~1"}, Destination{Target: "main~1"}},
	} {
		if got, err := c.r.Resolve("/w", tip, refs); err != nil || got != c.want {
			t.Fatal(c, got, err)
		}
	}
	for _, bad := range []LocateRequest{{Target: "HEAD", Worktree: "/moved"}, {Target: " "}, {Target: "a\x00b"}, {Target: "HEAD", Revision: "short"}, {Target: "refs/heads/main", Revision: tip}, {Target: "main", Revision: mid}, {Target: "refs/tags/tree"}} {
		if _, err := bad.Resolve("/w", tip, refs); err == nil {
			t.Fatal("accepted stale or invalid target", bad)
		}
	}
	d := historyread.NewDraft().WithKind("提交 ID / 引用").WithText("old")
	if text, ok := (Plan{}).SearchDestination(d); !ok || text != "old" {
		t.Fatal(text, ok)
	}
	text := "new"
	if got, ok := (Plan{Query: &text}).SearchDestination(d); !ok || got != text {
		t.Fatal(got, ok)
	}
	if _, ok := (Plan{Mode: "remove"}).SearchDestination(d); ok {
		t.Fatal("edit caused location")
	}
}
func TestFilterAndLocateHaveIndependentLifetimes(t *testing.T) {
	for _, c := range []struct {
		flags Filtering
		want  FilterStatus
	}{
		{Filtering{}, FilterStatus{Status: "complete", Editable: true}},
		{Filtering{Busy: true}, FilterStatus{Status: "running", Reading: true}},
		{Filtering{Restoring: true, Busy: true, Running: true}, FilterStatus{Status: "running", Reading: true, Inline: true}},
		{Filtering{Busy: true, Running: true}, FilterStatus{Status: "running", Action: "cancel", Inline: true, Editable: true, Reading: true}},
		{Filtering{Busy: true, Running: true, Finding: true}, FilterStatus{Status: "running", Action: "cancel", Editable: true, Reading: true}},
		{Filtering{Failed: true, Retry: true}, FilterStatus{Status: "failed", Action: "retry", Editable: true}},
		{Filtering{Failed: true, Interrupted: true}, FilterStatus{Status: "canceled", Editable: true}},
	} {
		if v := c.flags.Status(); v != c.want {
			t.Fatal(c, v)
		}
	}
	for _, c := range []struct {
		p    LocationProgress
		want LocateStatus
		step string
	}{
		{LocationProgress{}, LocateStatus{Status: "inactive"}, "locate_disabled"},
		{LocationProgress{Enabled: true, Invalid: true, Empty: true}, LocateStatus{Status: "invalid"}, "search_invalid"},
		{LocationProgress{Enabled: true, Empty: true}, LocateStatus{Status: "complete"}, ""},
		{LocationProgress{Enabled: true, Canceled: true}, LocateStatus{Status: "canceled", Action: "retry"}, "search_canceled"},
		{LocationProgress{Enabled: true, Problem: "stale", Indexed: true}, LocateStatus{Status: "running", Action: "cancel", WaitForHits: true}, ""},
		{LocationProgress{Enabled: true, Current: true, Problem: "lost"}, LocateStatus{Status: "failed", Failure: "lost", Action: "retry"}, "search_failed"},
		{LocationProgress{Enabled: true, Current: true, HasMatches: true, Pending: true}, LocateStatus{Status: "running", Action: "cancel", ShowProgress: true}, ""},
		{LocationProgress{Enabled: true, Current: true, Reading: true}, LocateStatus{Status: "running", ShowProgress: true}, "view_not_ready"},
		{LocationProgress{Enabled: true, Current: true, HasMatches: true}, LocateStatus{Status: "complete"}, ""},
	} {
		v := c.p.Status()
		if v != c.want {
			t.Fatal(c, v)
		}
		err := CheckLocateAction(v.Status, v.Action, "step", c.p.Reading)
		if err == nil && c.step != "" || err != nil && err.Code != c.step {
			t.Fatal(c, err)
		}
	}
	if CheckLocateAction("canceled", "retry", "retry", false) != nil || CheckLocateAction("failed", "retry", "cancel", false) == nil {
		t.Fatal("stale action accepted")
	}
	running := gitread.Query{Text: "next", Tips: []string{tip}}
	q := ConditionBase(gitread.Query{Text: "old"}, &running, true)
	running.Tips[0] = side
	if !q.Follow || q.Kind != "提交" || q.Text != "next" || q.Tips[0] != tip {
		t.Fatal(q)
	}
}
func TestFileOptionsAndConfigurationArePreparedBeforePublication(t *testing.T) {
	on, off := true, false
	f := FileRequest{Follow: &on, OnlyFile: &off}
	before, after, err := f.FileOptions(Conditions{File: true}, true, true, false)
	if err != nil || before.Follow || !before.OnlyFile || after.OnlyFile || !after.Follow || after.Kind != "file-history" {
		t.Fatal(before, after, err)
	}
	for _, c := range []Conditions{{}, {File: true, Busy: true}, {File: true, Restoring: true}} {
		if _, _, err := f.FileOptions(c, true, false, false); err == nil {
			t.Fatal(c)
		}
	}
	if _, _, err := f.FileOptions(Conditions{File: true}, false, false, false); err == nil {
		t.Fatal("no commit")
	}
	if _, _, err := (FileRequest{}).FileOptions(Conditions{File: true}, true, false, false); err == nil {
		t.Fatal("empty request")
	}
	c := Conditions{History: true}
	id := "history.condition.remove"
	if c.CheckConfiguration(id, "all", nil) != nil || c.CheckConfiguration(id, "a", []string{"a"}) != nil || c.CheckConfiguration(id, "b", []string{"a"}) == nil || (Conditions{History: true, Restoring: true}).CheckConfiguration("history.order", "", nil) == nil {
		t.Fatal("stale condition accepted")
	}
}
func TestBackgroundGenerationAndRetryBudget(t *testing.T) {
	now := time.Unix(42, 0)
	for i, d := range []time.Duration{2, 5, 15} {
		if next, ok := Retry(errors.New("Connection reset"), i, now); !ok || next.Sub(now) != d*time.Second {
			t.Fatal(i, next, ok)
		}
	}
	if _, ok := Retry(errors.New("timeout"), 3, now); ok {
		t.Fatal("retry forever")
	}
	if _, ok := Retry(errors.New("permission denied: timeout"), 0, now); ok {
		t.Fatal("permanent failure retried")
	}
	text := func(s string) string { return s }
	b := Background{Current: true, Started: now, Generation: 4, Done: 3, Total: 9}
	check := func(action string) {
		t.Helper()
		_, _, mode := b.Status(now, text)
		if mode != action {
			t.Fatal(action, mode)
		}
		before, after, err := b.Change(BackgroundRequest{Generation: "4", Mode: action}, now, text)
		if err != nil || before.Serial != 4 || after.Serial != 5 || after.Value != action {
			t.Fatal(before, after, err)
		}
	}
	check("pause")
	b.Paused = true
	check("resume")
	b.Paused = false
	b.Failure = "lost"
	check("retry")
	b.Retry = now.Add(time.Second)
	check("retry")
	for _, r := range []BackgroundRequest{{Generation: "3", Mode: "retry"}, {Generation: "4", Mode: "resume"}} {
		if _, _, err := b.Change(r, now, text); err == nil {
			t.Fatal(r)
		}
	}
	if _, _, err := b.Change(BackgroundRequest{Mode: "pause"}, now, text); err != nil {
		t.Fatal(err)
	}
	b.Complete = true
	if _, _, err := b.Change(BackgroundRequest{Mode: "hide"}, now, text); err == nil {
		t.Fatal("completed generation accepted command")
	}
}
