package app

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
)

func TestNavigatorCompactCommitsMatchFullCandidates(t *testing.T) {
	a := navFixture()
	s := a.current()
	s.repo.Path = "/tree/目录<&>"
	s.displayName = "Project🌏"
	rows := make([]gitread.Commit, 128)
	for i := range rows {
		rows[i] = gitread.Commit{OID: fmt.Sprintf("%040x", len(rows)-i), Message: "Fix same title", Author: "test author"}
	}
	rows[3].OID = strings.Repeat("B", 64)
	rows[3].Author = "AbC作者"
	rows[3].Message = "Hidden-only-xyz\n修复\n\n" + strings.Repeat("body", 4096)
	rows[4].Message = "invalid\xffsubject"
	rows[5].OID = "abcdef0"
	rows[6].OID = "abcdef00"
	rows[7].OID = "non-hex-target"
	rows[8].OID = " " + rows[9].OID
	rows[10].OID = rows[3].OID
	rows[10].Message = "Later duplicate"
	s.current().timeline = s.current().timeline.WithCommits(rows)
	key := s.repo.Identity()
	a.prefs.Stars[key] = []bookmark.Bookmark{{Kind: "commit", Target: rows[0].OID, Label: "saved"}}
	a.prefs.Recent[key] = []bookmark.Bookmark{{Kind: "commit", Target: rows[0].OID}, {Kind: "commit", Target: rows[1].OID}}
	a.prefs.NavigatorRecent = []navVisit{
		{Common: key, Worktree: s.repo.Path, Kind: "commit", Target: rows[2].OID, Label: "visit"},
		{Common: key, Worktree: "/another", Kind: "commit", Target: rows[3].OID},
	}

	for _, short := range []int{0, 7, 64} {
		a.prefs.HashLength = short
		full := a.navigatorSources()
		n := navigatorState{context: s, query: "fix", category: "全部", dirty: true}
		a.refreshNavigatorSource(&n)
		h := n.commits
		if h == nil || len(h.rows) != len(rows)-6 || len(n.source)+len(h.rows) != len(full) {
			t.Fatal("unexpected compact or full candidate count", short, len(n.source), len(full))
		}
		// Match every row, including the ones outside the visible 50.
		want := map[string]navCandidate{}
		for _, v := range full {
			want[v.ID] = v
		}
		check := func(v navCandidate) {
			if old, ok := want[v.ID]; !ok || old != v {
				t.Fatalf("different or repeated %q: %+v / %+v", v.ID, old, v)
			}
			delete(want, v.ID)
		}
		for _, v := range n.source {
			check(v)
		}
		for i := range h.rows {
			check(h.candidate(i, h.id(i)))
		}
		if len(want) != 0 {
			t.Fatal("lost candidates", len(want))
		}
		for _, q := range []string{"", "fix", "hidden-only-xyz", "abc作者 修复", "🌏 title", "目录", ">fix", "no-such-item-!", "abcdef0", "0000000", rows[3].OID, "invalid\xff", "abcdef01"} {
			for _, category := range []string{"", "全部", "命令", "收藏", "最近", "提交", "页面"} {
				old := navigatorState{context: s, source: full, query: q, category: category}
				current := navigatorState{context: s, source: n.source, commits: h, query: q, category: category}
				old.refresh("en")
				current.refresh("en")
				if old.total != current.total || old.selectedID != current.selectedID || old.row != current.row || !reflect.DeepEqual(old.results, current.results) {
					t.Fatalf("short=%d category=%s query=%q old=%d current=%d", short, category, q, old.total, current.total)
				}
			}
		}
	}
}

