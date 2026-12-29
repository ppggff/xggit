package app

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"xggit/internal/feature/navigator"

	"xggit/internal/bookmark"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/graph"
)

// Full projections serve as an independent reference for compact candidates.
func (a *App) navigatorSources() []navCandidate {
	return a.collectNavigatorSources(navigatorExpanded).Rows()
}

func BenchmarkNavigatorCommitSources(b *testing.B) {
	for _, kind := range []string{"single", "indexed", "shared", "copies", "disjoint"} {
		a := stateScaleFixture("history", 8000)
		a.prefs.OperationsDisabled = true
		s := a.current()
		base := s.current().timeline.Commits()
		for i := range base {
			base[i].Message = "sample subject"
			base[i].Author = "writer"
		}
		s.current().timeline = s.current().timeline.WithSeries(history.PublishedSeries(base))
		expect := len(base)
		if kind == "indexed" {
			s.current().timeline = s.current().timeline.Accept(base, graph.BuildIndexed(base, nil))
		} else if kind != "single" {
			for i := 1; i < 4; i++ {
				p := newPage(s.repo, fmt.Sprint(i), "history")
				p.installPageState(p.WithID(fmt.Sprint(i)))
				p.timeline = p.timeline.WithSeries(history.PublishedSeries(base))
				if kind == "copies" || kind == "disjoint" {
					p.timeline = p.timeline.WithCommits(slices.Clone(base))
				}
				if kind == "disjoint" {
					expect += p.timeline.Len()
					{
						nextCommits := p.timeline.Commits()
						for j := range nextCommits {
							nextCommits[j].OID = fmt.Sprintf("%040x", len(base)*i+j+1)
						}
						p.timeline = p.timeline.WithCommits(nextCommits)
					}

				}
				s.pages.Append(p)
			}
		}
		b.Run(kind, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				source := a.collectNavigatorSources(navigatorSearchable)
				history := source.Commits()
				count := 0
				if history.Present() {
					count = history.Len()
				}
				for i := range source.Len() {
					if source.At(i).Kind == "commit" {
						count++
					}
				}
				if count != expect {
					b.Fatal(count, expect)
				}
			}
		})
	}
}

func TestNavigatorPublishedPrefixesAndOverlappingWindows(t *testing.T) {
	a := navFixture()
	s := a.current()
	rows := make([]gitread.Commit, 197)
	for i := range rows {
		rows[i] = gitread.Commit{OID: fmt.Sprintf("%040x", i+1), Message: fmt.Sprintf("Subject %03d", i), SummaryOnly: true, Author: "author"}
	}
	rows[90].OID = strings.Repeat("B", 64)
	rows[44].OID = "invalid-target"
	s.current().timeline = s.current().timeline.WithSeries(history.PublishedSeries(rows[:20]))
	other := newPage(s.repo, "other", "history")
	other.timeline = other.timeline.Accept(rows, graph.BuildIndexed(rows, nil))
	s.pages.Append(other)
	prefix := newPage(s.repo, "shorter", "history")
	prefix.timeline = prefix.timeline.WithSeries(history.PublishedSeries(rows[:102]))
	s.pages.Append(prefix)
	a.prefs.Stars[s.repo.Identity()] = []bookmark.Bookmark{{Kind: "commit", Target: rows[3].OID, Label: "saved"}}
	a.prefs.Recent[s.repo.Identity()] = []bookmark.Bookmark{{Kind: "commit", Target: rows[80].OID, Label: "saved"}}
	if got := publishedNavigatorWindow(s); got.Len() != len(rows) || !got.Key().Identifies(rows) {
		t.Fatal("lost unique published order")
	}
	compare := func() {
		t.Helper()
		all := a.navigatorSources()
		source := a.collectNavigatorSources(navigatorSearchable)
		list, h := source.Rows(), source.Commits()
		if !h.Present() || len(list)+h.Len() != len(all) {
			t.Fatal("missing candidates")
		}
		for _, q := range []string{"", "author", "invalid-target", "Subject 044", "subject 102", rows[90].OID, "0b3", "subject 0"} {
			for _, cat := range []string{"全部", "提交", "最近", "收藏"} {
				want := testNavigator(s, q, cat, all, navigatorCommitSource{})
				got := testNavigator(s, q, cat, list, h)
				want = want.Refresh(navigatorContext(want.Context()), english.Text([]string{"en"}))
				got = got.Refresh(navigatorContext(got.Context()), english.Text([]string{"en"}))
				if got.Total() != want.Total() || got.SelectedID() != want.SelectedID() || got.Row() != want.Row() || !reflect.DeepEqual(got.Matches(), want.Matches()) {
					t.Fatal("rank changed", q, cat)
				}
			}
		}
	}
	compare()
	original := other.timeline.Series()
	other.timeline = other.timeline.WithCommits(slices.Clone(rows))
	{
		nextCommits := other.timeline.Commits()
		nextCommits[0].Message = "Later duplicate"
		other.timeline = other.timeline.WithCommits(nextCommits)
	}
	if publishedNavigatorWindow(s).Loaded() {
		t.Fatal("accepted two distinct windows")
	}
	compare()
	other.timeline = other.timeline.WithSeries(original)
	other.timeline = other.timeline.Accept(rows, graph.BuildIndexed(slices.Clone(rows), nil))
	if publishedNavigatorWindow(s).Loaded() {
		t.Fatal("accepted an unrelated published layout")
	}
	other.timeline = other.timeline.Accept(rows, graph.BuildIndexed(rows[:103], nil))
	if publishedNavigatorWindow(s).Loaded() {
		t.Fatal("accepted a shorter layout")
	}
	s.current().timeline = s.current().timeline.WithCommits(nil)
	prefix.timeline = prefix.timeline.WithCommits(nil)
	other.timeline = other.timeline.WithCommits(slices.Clone(rows))
	{
		nextCommits := other.timeline.Commits()
		nextCommits[160].OID = rows[19].OID
		other.timeline = other.timeline.WithCommits(nextCommits)
	}
	duplicates := other.timeline.Commits()
	other.timeline = other.timeline.Accept(duplicates, graph.BuildIndexed(duplicates, nil))
	if publishedNavigatorWindow(s).Loaded() {
		t.Fatal("accepted duplicate IDs")
	}
	compare()
}

