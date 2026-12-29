package workspace

import (
	"errors"
	"slices"
	"testing"

	"xggit/internal/gitread"
)

func TestOpeningDistinguishesStartupFromManualRetry(t *testing.T) {
	records := []fakeSession{{path: "/a", pages: []int{1}}}
	initial := Start(records, "/a")
	explicit := initial.Done("/a")
	type tab struct {
		path  string
		saved Offline[fakeSession]
	}
	describe := func(v tab) (*gitread.Repo, Offline[fakeSession]) { return &gitread.Repo{Path: v.path}, v.saved }
	empty := slices.All([]tab(nil))
	if v := RequestedReading(initial, "/a", empty, describe); !v.Restoring || v.Remember || len(v.Snapshots) != 1 || v.Snapshots[0].pages[0] != 1 {
		t.Fatal(v)
	}
	manual := RequestedReading(explicit, "/a", empty, describe)
	if manual.Restoring || !manual.Remember || len(manual.Snapshots) != 1 {
		t.Fatal(manual)
	}
	manual.Snapshots[0].pages[0] = 7
	if saved, _ := explicit.First("/a"); saved.pages[0] != 1 {
		t.Fatal("aliased startup data")
	}
	if missing := RequestedReading(explicit, "/b", empty, describe); !missing.Remember || missing.Restoring || len(missing.Snapshots) != 0 {
		t.Fatal(missing)
	}
	offline := Unavailable(fakeSession{path: "/a", pages: []int{2}})
	tabs := slices.All([]tab{{path: "/a"}, {"/b", offline}, {"/a", offline}, {"/a", Unavailable(fakeSession{path: "/a", pages: []int{3}})}})
	retry := RequestedReading(explicit, "/a", tabs, describe)
	if !retry.Restoring || !retry.Remember || len(retry.Snapshots) != 1 || retry.Snapshots[0].pages[0] != 2 {
		t.Fatal(retry)
	}
	retry.Snapshots[0].pages[0]++
	if offline.Snapshot().pages[0] != 2 {
		t.Fatal("aliased failed tab")
	}
}

func TestOpeningFailureChecksReplacementWindowWithoutASavedTab(t *testing.T) {
	failure := errors.New("discovery")
	for _, saved := range []bool{false, true} {
		for _, dialog := range []bool{false, true} {
			for _, replaced := range []bool{false, true} {
				v := OpenReading[int]{}
				if saved {
					v.Snapshots = []int{7}
				}
				checked, installed := 0, 0
				apply, err := v.Failure(failure, dialog, func() bool { checked++; return replaced }, func(n int, got error) {
					if n != 7 || got != failure {
						t.Fatal(n, got)
					}
					installed++
				})
				if err != failure || checked != 0 || installed != 0 || (apply != nil) != (dialog || saved) {
					t.Fatal("premature callback or lost error")
				}
				if apply != nil {
					apply()
				}
				if checked > 1 || (checked == 1) != dialog || installed > 1 || (installed == 1) != (saved && !(dialog && replaced)) {
					t.Fatal(saved, dialog, replaced, checked, installed)
				}
			}
		}
	}
}

func TestOpeningFocusSeparatesHandoffFromActivation(t *testing.T) {
	r := &gitread.Repo{Path: "/a", Common: "/repo"}
	active := func(i int) int { return i + 1 }
	describe := func(i int) (*gitread.Repo, bool) {
		if i == 3 {
			return &gitread.Repo{Path: "/b", Common: "/repo"}, false
		}
		if i == 4 {
			return &gitread.Repo{Path: "/a", Common: "/other"}, false
		}
		return r, i == 2
	}
	for _, item := range []struct {
		front, current, origin                   int
		continuous, restoring, activate, handoff bool
	}{
		{1, 1, 2, true, false, true, false},
		{1, 1, 2, true, true, true, true},
		{1, 1, 2, false, false, false, false},
		{1, 2, 2, true, false, false, false},
		{1, 1, 3, true, false, false, false},
		{0, 0, 0, true, false, true, true},
		{2, 2, 3, true, false, true, true},
		{3, 3, 4, true, false, true, true},
		{4, 4, 5, true, false, true, true},
	} {
		d := Discovery[int]{Repo: r, Restoring: item.restoring, Foreground: item.front, Describe: describe}
		activate, handoff := d.CommandFocus("repo.open", item.current, item.continuous, active(item.front) == item.origin, nil)
		if activate != item.activate || handoff != item.handoff {
			t.Fatal(item, activate, handoff)
		}
	}
	for _, visible := range []bool{false, true} {
		d := Discovery[int]{Repo: r, Restoring: true, Foreground: 2, Describe: describe}
		activate, handoff := d.CommandFocus("page.refresh", 1, false, false, func() bool { return visible })
		if activate != visible || handoff != visible {
			t.Fatal(visible)
		}
	}
}
