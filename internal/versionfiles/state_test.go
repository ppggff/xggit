package versionfiles

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"xggit/internal/repopath"
)

func candidateFixture(t *testing.T) Snapshot {
	t.Helper()
	s, err := Build([]Entry{{Path: "other.txt", Mode: "100644"}, {Path: "deep/nested/你好 file.go", Mode: "100644"}, {Path: ">special.txt", Mode: "100644"}, {Path: "ignored-submodule", Mode: "160000"}}, Identity{Common: "repo", Worktree: "work", Source: "source"}, strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCandidateDataBoundsPathIdentityAndLiteralRanking(t *testing.T) {
	s := candidateFixture(t)
	if len(s.Candidates) != 3 || s.Candidates[0].Path != ">special.txt" || !strings.Contains(s.Candidates[0].ID, `"source"`) || s.Candidates[0].Target != s.Revision {
		t.Fatal(s)
	}
	rows, total := Rank(s.Candidates, ">")
	if total != 1 || rows[0].Item.Path != ">special.txt" || len(rows[0].Highlight) != 1 || rows[0].Highlight[0] != 0 {
		t.Fatal(rows, total)
	}
	rows, total = Rank(s.Candidates, "dnf")
	if total != 1 || rows[0].Item.Path != "deep/nested/你好 file.go" {
		t.Fatal(rows, total)
	}
	copy := CloneSnapshot(s)
	copy.Candidates[0].Path = "mutated"
	if s.Candidates[0].Path == "mutated" {
		t.Fatal("snapshot aliases")
	}
	for _, name := range []string{"", ".", "..", "../bad", "/abs", "a/../b", "nul\x00"} {
		if repopath.Validate(name) == nil {
			t.Fatal("invalid path accepted", name)
		}
	}
	for _, entries := range [][]Entry{{{Path: "same"}, {Path: "same"}}, {{Path: strings.Repeat("x", PathBytes+1)}}} {
		if _, err := Build(entries, Identity{}, "fixed"); err == nil {
			t.Fatal("invalid snapshot accepted")
		}
	}
	entries := make([]Entry, PathLimit+1)
	for i := range entries {
		entries[i] = Entry{Path: fmt.Sprintf("%06d", i)}
	}
	if s, err := Build(entries, Identity{}, "fixed"); err == nil || s.Candidates != nil {
		t.Fatal("truncated snapshot accepted")
	}
}

func TestPickerPlanIsDetachedPreservesDraftAndInstallsOnlyExplicitRead(t *testing.T) {
	env := Environment{Current: Identity{Common: "repo", Worktree: "work", Source: "source"}, DefaultRevision: "HEAD"}
	p, err := Prepare(State{}, env, Request{ID: "navigation.files.open"})
	if err != nil || !p.NewSession || !p.State.Open || p.State.Kind != "history" || p.State.RevisionDraft != "HEAD" || p.State.Loaded {
		t.Fatal(p, err)
	}
	read, err := PrepareRead(p.State)
	if err != nil || read.Loaded || read.Revision != "" {
		t.Fatal(read, err)
	}
	snapshot := candidateFixture(t)
	s := Install(read, snapshot)
	snapshot.Candidates[0].Path = "mutated"
	if _, err := CandidateFor(s, ">special.txt", false); err != nil {
		t.Fatal("installed state aliases snapshot input", err)
	}
	filtered, err := Prepare(s, env, Request{ID: "navigation.files.filter", HasQuery: true, Query: "dnf"})
	if err != nil || filtered.State.Selected != "deep/nested/你好 file.go" || filtered.State.Total != 1 || !s.Loaded || s.Query != "" {
		t.Fatal(filtered, err)
	}
	selected, err := Prepare(filtered.State, env, Request{ID: "navigation.files.select", Path: filtered.State.Selected})
	if err != nil {
		t.Fatal(err)
	}
	filtered.State.Matches[0].Highlight[0] = 999
	if selected.State.Matches[0].Highlight[0] == 999 {
		t.Fatal("plan shares mutable highlights")
	}
	if _, err := Prepare(s, env, Request{ID: "navigation.files.select", Path: "missing"}); err == nil {
		t.Fatal("selected unknown candidate")
	}
	p, err = Prepare(s, env, Request{ID: "navigation.files.configure", HasRevision: true, Revision: ""})
	if err != nil || p.State.RevisionDraft != "" || p.State.Loaded || !p.StopRead || s.RevisionDraft != "HEAD" || !s.Loaded {
		t.Fatal(p, err)
	}
	if _, err := PrepareRead(p.State); err == nil {
		t.Fatal("loaded empty raw revision")
	}
	p, err = Prepare(s, env, Request{ID: "navigation.files.close"})
	if err != nil || p.State.Open || !p.StopRead || !p.State.Loaded || p.State.Revision != s.Revision {
		t.Fatal("close lost snapshot/draft", p, err)
	}
	env.ContextMatches = true
	p, err = Prepare(p.State, env, Request{ID: "navigation.files.open"})
	if err != nil || !p.State.Open || !p.State.Loaded || p.NewSession {
		t.Fatal("same-context reopen reset", p, err)
	}
}

func BenchmarkPicker50000Paths(b *testing.B) {
	entries := make([]Entry, PathLimit)
	for i := range entries {
		entries[i] = Entry{Path: fmt.Sprintf("pkg/module%05d/源_file.go", i)}
	}
	snapshot, err := Build(entries, Identity{}, "revision")
	if err != nil {
		b.Fatal(err)
	}
	s := Install(State{}, snapshot)
	for _, q := range []string{"", "源f", "not-found"} {
		b.Run("rank/"+q, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				Rank(snapshot.Candidates, q)
			}
		})
	}
	b.Run("select", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, err := Prepare(s, Environment{}, Request{ID: "navigation.files.select", Path: s.Matches[10].Item.Path})
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}

func TestInstallNoFilterMatchesDropsRestoredSelection(t *testing.T) {
	s := Install(State{Query: "absent", Selected: "other.txt"}, candidateFixture(t))
	if s.Total != 0 || s.Row != -1 || s.Selected != "" {
		t.Fatal("empty filtered snapshot retained a hidden target", s)
	}
}

func TestRankRetainsBestFiftyIncludingLateMatches(t *testing.T) {
	var candidates []Candidate
	for i := 100; i >= 0; i-- {
		candidates = append(candidates, Candidate{ID: fmt.Sprintf("%03d", i), Title: "dir/源a.txt"})
	}
	candidates = append(candidates, Candidate{ID: "best", Title: "源a"}, Candidate{ID: "absent", Title: "other"})
	rows, total := Rank(candidates, "源a a")
	if total != 102 || len(rows) != 50 || rows[0].Item.ID != "best" || !slices.Equal(rows[0].Highlight, []int{0, 1}) {
		t.Fatal("best match, merged highlights or count changed", total, rows[0])
	}
	for i, row := range rows[1:] {
		if row.Item.ID != fmt.Sprintf("%03d", i) || !slices.Equal(row.Highlight, []int{4, 5}) {
			t.Fatal("unstable tie or misplaced highlights", i, row)
		}
	}
}