func TestNavigatorHashAcceptsOnlyHexBeforeTrimmingInput(t *testing.T) {
	for n := range 67 {
		id := strings.Repeat("a", n)
		want := n >= 7 && n <= 64
		if navigator.IsHash(id) != want || (navigator.Hash("\u2002"+id+"\t") != "") != want {
			t.Fatal("hash length", n)
		}
	}
	for _, n := range []int{7, 40, 64} {
		raw := []byte(strings.Repeat("0", n))
		for i := range raw {
			for b := range 256 {
				raw[i] = byte(b)
				id := string(raw)
				want := strings.ContainsRune("0123456789ABCDEFabcdef", rune(b))
				if navigator.IsHash(id) != want {
					t.Fatal("hash alphabet", n, i, b)
				}
				// A typed query has always been trimmed; an existing candidate
				// containing any extra spaces is not a compact hash target.
				q := strings.TrimSpace(id)
				if len(q) < 7 || strings.Trim(q, "0123456789ABCDEFabcdef") != "" {
					q = ""
				}
				if navigator.Hash(id) != q {
					t.Fatal("typed hash", n, i, b)
				}
			}
			raw[i] = '0'
		}
	}
}
func TestNavigatorSourcesDeduplicateBeforeFormatting(t *testing.T) {
	a := navFixture()
	s := a.current()
	var rows []gitread.Commit
	for i := range 5 {
		rows = append(rows, gitread.Commit{OID: fmt.Sprintf("%040x", 10+i), Author: fmt.Sprintf("author-%d", i), Message: fmt.Sprintf("first-%d", i)})
	}
	s.current().timeline = s.current().timeline.WithCommits(rows[:1])
	other := slices.Clone(rows[1:3])
	other[0].Message = "earliest copy"
	other[0].Author = "original"
	for i, window := range [][]gitread.Commit{other, rows[:4], rows[:2], rows[2:], rows} {
		p := newPage(s.repo, fmt.Sprint(i), "history")
		p.installPageState(p.WithID(fmt.Sprint(i)))
		p.timeline = p.timeline.WithCommits(window)
		s.pages.Append(p)
	}
	key := s.repo.Identity()
	a.prefs.Recent[key] = []bookmark.Bookmark{{Kind: "commit", Target: rows[1].OID, Label: "saved title"}}
	a.prefs.Stars[key] = []bookmark.Bookmark{{Kind: "commit", Target: rows[1].OID, Label: "star title"}}
	for _, all := range []bool{false, true} {
		mode := navigatorSavedOnly
		if all {
			mode = navigatorExpanded
		}
		items := a.collectNavigatorSources(mode).Rows()
		var ids []string
		for _, v := range items {
			if v.Kind != "commit" {
				continue
			}
			ids = append(ids, v.Target)
			if v.Target == rows[1].OID && (!v.Recent || !v.Star || !strings.HasSuffix(v.Title, " earliest copy") || !strings.HasSuffix(v.Detail, " · original")) {
				t.Fatal("changed precedence, metadata, or bookmark flags", v)
			}
		}
		want := []string{rows[1].OID}
		if all {
			want = nil
			for _, r := range rows {
				want = append(want, r.OID)
			}
		}
		if !slices.Equal(ids, want) {
			t.Fatal("wrong order", ids, want)
		}
	}
}
