package tasks

import (
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
)

type snapshot struct {
	Host
	closing   bool
	page      Page
	jobs      []Job
	requested string
	selected  *Selection
}

func (s *snapshot) Closing() bool { return s.closing }
func (s *snapshot) Running() bool {
	for _, j := range s.jobs {
		if j.Busy {
			return true
		}
	}
	return false
}
func (s *snapshot) PageCancellationTarget() Page { return s.page }
func (s *snapshot) TaskCandidates(job, repo string) []Job {
	s.requested = job + "@" + repo
	return s.jobs
}
func (s *snapshot) BindCancellation(v Selection) (feature.Intent[Host], error) {
	s.selected = &v
	return nil, nil
}

func TestJobAddressAndGenerationPrecedeCancellation(t *testing.T) {
	h := &snapshot{}
	if taskUnavailable(h, feature.Question{}) != idle || pageUnavailable(h, feature.Question{}) != idle {
		t.Fatal("no work")
	}
	if _, e := cancelPage(h, CancelPage{}); e == nil || e.Error() != "请先打开仓库" {
		t.Fatal(e)
	}
	h.jobs = []Job{
		{Ref: 4, Application: true, Busy: true, Generation: 7},
		{Ref: 9, Front: true, MatchesRepository: true, Busy: true, Generation: 5},
		{Ref: 11, PageScoped: true, MatchesRepository: true, Page: "p", Busy: true, Generation: 3},
		{Ref: 12, PageScoped: true, Page: "p", Busy: true, Generation: 3},
	}
	if taskUnavailable(h, feature.Question{}) != "" {
		t.Fatal("missing task")
	}
	for _, tt := range []struct {
		args   CancelJob
		index  int
		reason string
	}{
		{CancelJob{}, -1, "任务目标不唯一或已变化，请重新查询"},
		{CancelJob{Page: "p"}, -1, "任务目标不唯一或已变化，请重新查询"},
		{CancelJob{Page: "q"}, -1, "任务目标不唯一或已变化，请重新查询"},
		{CancelJob{Repository: "repo"}, 9, ""},
		{CancelJob{Page: "p", Repository: "repo", Generation: "3"}, 11, ""},
		{CancelJob{Page: "p", Repository: "repo", Generation: "2"}, -1, "任务已变化，请重新查询"},
		{CancelJob{Page: "p", Repository: "repo", Generation: "bad"}, -1, "任务已变化，请重新查询"},
	} {
		h.selected = nil
		_, e := cancelTask(h, tt.args)
		if tt.index < 0 {
			if e == nil || e.Error() != tt.reason || h.selected != nil {
				t.Fatalf("%+v: %v, %v", tt.args, e, h.selected)
			}
		} else if e != nil || h.selected == nil || h.selected.Index() != tt.index || h.selected.Cascade() {
			t.Fatal(tt, e, h.selected)
		}
	}
	h.jobs = h.jobs[:1]
	h.selected = nil
	if _, e := cancelTask(h, CancelJob{Generation: "7"}); e != nil || h.selected.Index() != 4 || h.selected.Generation() != 7 {
		t.Fatal(e)
	}
	h.jobs[0].Generation = 0
	if _, e := cancelTask(h, CancelJob{Generation: "invalid"}); e == nil || e.Error() != "任务已变化，请重新查询" {
		t.Fatal(e)
	}
	h.jobs[0].Busy = false
	if _, e := cancelTask(h, CancelJob{Generation: "2"}); e == nil || e.Error() != idle {
		t.Fatal(e)
	}
	h.closing = true
	if _, e := cancelTask(h, CancelJob{}); e == nil || e.Error() != "应用正在关闭" {
		t.Fatal(e)
	}
	background := Job{PageScoped: true, Page: "p"}
	if !background.matches(CancelJob{Page: "p"}) || background.matches(CancelJob{Page: "q"}) {
		t.Fatal("explicit page mismatch")
	}
	if (Job{Application: true}).matches(CancelJob{Page: "p"}) || (Job{}).matches(CancelJob{}) ||
		(Job{Front: true}).matches(CancelJob{Repository: "wrong"}) || (Job{Front: true, PageScoped: true}).matches(CancelJob{}) {
		t.Fatal("unbound target")
	}
}
func TestPageCancellationChoosesOneOwnedRead(t *testing.T) {
	h := &snapshot{page: Page{ID: "p", Repository: "r", Tag: true, Locate: true, Recent: true, Location: true, Source: true, History: true, Detail: true, File: true, Statistics: true, Tree: true}}
	p := &h.page
	if pageUnavailable(h, feature.Question{}) != "" || p.job("tag") != "history" || p.job("tree") != "tree" {
		t.Fatal(p)
	}
	p.History = false
	if p.job("tag") != "" {
		t.Fatal("no active tag read")
	}
	p.History = true
	p.Tag = false
	if p.job("tag") != "" {
		t.Fatal("not a tag")
	}
	if _, e := cancelPage(&snapshot{page: Page{ID: "p"}}, CancelPage{Target: "tree"}); e == nil || e.Error() != idle {
		t.Fatal(e)
	}
	h.jobs = []Job{{Ref: 2, MatchesRepository: true, Busy: true, Generation: 3}, {Ref: 4, PageScoped: true, Page: "p", MatchesRepository: true, Busy: true, Generation: 9}}
	if _, e := cancelPage(h, CancelPage{Target: "tree"}); e != nil || h.selected == nil || h.selected.Cascade() || h.selected.Index() != 4 {
		t.Fatal(h.selected, e)
	}
	for _, step := range []struct {
		name  string
		field *bool
		ref   int
	}{
		{"locate", &p.Locate, 2}, {"recent-page", &p.Recent, 2}, {"page-location", &p.Location, 4}, {"page-source", &p.Source, 4},
		{"history", &p.History, 4}, {"detail", &p.Detail, 4}, {"file", &p.File, 4}, {"file-statistics", &p.Statistics, 4}, {"tree", &p.Tree, 4},
	} {
		h.selected = nil
		if _, e := cancelPage(h, CancelPage{}); e != nil || h.selected == nil || h.selected.Index() != step.ref || h.requested != step.name+"@r" || !h.selected.Cascade() {
			t.Fatal(step.name, e, h.selected, h.requested)
		}
		*step.field = false
	}
	if pageUnavailable(h, feature.Question{}) != idle {
		t.Fatal("all done")
	}
	var target cmdkernel.Target
	if _, e := Effects(target, cmdkernel.Owner{}); e == nil {
		t.Fatal("missing target")
	}
	rows := []feature.TaskSummary{{Name: "tree", Generation: 9}, {Name: "file"}}
	feature.TasksFact.Set(&target, &rows)
	if _, e := Effects(target, cmdkernel.Owner{}); e == nil {
		t.Fatal("ambiguous target")
	}
	rows = rows[:1]
	feature.TasksFact.Set(&target, &rows)
	owner := cmdkernel.Owner{PageID: "p"}
	effects, e := Effects(target, owner)
	if e != nil || len(effects) != 1 {
		t.Fatal(e, effects)
	}
	x := effects[0]
	before, after := feature.TaskFact.In(x.Before), feature.TaskFact.In(x.After)
	if x.Kind != "task.cancel.requested" || before.Requested || rows[0].Requested || !after.Requested || after.Generation != 9 || x.Before.Owner.PageID != "p" || x.After.Owner.PageID != "p" {
		t.Fatal(x)
	}
}

