package workspace

import (
	"slices"
	"strings"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/workspacesnapshot"
)

func TestInverseProtectsTheClosedPage(t *testing.T) {
	f := Feature()
	if len(f.Inverses) != 1 || len(f.Policies) != 1 || f.Policies[0].ID != UndoClosePage || !slices.Equal(f.Policies[0].Kinds, []string{"close-page"}) {
		t.Fatal("missing policy")
	}
	r := f.Inverses[0].(ClosedPage)
	if r.Kind() != "close-page" || r.Origin() != "page.closed" || !r.Matches(cmdkernel.Effect{Kind: "page.closed"}) || r.Matches(cmdkernel.Effect{Kind: "page.opened"}) {
		t.Fatal("linked wrong effect")
	}
	if !r.Valid("p", "p", 0, false) || r.Valid("p", "p", 0, true) || !r.Valid("p", "p", 1, true) || r.Valid("p", "q", 1, true) || r.Valid("p", "p", -1, false) {
		t.Fatal("invalid legacy handling")
	}
	for _, redo := range []bool{false, true} {
		for _, exists := range []bool{false, true} {
			for _, active := range []bool{false, true} {
				for _, unchanged := range []bool{false, true} {
					want := !redo && !exists || redo && exists && active && unchanged
					if (r.Blocked(redo, exists, active, unchanged) == "") != want {
						t.Fatal(redo, exists, active, unchanged)
					}
				}
			}
		}
	}
}

func TestSameClosedPageProtectsIntentAndIgnoresGeometry(t *testing.T) {
	type page = workspacesnapshot.AppSavedPage
	a := page{PageID: "page", Kind: "file", Path: "path", ReferenceMode: "selected", Selected: []string{"a"}}
	b := a
	b.LoadedCount = 92
	b.Reading = &workspacesnapshot.AppPageReading{}
	b.TopCommit = "new"
	b.Included = map[string]bool{}
	if !SamePage(a, b, true, true) || SamePage(a, b, false, true) || SamePage(a, b, true, false) {
		t.Fatal("independent input or geometry check")
	}
	for i, edit := range []func(*page){
		func(v *page) { v.ReadingOptions = &workspacesnapshot.AppPageReadingOptions{} }, func(v *page) { v.ReferenceMode = "all" },
		func(v *page) { v.Included = map[string]bool{"ref": true} }, func(v *page) { v.Hidden = map[string]bool{"h": true} }, func(v *page) { v.Selected = nil },
		func(v *page) { v.FileFilter = "q" }, func(v *page) { v.DiffContext = "more" }, func(v *page) { v.Mode++ }, func(v *page) { v.Preview++ }, func(v *page) { v.Side++ },
		func(v *page) { v.OnlyFile = true }, func(v *page) { v.FullContext = true }, func(v *page) { v.FilesHidden = true }, func(v *page) { v.DetailsHidden = true }, func(v *page) { v.Inputs = &workspacesnapshot.AppPageInputs{} },
		func(v *page) { v.PageID = "another" }, func(v *page) { v.Path = "another" }, func(v *page) { v.Kind = "another" }, func(v *page) { v.Commit = "changed" }, func(v *page) { v.SourceRev = "other" }, func(v *page) { v.CurrentPath = "different" }, func(v *page) { v.Comparison.Old = "old" },
	} {
		changed := b
		edit(&changed)
		if SamePage(a, changed, true, true) {
			t.Fatal("accepted changed field", i)
		}
	}
}

type invalidClosed string

func (invalidClosed) MarshalJSON() ([]byte, error) { return []byte("123"), nil }
func TestClosedSnapshotHasAnIndependentBoundedPayload(t *testing.T) {
	p := []string{"retained"}
	saved := ClosedSnapshot(p)
	p[0] = "changed"
	if saved == nil || (*saved)[0] != "retained" || ClosedSnapshot(make(chan int)) != nil || ClosedSnapshot(invalidClosed("string")) != nil {
		t.Fatal("accepted unsupported payload or borrowed the reader")
	}
	atLimit := strings.Repeat("a", (256<<10)-2)
	if value := ClosedSnapshot(atLimit); value == nil || *value != atLimit || ClosedSnapshot(atLimit+"b") != nil {
		t.Fatal("historical 256 KiB boundary changed")
	}
}
