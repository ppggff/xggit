package files

import (
	"context"
	"errors"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/workspacesnapshot"
)

type readingHost struct {
	*fakeHost
	binding *gitread.Binding
}

func (h readingHost) List() ListHost { return h }

func (h readingHost) Binding() (*gitread.Binding, error) { return h.binding, nil }

func TestFolderBatchChoosesASingleBindingAndRetiresTheOldRead(t *testing.T) {
	h := readingHost{newHost(browsing()), gitread.NewBinding(gitread.Executor{})}
	batch := func(first, second string) (feature.Intent[Host], error) {
		return Expand(h, Expansion{Tree: "files", TreeChanges: []cmdexec.DirectoryChange{{Target: first, Expanded: true}, {Target: second, Expanded: true}}})
	}
	for _, pair := range [][2]string{{"a", "b"}, {"b", "a"}} {
		v, err := batch(pair[0], pair[1])
		if err != nil {
			t.Fatal(err)
		}
		start, err := v.Start(h)
		if err != nil || start.Binding != h.binding || v.(*folding).binding != h.binding {
			t.Fatalf("lost binding for %v: %v", pair, err)
		}
		start.Release()
		if v.(*folding).binding != nil {
			t.Fatal("kept the binding after release")
		}
	}
	before := h.page.State
	h.page.State = before.WithDirectory(before.Directory().WithFailure("b", "unavailable"), true)
	v, err := batch("a", "b")
	if err != nil || v.(*folding).read {
		t.Fatal("failed folders require an explicit retry", err)
	}
	h.page.State = before.WithReading(Reading{All: true})
	h.slot.Busy = true
	if _, err := batch("b", "a"); err == nil {
		t.Fatal("joined a competing read of the whole tree")
	}
	h.slot.Busy = false
	if _, err := batch("b", "a"); err != nil {
		t.Fatal("stale metadata prevented opening", err)
	}
	h.page.State = before
	canceled := false
	h.slot.OnResult = func(err error) { canceled = errors.Is(err, context.Canceled) }
	h.slot.Busy = true
	h.run(t, "tree.expand", `{"tree":"files","target":"b","expanded":true}`)
	if !canceled || !h.slot.Busy || h.page.State.reading.Folder != "b" {
		t.Fatal(canceled, h.slot, h.page.State.reading)
	}
	h.Finish(t)
}
func TestOpeningOnlyKnownFoldersAndClosingAnIdleTree(t *testing.T) {
	h := newHost(browsing())
	h.page.Window = false
	c := h.commands()
	c.Refuses(t, "tree.expand", `{"tree":"files","expanded":true,"mode":"loaded","target":"a"}`, "不能与批量")
	c.Refuses(t, "tree.expand", `{"tree":"files","expanded":true,"treeChanges":[{"target":"a","expanded":true}],"mode":"loaded"}`, "不能混合")
	c.Refuses(t, "tree.expand", `{"tree":"files","treeChanges":[{"target":"a","expanded":true}],"mode":"loaded"}`, "不能混合")
	if _, err := c.Prepare("tree.expand", `{"tree":"files","mode":"loaded","expanded":true}`); err != nil {
		t.Fatal(err)
	}
	seq := h.slot.Seq
	h.run(t, "tree.expand", `{"tree":"files","expanded":false}`)
	if h.slot.Seq != seq {
		t.Fatal("stopped an idle slot")
	}
	h.page.Window = true
	h.page.State = h.page.State.WithDirectory(h.page.State.Directory().WithFailure("b", "broken"), true)
	h.slot.Err = "broken"
	h.run(t, "tree.retry", `{"target":"b"}`)
	if h.slot.Err != "" {
		t.Fatal("kept a previous failure", h.slot.Err)
	}
	h.Finish(t)
}
func TestRelistingAndRestoredModeOwnTheirValues(t *testing.T) {
	s := browsing()
	if _, ok := s.WithFiles(paths("folder/"), true).Known("folder"); ok {
		t.Fatal("directory selected as a file")
	}
	changed := s.Arranged(true, false)
	if changed.Generation() != s.Generation()+1 || changed.Token(1) == s.Token(1) {
		t.Fatal("reused a stale list token")
	}
	for _, mode := range []int{0, 1} {
		saved := &workspacesnapshot.AppFilesModeReading{Mode: mode, Path: "file", OpenDirs: []string{"a"}}
		c := gitread.Comparison{New: "other"}
		got := s.WithLeft(c, saved)
		saved.OpenDirs[0] = "changed"
		view := got.Left(mode, c)
		if view == nil || view.Path != "file" || view.OpenDirs[0] != "a" {
			t.Fatal(mode, view)
		}
		view.OpenDirs[0] = "changed"
		if got.Left(mode, c).OpenDirs[0] != "a" || got.Left(1-mode, c) != nil || got.Left(mode, gitread.Comparison{}) != nil {
			t.Fatal("restored a different directory")
		}
	}
}
