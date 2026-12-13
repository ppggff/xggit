package gitread

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

func TestSummaryParentIDsAcrossWindows(t *testing.T) {
	for _, n := range []int{40, 64} {
		var input strings.Builder
		for i := range 200 {
			fmt.Fprintf(&input, "%0*x\x00", n, i+1)
		}
		ids, err := parseHistoryIDs(strings.NewReader(input.String()))
		if err != nil {
			t.Fatal(err)
		}
		// A nonzero window with holes, a repeated parent, a long gap and a
		// boundary ID outside the traversal. Order and multiplicity come from Git.
		width := 2048 / (n + 1)
		start := width - 4
		outside := strings.Repeat("d", n)
		fields := []string{
			ids[start+2],
			ids[width+2] + " " + ids[start+3] + " " + ids[width+2],
			ids[width],
			" \t" + outside + "\u2003" + ids[width+1] + "  ",
			ids[len(ids)-1],
			"",
		}
		offsets := []int{0, 1, 3, 4, 6, 7}
		positions := make([]int, len(fields))
		var stream bytes.Buffer
		for i, offset := range offsets {
			positions[i] = start + offset
			fmt.Fprintf(&stream, "%s\x00%s\x00A\x001\x00title\x00", ids[start+offset], fields[i])
		}
		data := stream.Bytes()
		var rows []Commit
		err = scanSummaries(iotest.OneByteReader(bytes.NewReader(data)), ids, summarySlots{count: len(positions), sparse: positions}, func(pos int, c Commit) error {
			if pos != positions[len(rows)] || ids[pos] != c.OID {
				t.Fatal("wrong traversal position", pos)
			}
			rows = append(rows, c)
			return nil
		})
		clear(data)
		if err != nil || len(rows) != len(fields) {
			t.Fatal(n, len(rows), err)
		}
		for i, row := range rows {
			if row.Parents == nil || !slices.Equal(row.Parents, strings.Fields(fields[i])) {
				t.Fatal(n, i, row.Parents)
			}
		}
		rows[0].Parents[0] = "changed"
		if ids[start+2] != fields[0] {
			t.Fatal("writable parents alias index")
		}
	}
}

func TestSummaryParentValidationWithoutIndex(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 64)
	for _, field := range []string{"", a, b, "  ", a + " " + b, "\t" + b + "\u2002" + a, "broken", a + " " + strings.ToUpper(b), a + " " + b + " " + a + "x", strings.Repeat("x", 40)} {
		want := strings.Fields(field)
		ok := true
		for _, p := range want {
			ok = ok && validOID(p)
		}
		for _, indexed := range []bool{false, true} {
			var ids []string
			var positions []int
			if indexed {
				ids = []string{b, a}
				positions = []int{0}
			}
			calls := 0
			err := scanSummaries(strings.NewReader(b+"\x00"+field+"\x00A\x001\x00msg\x00"), ids, summarySlots{count: len(positions), sparse: positions}, func(_ int, c Commit) error {
				calls++
				if c.Parents == nil || !slices.Equal(c.Parents, want) {
					t.Fatal("parents", c.Parents, want)
				}
				return nil
			})
			if (err == nil) != ok || ok && calls != 1 || !ok && calls != 0 {
				t.Fatal(field, indexed, err, calls)
			}
		}
	}
}

func TestSummaryMissingPositionsRelativeToWindow(t *testing.T) {
	cfg := SSHConfig{Host: "summary.test"}
	b := NewBinding(Executor{SSH: cfg})
	h := &HistoryIndex{endpoint: cfg, binding: b}
	for i := range 80 {
		h.ids = append(h.ids, fmt.Sprintf("%040x", i+1))
	}
	const start = 46
	var prev []Commit
	for _, i := range []int{start, start + 3, start + 7} {
		prev = append(prev, Commit{OID: h.ids[i], SummaryOnly: true, originalSummary: true, Message: "cached"})
	}
	b.runner = fakeGitRunner{run: noSummaryReplacements, stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
		in, err := io.ReadAll(q.Input)
		if err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		var expected []string
		for _, i := range []int{start + 1, start + 2, start + 4, start + 5, start + 6} {
			expected = append(expected, h.ids[i])
			fmt.Fprintf(&out, "%s\x00%s %s\x00A\x001\x00read\x00", h.ids[i], h.ids[i+2], h.ids[i+1])
		}
		if !slices.Equal(strings.Fields(string(in)), expected) {
			t.Fatalf("unexpected missing IDs %s", in)
		}
		return gitResult{Err: parse(strings.NewReader(out.String()))}
	}}
	rows, err := h.ReadSummaries(WithBinding(t.Context(), b), start, 8, prev)
	if err != nil || len(rows) != 8 {
		t.Fatal(err)
	}
	for i, c := range rows {
		if c.OID != h.ids[start+i] {
			t.Fatal(i, "wrong slot")
		}
		if i == 0 || i == 3 || i == 7 {
			if c.Message != "cached" {
				t.Fatal("lost cached record", i)
			}
		} else if c.Message != "read" || !slices.Equal(c.Parents, []string{h.ids[start+i+2], h.ids[start+i+1]}) {
			t.Fatal(i, c)
		}
	}
}

func BenchmarkSummaryParentStream(b *testing.B) {
	const count = 40_000
	var raw strings.Builder
	for i := range count {
		fmt.Fprintf(&raw, "%016x%024x\x00", uint64(i)*0x9e3779b97f4a7c15, i+1)
	}
	ids, err := parseHistoryIDs(strings.NewReader(raw.String()))
	if err != nil {
		b.Fatal(err)
	}
	positions := summarySlots{count: count}
	for _, kind := range []string{"linear", "interleaved", "distant"} {
		raw.Reset()
		for i, id := range ids {
			next := i + 1
			if kind == "interleaved" && i%3 == 0 {
				next += 2
			}
			if kind == "distant" {
				next += 99
			}
			parent := ""
			if next < count {
				parent = ids[next]
			}
			if kind == "interleaved" && i%17 == 0 && i+9 < count {
				parent += " " + ids[i+9]
			}
			fmt.Fprintf(&raw, "%s\x00%s\x00A\x001700000000\x00title\x00", id, parent)
		}
		s := raw.String()
		b.Run(kind, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				seen := 0
				err := scanSummaries(strings.NewReader(s), ids, positions, func(i int, c Commit) error {
					if i != seen || c.OID != ids[i] {
						b.Fatal("invalid order", i)
					}
					seen++
					return nil
				})
				if err != nil || seen != count {
					b.Fatal(err, seen)
				}
			}
		})
	}
}
