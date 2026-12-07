package gitread

import (
	"context"
	"reflect"
	"testing"
)

func TestCombinedHistorySearchMetadataKeepsScopeAndOrder(t *testing.T) {
	d, git := fixture(t)
	var ids []string
	for i, date := range []string{"2024-02-03T12:00:00+00:00", "2025-04-05T12:00:00+00:00", "2026-06-07T12:00:00+00:00"} {
		t.Setenv("GIT_AUTHOR_DATE", date)
		t.Setenv("GIT_COMMITTER_DATE", date)
		write(t, d, "a", date)
		git("add", ".")
		git("commit", "-m", []string{"root metadata", "middle message", "head message"}[i])
		ids = append(ids, git("rev-parse", "HEAD"))
	}
	git("branch", "feature/needle", ids[1])
	git("tag", "-a", "release-needle", "-m", "tag", ids[1])
	r, err := Open(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		text  string
		regex bool
		tip   string
		want  []string
	}{
		{ids[1][:9], false, ids[2], []string{ids[1]}},
		{"^" + ids[1][:9] + "$", true, ids[2], []string{ids[1]}},
		{ids[1], false, ids[2], []string{ids[1]}},
		{"2025-04-05", false, ids[2], []string{ids[1]}},
		{"FEATURE/NEEDLE", false, ids[2], []string{ids[1]}},
		{"^feature/needle$", true, ids[2], []string{ids[1]}},
		{"release-needle", false, ids[2], []string{ids[1]}},
		{"needle", false, ids[0], nil},
		{"message", false, ids[2], []string{ids[2], ids[1]}},
		{"202[45]-", true, ids[2], []string{ids[1], ids[0]}},
	} {
		h, err := r.HistoryIndex(context.Background(), Query{Tips: []string{tc.tip}, Kind: "提交", Text: tc.text, Regexp: tc.regex})
		if err != nil {
			t.Fatal(tc.text, err)
		}
		if !reflect.DeepEqual(h.ids, tc.want) {
			t.Fatalf("%s: got %v want %v", tc.text, h.ids, tc.want)
		}
		if len(tc.want) > 0 {
			rows, _, err := h.Read(context.Background(), 0, 1)
			if err != nil || len(rows) != 1 || rows[0].OID != tc.want[0] {
				t.Fatal(rows, err)
			}
		}
	}
	if h, err := r.HistoryIndex(context.Background(), Query{Kind: "提交", Text: "message"}); err != nil || h.Len() != 0 {
		t.Fatal("empty scope traversed HEAD", h, err)
	}
	for _, q := range []Query{
		{Tips: []string{ids[2]}, Kind: "提交", Text: "needle", Since: "2026-01-01"},
		{Tips: []string{ids[2]}, Kind: "提交", Text: "needle", Filters: []HistoryFilter{{Path: "missing"}}},
	} {
		h, err := r.HistoryIndex(context.Background(), q)
		if err != nil || len(h.ids) != 0 {
			t.Fatal(h, err)
		}
	}
	// Git's accepted ERE extensions retain exactly the existing union,
	// even on platforms whose regex engines differ on backreferences.
	extended := Query{Tips: []string{ids[2]}, Kind: "提交", Text: `(.)\1`, Regexp: true}
	union := map[string]bool{}
	for _, kind := range []string{"提交信息", "作者", "提交者"} {
		term := extended
		term.Kind = kind
		h, err := r.HistoryIndex(context.Background(), term)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range h.ids {
			union[id] = true
		}
	}
	combined, err := r.HistoryIndex(context.Background(), extended)
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for i := len(ids) - 1; i >= 0; i-- {
		if union[ids[i]] {
			want = append(want, ids[i])
		}
	}
	if !reflect.DeepEqual(combined.ids, want) {
		t.Fatal("Git ERE results changed", combined.ids, want)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.HistoryIndex(ctx, Query{Tips: []string{ids[2]}, Kind: "提交", Text: "needle"}); err == nil {
		t.Fatal("cancellation lost")
	}
}
