package app

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"sort"
	"strings"
	"testing"

	"xggit/internal/gitread"

	"xggit/internal/fuzzymatch"
)

// Independent, unbounded reference for the original parameter-menu contract.
func allParameterSuggestions(values []string, needle string) []string {
	out := slices.Clone(values)
	sort.Strings(out)
	unique := []string{}
	for _, value := range out {
		if value != "" && (len(unique) == 0 || unique[len(unique)-1] != value) {
			unique = append(unique, value)
		}
	}
	exact := false
	for _, value := range unique {
		if value == needle {
			exact = true
			break
		}
	}
	if needle != "" && !exact {
		type match struct {
			value string
			score int
		}
		matches := []match{}
		for _, value := range unique {
			score, _, ok := fuzzymatch.Field(value, needle)
			if ok {
				matches = append(matches, match{value, score})
			}
		}
		sort.SliceStable(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
		unique = nil
		for _, m := range matches {
			unique = append(unique, m.value)
		}
	}
	if len(unique) > 200 {
		unique = unique[:200]
	}
	return unique
}

func TestCommandParameterSuggestionsMatchCompleteOrdering(t *testing.T) {
	rng := rand.New(rand.NewPCG(31, 72))
	a := stateScaleFixture("history", 0)
	a.commandPanel.State = a.commandPanel.WithForm(a.commandPanel.ID(), map[string]string{})
	long := strings.Repeat("界", 240)
	special := []string{"", "same", "Same", "SAME", " a ", "a ", "\x00", "path/中文ß /𐐀", "A/候选", string([]byte{0xff, 0x23, 'A'}), long + "a"}
	for _, n := range []int{0, 1, 12, 199, 200, 201, 202, 500, 5000} {
		input := make([]string, 0, n)
		for i := range n {
			input = append(input, fmt.Sprintf("feature/%04d-Beta-项%d", i, i%23))
		}
		needles := []string{"", "no such", "项8", "fBe", "feature", "beta", " ", "候选", "\uFFFD", "same", long[:len(long)-3]}
		if len(input) > 0 {
			needles = append(needles, input[0], input[len(input)-1])
		}
		for step := range 4 {
			switch step {
			case 1:
				slices.Reverse(input)
			case 2:
				input = append(input, special...)
				input = append(input, input...)
				rng.Shuffle(len(input), func(i, j int) { input[i], input[j] = input[j], input[i] })
			case 3:
				input = append(input, "zzzz-last")
				needles = append(needles, "zzzz-last")
			}
			for _, needle := range needles {
				a.prefs.RecentRepos = slices.Clone(input)
				a.commandPanel.State = a.commandPanel.WithField("path", needle)
				want := allParameterSuggestions(input, needle)
				got := a.commandSuggestions("repo.open", "path").IDs
				if !slices.Equal(got, want) || (got == nil) != (want == nil) {
					t.Fatalf("n=%d step=%d needle=%q got %d want %d", n, step, needle, len(got), len(want))
				}
				if len(got) > 0 {
					got[0] = "edited"
				}
				if !slices.Equal(input, a.prefs.RecentRepos) {
					t.Fatal("modified input")
				}
			}
		}
	}
}

func TestCommandScopeSuggestionsWithLateExactAndMixedSources(t *testing.T) {
	a := stateScaleFixture("history", 0)
	s := a.current()
	p := s.current()
	p.installPageState(p.WithID("view"))
	a.commandPanel.State = a.commandPanel.WithForm(a.commandPanel.ID(), map[string]string{"page": p.ID(), "repository": p.repo.Identity()})
	var source []string
	for i := range 1200 {
		key := fmt.Sprintf("group/%04d-name", (1199-i)%730)
		s.refs = append(s.refs, gitread.Ref{Kind: "branch", Name: key})
		source = append(source, key)
	}
	s.refs = append(s.refs, gitread.Ref{Kind: "tag", Name: "not-a-commit", TargetType: "tree"}, gitread.Ref{Kind: "branch", Name: "zzz-last"})
	p.timeline = p.timeline.WithIncluded(map[string]bool{"group/0123-name": true, "on": true, "off": false})
	p.timeline = p.timeline.WithHidden(map[string]bool{"on": true, "group/hidden": true, "false": false})
	source = append(source, "zzz-last", "on", "group/hidden")
	for _, needle := range []string{"", "group", "name", "group/hidden", "ZzZ", "zzz-last", "off", "false", "not-a-commit", "on"} {
		a.commandPanel.State = a.commandPanel.WithField("target", needle)
		got := a.commandSuggestions("history.scope", "target").IDs
		want := allParameterSuggestions(source, needle)
		if !slices.Equal(got, want) || (got == nil) != (want == nil) || cap(got) != len(got) {
			t.Fatal(needle, len(got), len(want), cap(got))
		}
	}
	a.commandPanel.State = a.commandPanel.WithField("target", "inexact")
	if got := a.commandSuggestions("commands.form", "target").IDs; len(got) != commandObservationCount() {
		t.Fatal("truncated command IDs", len(got))
	}
	a.commandPanel.State = a.commandPanel.WithField("page", "closed")
	if got := a.commandSuggestions("history.scope", "target").IDs; len(got) != 0 {
		t.Fatal("wrong page")
	}
}
