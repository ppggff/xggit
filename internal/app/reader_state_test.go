package app

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"xggit/internal/stdreader"
)

func observedFileFixture(selections int) (*App, *page) {
	a := stateScaleFixture("history", 1)
	p := a.current().current()
	p.installPageState(p.WithID("active").WithPath("example.txt").WithSource(p.SourceRevision(), "example.txt"))
	body := strings.Repeat("你好 cat cat\n", max(12, selections))
	setBodySourceFixture(p, textCode(p.CurrentPath(), []byte(body)))
	setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer(body), New: editor.NewBuffer("new\n" + body), Layout: editor.DiffSplit}})
	pose := p.fileBodyReadingValue()
	for i, r := range []*stdreader.ReadingState{&pose.Code, &pose.Diff.Sides[0], &pose.Diff.Sides[1]} {
		r.Selections = nil
		for row := range selections {
			offset := row * len("你好 cat cat\n")
			if i == 2 {
				offset += 4
			}
			r.Selections = append(r.Selections, editor.Selection{Anchor: offset + 7, Head: offset + 10})
		}
		r.GoToOpen, r.GoToText = true, []string{"2:2", "bad", "4"}[i]
		r.Folds = [][2]int{{6, 9}}
		r.FindOpen, r.Find, r.Regex = true, []string{"cat", "[", "new"}[i], i == 1
		r.InSelection = i == 0
		if r.InSelection {
			r.FindScope = []editor.Selection{{Head: len("你好 cat cat")}}
		}
	}
	p.fileBody = p.fileBody.WithReading(pose)
	return a, p
}

func TestObservedReaderSummariesFollowMountsAndOwnTargets(t *testing.T) {
	a, p := observedFileFixture(2)
	s := a.current()
	check := func(sides ...string) {
		t.Helper()
		got := a.UIState()
		content := got.Repositories[0].Pages[0].Content
		if !reflect.DeepEqual(content, a.contentUIState(p)) || len(got.Readers) != len(sides) {
			t.Fatalf("content or reader count changed for %v", sides)
		}
		for i, side := range sides {
			args := readerInput{Scope: "page", Repository: a.repositoryCommandKey(s), Page: p.ID(), Target: side}
			mount, err := a.readerMount(args)
			if err != nil {
				t.Fatal(err)
			}
			want, err := readerState(mount)
			if err != nil || !reflect.DeepEqual(got.Readers[i], want) {
				t.Fatalf("%s: %+v, want %+v (%v)", side, got.Readers[i], want, err)
			}
			if content != nil && want.GoTo.Valid {
				got.Readers[i].GoTo.Target.Line = -1
				if *content.Sides[i].GoTo.Target != *want.GoTo.Target {
					t.Fatal("reader and content share a writable target")
				}
				content.Sides[i].GoTo.Target.ColumnByte = -1
			}
			args.ProjectionToken = "stale"
			if _, err = a.readerMount(args); err == nil {
				t.Fatal("accepted stale projection")
			}
		}
		if next := a.UIState(); next.Token != got.Token || !reflect.DeepEqual(next.Repositories[0].Pages[0].Content, a.contentUIState(p)) {
			t.Fatal("state observation leaked into the model")
		}
	}
	p.installPageState(p.WithPreview(1))
	check("source")
	p.installPageState(p.WithPreview(0))
	a.prefs.Layout = int(editor.DiffSplit)
	check("old", "new")
	a.prefs.Layout = int(editor.DiffUnified)
	check("new")
	p.fileJob.Busy = true
	check()
	p.fileJob.Busy = false
	p.installPageState(p.WithPreview(2))
	check()
	p.installPageState(p.WithKind("artifact").WithPreview(1))
	check("source")
	p.installPageState(p.WithKind("history"))
	other := newPage(s.repo, "duplicate", "history")
	other.installPageState(other.WithID(p.ID()))
	s.pages.Append(other)
	s.pages.SelectAt(0)
	// The body is still visible, but the duplicated ID is not a valid mount.
	check()
	if a.contentUIState(p) == nil {
		t.Fatal("missing visible content")
	}
}

// Exercise the full command fence, including the separate page and reader projections.
func BenchmarkObservedFileReaders(b *testing.B) {
	for _, n := range []int{1, 512} {
		for _, preview := range []int{0, 1} {
			b.Run(fmt.Sprintf("preview=%d/selected=%d", preview, n), func(b *testing.B) {
				a, p := observedFileFixture(n)
				p.installPageState(p.WithPreview(preview))
				a.prefs.Layout = int(editor.DiffSplit)
				v := a.UIState()
				if len(v.Readers) != 2-preview || len(v.Repositories[0].Pages[0].Content.Sides[0].Selections) != n {
					b.Fatal("unmounted selection fixture")
				}
				b.ReportAllocs()
				for b.Loop() {
					a.uiStateToken()
				}
			})
		}
	}
}
