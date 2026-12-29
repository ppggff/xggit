package activity

import (
	"testing"
	"time"
)

func TestProgressPrecedenceWakeAndOwnership(t *testing.T) {
	now := time.Unix(100, 0)
	start := func(i int) (time.Time, bool) { return now.Add(-time.Duration(i) * time.Millisecond), i != 0 }
	p := Progress[int]{Open: 20, File: 120, History: 250, HistoryLabel: "loading", Tree: 500}
	pick := func(ref int, label string, wake time.Duration) {
		t.Helper()
		v, d := p.Pick(now, start)
		if v.Ref != ref || v.Label != label || d != wake {
			t.Fatalf("picked %+v wake %s", v, d)
		}
	}
	pick(250, "loading", 130*time.Millisecond)
	p.Restoring = true
	pick(250, "恢复页面", 130*time.Millisecond)
	p.InlineCancel = true
	pick(500, "读取目录", 130*time.Millisecond)
	p.Tree = 0
	pick(0, "", 130*time.Millisecond)
	p.Open = 250
	pick(250, "正在读取仓库…", 0)
	for _, v := range []struct {
		age, prior, want time.Duration
		show             bool
	}{{0, 0, ProgressDelay, false}, {ProgressDelay - 1, 10, 1, false}, {1, 2, 2, false}, {ProgressDelay, 2, 2, true}} {
		if wake, show := WaitForProgress(now, now.Add(-v.age), v.prior); wake != v.want || show != v.show {
			t.Fatal(v, wake, show)
		}
	}
	job := Visible[int]{Ref: 2, Label: "reading"}
	empty, cancel := "", new(Request)
	makeJob := func(page *string, repo func() string) *Job {
		return job.Job("tree", "key", page, 8, repo, func(s string) string { return "!" + s }, cancel)
	}
	first := makeJob(&empty, func() string { t.Fatal("replaced an empty page ID"); return "" })
	if first.Owner != "" || first.Generation != 8 || first.Title != "!reading" || first.Identity != "key" || first.Cancel != cancel || makeJob(nil, nil).Owner != "" || makeJob(nil, func() string { return "repo" }).Owner != "repo" {
		t.Fatal(first)
	}
}
