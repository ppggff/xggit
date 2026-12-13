package gitread

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestPackedHistoryIDsRoundTrip(t *testing.T) {
	for _, width := range []int{40, 64} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			ids := make([]string, 2117)
			for i := range ids {
				ids[i] = fmt.Sprintf("%0*x", width, i+1)
			}
			ids[0] = strings.Repeat("a", width)
			ids[1] = strings.Repeat("b", width)
			ids[37] = ids[1]
			h := &HistoryIndex{ids: slices.Clone(ids)}
			next := h.CompactForPaging(t.Context())
			if next == h || !next.HasPackedIDs() || next.ids != nil || len(next.packed.raw) != len(ids)*width/2 || next.Len() != h.Len() || next.CompactForPaging(t.Context()) != next || h.HasPackedIDs() || !slices.Equal(ids, h.ids) {
				t.Fatal("index changed or retained textual IDs")
			}
			for _, r := range [][2]int{{0, 0}, {0, len(ids)}, {1, 2}, {28, 153}, {647, 675}, {2091, 2117}, {2117, 2117}} {
				if !slices.Equal(next.idRange(r[0], r[1]), ids[r[0]:r[1]]) {
					t.Fatal("range mismatch", r)
				}
			}
			for _, id := range []string{ids[0], ids[37], ids[755], ids[len(ids)-1], strings.ToUpper(ids[1]), ids[1][:width-1], ids[1] + "ff", ids[0][2:] + ids[1][:2]} {
				if next.Position(id) != h.Position(id) {
					t.Fatal("position mismatch", id, next.Position(id), h.Position(id))
				}
			}
			prefix := &HistoryIndex{prefixOnly: true, ids: slices.Clone(ids[:203])}
			if !next.ExtendsPrefix(prefix) {
				t.Fatal("valid prefix lost")
			}
			prefix.ids[200] = ids[0]
			if next.ExtendsPrefix(prefix) {
				t.Fatal("accepted changed prefix")
			}
		})
	}
}

func TestPackedHistoryIDAlphabet(t *testing.T) {
	for _, n := range []int{40, 64} {
		raw := []byte(strings.Repeat("0", n))
		dst := make([]byte, n/2)
		for i := range raw {
			for j := range 256 {
				raw[i] = byte(j)
				id := string(raw)
				ok := decodeOID(dst, id)
				if ok != validOID(id) || ok && hex.EncodeToString(dst) != id {
					t.Fatalf("incorrect decode size=%d position=%d byte=%d", n, i, j)
				}
			}
			raw[i] = '0'
		}
	}
}

func TestPackedHistoryIDsDeclineInvalidOrNonLocalIndex(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	id := strings.Repeat("a", 40)
	h := &HistoryIndex{ids: []string{id}}
	if h.CompactForPaging(ctx) != h {
		t.Fatal("converted canceled index")
	}
	for _, idx := range []*HistoryIndex{
		nil, {}, {ids: []string{""}}, {ids: []string{id, id + "aa"}}, {ids: []string{id, strings.ToUpper(id)}},
		{ids: []string{id, strings.Repeat("a", 64)}}, {ids: []string{id}, prefixOnly: true},
		{ids: []string{id}, endpoint: SSHConfig{Host: "example.invalid"}},
		{ids: []string{id}, query: Query{Follow: true}}, {ids: []string{id}, query: Query{Text: "filter"}},
	} {
		if idx.CompactForPaging(t.Context()) != idx || idx.HasPackedIDs() {
			t.Fatal("transformed ineligible index", idx)
		}
	}
}
func TestPackedHistoryIDsReadFixedTraversal(t *testing.T) {
	dir, g := fixture(t)
	g("commit", "--allow-empty", "-m", "root")
	g("switch", "-c", "side")
	g("commit", "--allow-empty", "-m", "subject", "-m", "unique-needle")
	g("switch", "main")
	g("commit", "--allow-empty", "-m", "parallel")
	g("merge", "--no-ff", "-m", "merge", "side")
	ctx := t.Context()
	repo, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	q := Query{Tips: []string{repo.Head}}
	h, err := repo.HistoryIndex(ctx, q)
	if err != nil || h.Len() != 4 {
		t.Fatal("unexpected traversal", err)
	}
	binding := NewBinding(Executor{})
	ctx = WithBinding(ctx, binding)
	next := h.CompactForPaging(ctx).WithLocalBinding(ctx, repo)
	if !next.HasPackedIDs() || next.Binding() != binding || !next.Matches(repo, q) {
		t.Fatal("lost binding")
	}
	g("commit", "--allow-empty", "-m", "new")
	full, more, err := h.Read(ctx, 0, 0)
	if err != nil || more || len(full) != 4 || len(full[0].Parents) != 2 {
		t.Fatal("missing merge", err)
	}
	got, more, err := next.Read(ctx, 0, 0)
	if err != nil || more || !EqualCommitWindows(got, full) {
		t.Fatal("fixed traversal changed", err)
	}
	page, more, err := next.Read(ctx, 1, 2)
	if err != nil || !more || !EqualCommitWindows(page, full[1:3]) {
		t.Fatal("incorrect full page", err)
	}
	all, err := h.ReadSummaries(ctx, 0, h.Len(), nil)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := next.ReadSummaries(ctx, 1, 3, all[2:3])
	if err != nil || !EqualCommitWindows(rows, all[1:]) {
		t.Fatal("incorrect summary range with holes", err)
	}
	part, again, err := next.NextSummaries(ctx, 1, 2)
	if err != nil || !again.HasPackedIDs() || !EqualCommitWindows(part, all[1:3]) {
		t.Fatal("incorrect continuation", err)
	}
	published, newIndex, err := next.PublishedSummaries(ctx, rows, nil)
	if err != nil || !EqualCommitWindows(published, all) || !slices.Equal(newIndex.idRange(0, 4), h.ids) || !next.HasPackedIDs() || newIndex.HasPackedIDs() {
		t.Fatal("inconsistent publication", err)
	}
	q.Kind, q.Text = "提交信息", "unique-needle"
	matches, idx, err := repo.FilterLoadedHistory(ctx, q, next, full, -1)
	if err != nil || idx == nil || idx.Len() != 1 || len(matches) != 1 || matches[0].Subject() != "subject" {
		t.Fatal("body filter failed", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := next.ReadSummaries(canceled, 0, 2, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation ignored", err)
	}
	if _, err := next.ReadSummaries(ctx, 1, 4, nil); err == nil {
		t.Fatal("out of range read")
	}
}