func TestCandidateIndicesAndPageOwnershipSurviveFiltering(t *testing.T) {
	page := Page{Locate: true, Recent: true, History: true}
	shown := page.ForPage(pagekind.Tag, func() bool { return false }, func() bool { return true })
	if !shown.Tag || shown.Locate || !shown.Recent || !page.Locate {
		t.Fatal(shown)
	}
	if (Page{}).ForPage(pagekind.History, nil, nil).Tag {
		t.Fatal("tag target on ordinary history")
	}
	names := []string{"read", "hidden", "read", "read"}
	jobs := Candidates("read", "target", len(names), func(i int) string { return names[i] },
		func(i int) Job {
			if i == 1 {
				t.Fatal("read unrelated task")
			}
			return Job{Application: i == 0, Busy: true, Generation: uint64(10 + i)}
		},
		func(i int, key string) bool {
			if i == 0 {
				t.Fatal("checked application task against a repository")
			}
			return i == 3 && key == "target"
		})
	if len(jobs) != 3 || jobs[0].Ref != 0 || jobs[1].Ref != 2 || jobs[2].Ref != 3 || jobs[1].MatchesRepository || !jobs[2].MatchesRepository || jobs[2].Generation != 13 {
		t.Fatal(jobs)
	}
	v := Selection{ref: 3, generation: 13}
	if v.Validate(3, nil) == nil || v.Validate(4, func(int) (bool, uint64) { return true, 14 }) == nil || v.Validate(4, func(int) (bool, uint64) { return false, 13 }) == nil {
		t.Fatal("stale target")
	}
	if err := v.Validate(4, func(i int) (bool, uint64) { return i == 3, 13 }); err != nil {
		t.Fatal(err)
	}
}