func TestNavigatorCommitQueryMatchesFormattedText(t *testing.T) {
	rng := rand.New(rand.NewPCG(87, 14))
	sample := func(alphabet []rune, n int) string {
		var b strings.Builder
		for range n {
			b.WriteRune(alphabet[rng.IntN(len(alphabet))])
		}
		return b.String()
	}
	letters := []rune("aAefc ·/_.1Äİi界ΔKπ🔎")
	for i := range 4096 {
		row := navigatorCommit{
			oid:    sample([]rune("abcdefABCDEF0123456789"), []int{7, 8, 12, 40, 64}[i%5]),
			author: sample(letters, rng.IntN(32)), subject: sample(letters, rng.IntN(84)),
		}
		if i%7 == 0 {
			row.subject += "\xffCross"
			row.author += "\xfe"
		}
		h := navigatorCommitSource{short: 7 + rng.IntN(58), prefix: sample(letters, rng.IntN(30)) + " · ", rows: []navigatorCommit{row}}
		item := h.candidate(0, h.id(0))
		// Mix exact IDs, random misses and matches across each join.
		terms := []string{row.oid, "A·界", "İ k", "deadBEEF", "a\xff", "·", "a7π", "", sample(letters, 6)}
		query := terms[i%len(terms)]
		if i%4 == 1 {
			text := item.Title
			if i%2 == 0 {
				text = item.Detail
			}
			var b strings.Builder
			for _, r := range text {
				if rng.IntN(4) == 0 {
					b.WriteRune(r)
				}
			}
			query = b.String()
		}
		rank := newNavigatorScorer(query)
		full, matched := rank.score(&item)
		q := h.prepare(&rank)
		got, ok := q.score(row)
		if got != full || ok != matched {
			t.Fatalf("case %d query %q in %q / %q: compact %d %v, full %d %v", i, query, item.Title, item.Detail, got, ok, full, matched)
		}
	}
}

func TestNavigatorCompactCommitSnapshotAndRelease(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := stateScaleFixture("history", 120)
	s := a.current()
	p := s.current()
	p.id = "original"
	target := p.timeline.ID(80)
	{
		nextCommits := p.timeline.Commits()
		nextCommits[80].Message = "Only target\n\nprivate body"
		p.timeline = p.timeline.WithCommits(nextCommits)
	}
	{
		nextCommits := p.timeline.Commits()
		nextCommits[80].Author = "Original author"
		p.timeline = p.timeline.WithCommits(nextCommits)
	}
	title := a.short(target) + " Only target"
	auxiliaryRun(t, a, "navigation.open", cmdexec.Args{})
	n := &a.navigator
	if n.commits != nil {
		t.Fatal("opening should defer ordinary commits")
	}
	auxiliaryRun(t, a, "navigation.input", cmdexec.Args{Category: "commits", ProjectionToken: a.navigatorToken()})
	h := n.commits
	if h == nil || n.total != 120 || len(n.results) != 50 {
		t.Fatal(n.total, len(n.results))
	}
	auxiliaryRun(t, a, "navigation.input", cmdexec.Args{Query: cmdexec.Text("Only target"), ProjectionToken: a.navigatorToken()})
	state := a.navigatorUIState()
	if n.commits != h || state.Count != 1 || state.Total != 1 || state.Category != "commits" || state.Candidates[0].Title != title || state.Candidates[0].ID != state.Selected {
		t.Fatal("command did not reuse the captured rows or selected another item", state)
	}
	command := state.Candidates[0].Activation
	var args cmdexec.Args
	if command.ID != "history.locate" || json.Unmarshal(command.Arguments, &args) != nil || args.Target != target || args.Page != p.id || args.Worktree != s.repo.Path || args.Repository != s.repo.Identity() {
		t.Fatal("wrong activation", command)
	}
	saved := n.results[0].Item
	{
		nextCommits := p.timeline.Commits()
		nextCommits[80] = gitread.Commit{OID: "changed", Message: "new"}
		p.timeline = p.timeline.WithCommits(nextCommits)
	}
	a.prefs.HashLength = 64
	s.repo.Path = "/other"
	got := h.candidate(80, h.id(80))
	if got != saved || a.validateNav(got) == nil {
		t.Fatal("stale row followed a changed worktree or page", got)
	}
	auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "navigator"})
	a.prepareNavigatorPresentation()
	if n.commits != nil || n.source != nil || n.results != nil || n.sourceHead != nil || n.sourceIncludesCommits {
		t.Fatal("closed navigator held candidate state")
	}
}
