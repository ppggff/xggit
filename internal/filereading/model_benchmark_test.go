package filereading

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/filebodyview"
)

// Full Git patch with separated changes. Keep the document fixed while
// alternating context settings, just as the page's Diff controls do.
func benchmarkDiffModel(b *testing.B, changes int) *Model {
	b.Helper()
	h := editor.PatchHunk{OldStart: 1, OldLines: changes * 40, NewStart: 1, NewLines: changes * 40}
	var headers []editor.PatchHunk
	for i := 0; i < h.OldLines; i++ {
		if i%40 == 20 {
			h.Lines = append(h.Lines, "-before", "+after")
			headers = append(headers, editor.PatchHunk{OldStart: i - 2, NewStart: i - 2, OldLines: 7, NewLines: 7, Section: fmt.Sprintf("section%d", i)})
		} else {
			h.Lines = append(h.Lines, " context line")
		}
	}
	doc := filebodyview.NewDocument(filebodyview.DocumentValues{HasPatch: true, FullPatch: true}, editor.FilePatch{Hunks: []editor.PatchHunk{h}}, headers)
	model, err := New(doc, false)
	if err != nil {
		b.Fatal(err)
	}
	return model
}

func BenchmarkDiffReading(b *testing.B) {
	for _, n := range []int{1, 250} {
		b.Run(fmt.Sprintf("changes=%d", n), func(b *testing.B) {
			m := benchmarkDiffModel(b, n)
			options := DiffOptions{ContextLines: 3, Dynamic: true, ExpansionLines: 20}
			pose := m.Reading()
			b.Run("observe", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					v, err := m.DiffView(pose, options)
					if err != nil || len(v.Visible) != n {
						b.Fatal(err)
					}
				}
			})
			b.Run("context", func(b *testing.B) {
				opts := options
				b.ReportAllocs()
				for b.Loop() {
					opts.ContextLines = 13 - opts.ContextLines
					v, err := m.DiffView(pose, opts)
					if err != nil || len(v.Visible) != n || v.Visible[0].OldStart != 20-opts.ContextLines {
						b.Fatal(err)
					}
				}
			})
			b.Run("navigate", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					v, err := m.PlanHunk(n-1, pose)
					if err != nil || len(v.Diff.Sides[editor.DiffNew].Selections) != 1 {
						b.Fatal(err)
					}
				}
			})
		})
	}
}
