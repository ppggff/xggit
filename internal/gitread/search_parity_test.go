package gitread

import (
	"context"
	"reflect"
	"testing"
)

func TestSearchGitwebRegexpIdentityAndPickaxeSemantics(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "code.txt", "foo old\nliteral a.b\n")
	g("add", ".")
	g("commit", "--author=Alice Example <Alice@example.test>", "-m", "base")
	root := g("rev-parse", "HEAD")
	write(t, d, "code.txt", "foo new\nliteral axb\n")
	g("add", ".")
	g("commit", "--author=Bob Example <bob@example.test>", "-m", "Fix Cache")
	tip := g("rev-parse", "HEAD")
	r, e := Open(context.Background(), d)
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	cases := []struct {
		q    Query
		want []string
	}{
		{Query{Kind: "作者", Text: "aLiCe"}, []string{root}},
		{Query{Kind: "作者", Text: "alice.*example", Regexp: true}, []string{root}},
		{Query{Kind: "作者", Text: "alice.*example"}, nil},
		{Query{Kind: "提交信息", Text: "fix (cache|memory)", Regexp: true}, []string{tip}},
		{Query{Kind: "提交", Text: "alice"}, []string{root}},
		{Query{Kind: "提交", Text: "Test"}, []string{tip, root}}, // committer metadata
		{Query{Kind: "提交", Text: "Alice|Fix", Regexp: true}, []string{tip, root}},
		{Query{Kind: "提交", Text: "Test", Filters: []HistoryFilter{{Path: "missing"}}}, nil},
		{Query{Kind: "代码变更", Text: "foo"}, []string{root}}, // count unchanged at tip
		{Query{Kind: "代码变更", Text: "FOO"}, nil},
		{Query{Kind: "代码变更", Text: "a.b", Regexp: true}, []string{root}}, // same regex count
		{Query{Kind: "代码变更", Text: "a.b"}, []string{tip, root}},
	}
	for _, tc := range cases {
		tc.q.Tips = []string{tip}
		tc.q.Limit = 1
		index, e := r.HistoryIndex(ctx, tc.q)
		if e != nil {
			t.Fatal(tc.q, e)
		}
		if !reflect.DeepEqual(index.ids, tc.want) {
			t.Fatal(tc.q, index.ids, tc.want)
		}
		if len(tc.want) > 0 {
			page, e := r.History(ctx, tc.q)
			if e != nil || len(page) != 1 || page[0].OID != tc.want[0] {
				t.Fatal(page, e)
			}
			pos, e := r.HistoryPosition(ctx, tc.q, tc.want[0])
			if e != nil || pos != 0 {
				t.Fatal(pos, e)
			}
			visible, e := r.HistoryReferences(ctx, tc.q, []Ref{{Name: "match", OID: tc.want[0]}})
			if e != nil || !visible["match"] {
				t.Fatal(visible, e)
			}
		}
		changed := tc.q
		changed.Regexp = !changed.Regexp
		if index.Matches(r, changed) {
			t.Fatal("regexp change reused old index")
		}
	}
	if hits, e := r.Grep(ctx, tip, "AXB"); e != nil || len(hits) != 0 {
		t.Fatal("literal grep case", hits, e)
	}
	if hits, e := r.Grep(ctx, tip, "A.B", SearchOptions{Regexp: true}); e != nil || len(hits) != 1 || hits[0].Line != 2 {
		t.Fatal("regex tree search", hits, e)
	}
	if _, e := r.Grep(ctx, tip, "[", SearchOptions{Regexp: true}); e == nil {
		t.Fatal("invalid grep regexp accepted")
	}
	if _, e := r.HistoryIndex(ctx, Query{Tips: []string{tip}, Kind: "提交", Text: "[", Regexp: true}); e == nil {
		t.Fatal("invalid history regexp accepted")
	}
}
