package app

import (
	"testing"

	"xggit/internal/feature/detail"
	"xggit/internal/feature/files"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

func TestInstallingATreeTakesTheAdmittedSide(t *testing.T) {
	for _, side := range []int{0, 1} {
		a, _, p := selectionFixture(t, 2, 40)
		p.installPageState(p.WithSide(1 - side))
		plan := &detailReadPlan{pageRead: pageRead{page: p, slot: &p.detailJob}, detailReadTarget: detailReadTarget{Read: detail.Read{Kind: detail.Tree, Mode: 1, ReadingTarget: readtarget.ReadingTarget{Side: side}}}}
		a.installDetailResult(plan, detailReadResult{directory: files.NewDirectory(files.Read{Key: "example"})})
		if p.Side() != side || p.Mode() != 1 || p.info.Notice() != "选择文件查看内容" || p.Preview() != 1 || !plan.installed {
			t.Fatal("wrong tree source", p.Side(), p.Mode(), p.info.Notice())
		}
	}
}

func TestMergeCountsReturnToTheCurrentlyDisplayedFile(t *testing.T) {
	a, _, p := selectionFixture(t, 2, 40)
	first, second := gitread.File{Path: "first"}, gitread.File{Path: "second"}
	p.files = p.files.WithFiles([]gitread.File{first, second}, false)
	p.installPageState(p.WithPath("second").WithFile(second))
	before := p.files
	first.Stats = &gitread.LineStats{Added: 1, Deleted: 2}
	second.Stats = &gitread.LineStats{Added: 4, Deleted: 6}
	plan := &detailReadPlan{pageRead: pageRead{page: p, slot: &p.statsJob}, detailReadTarget: detailReadTarget{Read: detail.Read{MergeStats: &gitread.PendingMerge{}}}}
	a.installDetailResult(plan, detailReadResult{Result: detail.Result{Files: []gitread.File{first, second}}})
	row, known := p.files.Known(p.CurrentPath())
	if !plan.installed || p.CurrentPath() != "second" || p.File().Stats == nil || *p.File().Stats != *second.Stats || !known || row.Stats == nil || *row.Stats != *second.Stats {
		t.Fatal(p.File(), row)
	}
	if prev, _ := before.Known("second"); prev.Stats != nil {
		t.Fatal("old detail changed", prev)
	}
}
