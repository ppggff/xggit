package filereading

import (
	"fmt"
	"github.com/egoist/mygo/ui/editor"
	"testing"
	"xggit/internal/filebodyview"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
)

func readingWithSelections(n int) filebodyview.Reading {
	var pose filebodyview.Reading
	pose.Code.Selections = []editor.Selection{{Head: 3}}
	if n == 1 {
		return pose
	}
	pose.Diff.Revealed = [][2]int{{2, 8}, {11, 22}}
	for _, v := range []*stdreader.ReadingState{&pose.Code, &pose.Diff.Sides[0], &pose.Diff.Sides[1]} {
		v.Selections = make([]editor.Selection, n)
		for i := range v.Selections {
			v.Selections[i] = editor.Selection{Anchor: i, Head: i + 1}
		}
		v.FindScope = []editor.Selection{{Anchor: 1, Head: 8}}
		v.Folds = [][2]int{{2, 4}}
		v.GoToOrigin = &stdreader.ReadingOrigin{X: 1, Y: 2}
	}
	return pose
}

func BenchmarkDetachedFileReading(b *testing.B) {
	m, err := New(fixtureDocument(), true)
	if err != nil {
		b.Fatal(err)
	}
	for _, n := range []int{1, 8, 4096} {
		pose := readingWithSelections(n)
		m.Install(pose)
		b.Run(fmt.Sprintf("read/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				read := m.Reading()
				if len(read.Code.Selections) != n {
					b.Fatal("selection")
				}
			}
		})
		b.Run(fmt.Sprintf("install/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				m.Install(pose)
			}
		})
		b.Run(fmt.Sprintf("hunk/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				after, err := m.PlanHunk(1, pose)
				if err != nil || len(after.Diff.Sides[1].Selections) != 1 {
					b.Fatal(err)
				}
			}
		})
		if n > 8 {
			continue
		}
		b.Run(fmt.Sprintf("goto/%d", n), func(b *testing.B) {
			request := readingcontrol.Request{Mode: "goto.apply", Line: "3", HasLine: true}
			b.ReportAllocs()
			for b.Loop() {
				after, err := m.PlanReader("source", request, pose, DiffOptions{})
				if err != nil || len(after.Code.Selections) == 0 {
					b.Fatal(err)
				}
			}
		})
	}
}
