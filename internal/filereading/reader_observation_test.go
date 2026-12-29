package filereading

import (
	"reflect"
	"testing"

	"xggit/internal/filebodyview"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui/editor"
)

func BenchmarkReaderObservation(b *testing.B) {
	m, err := New(fixtureDocument(), true)
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name, target string
		r            stdreader.ReadingState
	}{
		{"empty", "source", stdreader.ReadingState{}},
		{"caret", "new", stdreader.ReadingState{Selections: []editor.Selection{{Head: 15, Anchor: 15}}}},
		{"selection", "old", stdreader.ReadingState{Selections: []editor.Selection{{Anchor: 49, Head: 20}}, Y: 22}},
		{"find", "source", stdreader.ReadingState{FindOpen: true, Find: "cat"}},
		{"multiple", "source", stdreader.ReadingState{Selections: []editor.Selection{{Head: 15}, {Head: 40, Anchor: 20}}}},
	} {
		var pose filebodyview.Reading
		putSide(&pose, tc.target, tc.r)
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				v, e := m.ReaderView(tc.target, pose)
				if e != nil || v.LineCount == 0 || len(v.Reading.Selections) == 0 {
					b.Fatal(e)
				}
			}
		})
	}
}

func TestReaderViewMatchesReadOnlyEditor(t *testing.T) {
	doc := fixtureDocument()
	data := doc.Values()
	data.Source = "source 猫\nline 2 👋\n\na\xffz"
	patch, _ := doc.Patch()
	m, err := New(filebodyview.NewDocument(data, patch, doc.Headers()), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.TextSnapshot("unknown"); ok {
		t.Fatal("unknown side borrowed another document")
	}
	if _, ok := (*Model)(nil).TextSnapshot("source"); ok {
		t.Fatal("unmounted reader returned a document")
	}
	for _, target := range []string{"source", "old", "new"} {
		buffer, _ := m.buffer(target)
		n := buffer.Len()
		for i, r := range []stdreader.ReadingState{
			{},
			{Selections: []editor.Selection{}},
			{Selections: []editor.Selection{{Head: 0, Anchor: n}}, Y: 10, AnchorLine: 3, AnchorOffset: 2},
			{Selections: []editor.Selection{{Head: 8, Anchor: 4}}, X: 5},
			{Selections: []editor.Selection{{Head: n, Anchor: n}}},
			{Selections: []editor.Selection{{Anchor: -2, Head: n + 50}}},
			{Selections: []editor.Selection{{Anchor: 2, Head: 10}, {Anchor: 8, Head: 16}}},
			{FindOpen: true, Find: "line", InSelection: true, Selections: []editor.Selection{{Head: n}}},
			{FindOpen: true, Find: "line"},
			{FindOpen: true, Find: "line", CaseSensitive: true},
			{FindOpen: true, Find: "line", WholeWord: true},
			{FindOpen: true, Find: "line", Selections: []editor.Selection{{Anchor: 0, Head: 4}}},
			{FindOpen: true, Find: "line", Selections: []editor.Selection{{Anchor: 4, Head: 0}}},
			{FindOpen: true, Find: "[", Regex: true},
			{Folds: [][2]int{{1, 2}}},
			{GoToOpen: true, GoToText: "1:2"},
			{FindScope: []editor.Selection{{Anchor: 1, Head: 4}}, GoToOrigin: &stdreader.ReadingOrigin{Y: 5}},
		} {
			var pose filebodyview.Reading
			putSide(&pose, target, r)
			state := &stdreader.State{State: editor.State{Buffer: buffer, ReadOnly: true}}
			state.RestoreReading(r)
			ctl := state.ReadingControl()
			want := View{Reading: state.SnapshotReading(), LineCount: ctl.LineCount(), Cursor: ctl.CursorPos(), Current: -1}
			if want.Reading.FindOpen {
				var cache stdreader.FindSummaryCache
				want.Matches, want.Current, want.FindError = cache.Summary(ctl)
			}
			want.GoTo, want.HasGoTo = ctl.GoToTarget()
			if first, err := m.ReaderView(target, pose); err != nil || !reflect.DeepEqual(first, want) {
				t.Fatalf("%s case %d cold: got %+v, want %+v (%v)", target, i, first, want, err)
			}
			got, err := m.ReaderView(target, pose)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("%s case %d: got %+v, want %+v (%v)", target, i, got, want, err)
			}
			got.Reading.Selections[0].Head = 99999
			if len(r.Selections) > 0 && r.Selections[0].Head == 99999 {
				t.Fatal("returned selection aliases the supplied reading")
			}
			if r.GoToOrigin != nil {
				got.Reading.GoToOrigin.Y = 9
				got.Reading.FindScope[0].Head = 99999
				if r.GoToOrigin.Y != 5 || r.FindScope[0].Head != 4 {
					t.Fatal("returned reading aliases captured fields")
				}
			}
		}
	}
}
