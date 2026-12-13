package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"xggit/internal/gitread"
)

// Full projections serve as an independent reference for compact candidates.
func (a *App) navigatorSources() []navCandidate {
	items, _ := a.collectNavigatorSources(navigatorExpanded)
	return items
}

func BenchmarkNavigatorCommitSources(b *testing.B) {
	for _, kind := range []string{"single", "shared", "copies", "disjoint"} {
		a := stateScaleFixture("history", 8000)
		a.prefs.OperationsDisabled = true
		s := a.current()
		base := s.current().commits
		for i := range base {
			base[i].Message = "sample subject"
			base[i].Author = "writer"
		}
		expect := len(base)
		if kind != "single" {
			for i := 1; i < 4; i++ {
				p := newPage(s.repo, fmt.Sprint(i), "history")
				p.id = fmt.Sprint(i)
				p.commits = base
				if kind == "copies" || kind == "disjoint" {
					p.commits = slices.Clone(base)
				}
				if kind == "disjoint" {
					expect += len(p.commits)
					for j := range p.commits {
						p.commits[j].OID = fmt.Sprintf("%040x", len(base)*i+j+1)
					}
				}
				s.pages.Append(p)
			}
		}
		b.Run(kind, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				items, history := a.collectNavigatorSources(navigatorSearchable)
				count := 0
				if history != nil {
					count = len(history.rows)
				}
				for i := range items {
					if items[i].Kind == "commit" {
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
func TestNavigatorSourcesDeduplicateBeforeFormatting(t *testing.T) {
	a := navFixture()
	s := a.current()
	var rows []gitread.Commit
	for i := range 5 {
		rows = append(rows, gitread.Commit{OID: fmt.Sprintf("%040x", 10+i), Author: fmt.Sprintf("author-%d", i), Message: fmt.Sprintf("first-%d", i)})
	}
	s.current().commits = rows[:1]
	other := slices.Clone(rows[1:3])
	other[0].Message = "earliest copy"
	other[0].Author = "original"
	for i, window := range [][]gitread.Commit{other, rows[:4], rows[:2], rows[2:], rows} {
		p := newPage(s.repo, fmt.Sprint(i), "history")
		p.id = fmt.Sprint(i)
		p.commits = window
		s.pages.Append(p)
	}
	key := s.repo.Identity()
	a.prefs.Recent[key] = []Bookmark{{Kind: "commit", Target: rows[1].OID, Label: "saved title"}}
	a.prefs.Stars[key] = []Bookmark{{Kind: "commit", Target: rows[1].OID, Label: "star title"}}
	for _, all := range []bool{false, true} {
		mode := navigatorSavedOnly
		if all {
			mode = navigatorExpanded
		}
		items, _ := a.collectNavigatorSources(mode)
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
