package gitread

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

func TestHistoryFieldsSharedPageAndStream(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("f", 64)
	multi := a + " \t" + b + " " + a
	fields := [][]string{
		{" " + a + "\t", multi, "A", "a@test", "-1", "C", "4294967296", "c@test", "\nheader\r\n\nbody\n\n"},
		{b, "", "乙", "", "bad", "", "", "b@test", ""},
		{a, b, "", "a@test", "9223372036854775808", "丙", "-9223372036854775809", "", "invalid\xff bytes\n"},
	}
	want := []Commit{
		Commit{OID: a, Parents: []string{a, b, a}, Author: "A", Time: -1, Message: "\nheader\r\n\nbody"}.WithIdentity(CommitIdentity{Email: "a@test", Committer: "C", CommitTime: 4294967296, CommitterEmail: "c@test"}),
		Commit{OID: b, Parents: []string{}, Author: "乙"}.WithIdentity(CommitIdentity{CommitterEmail: "b@test"}),
		Commit{OID: a, Parents: []string{b}, Time: math.MaxInt64, Message: "invalid\xff bytes"}.WithIdentity(CommitIdentity{Email: "a@test", Committer: "丙", CommitTime: math.MinInt64}),
	}
	var raw strings.Builder
	for _, parts := range fields {
		raw.WriteString(strings.Join(parts, "\x00"))
		raw.WriteByte(0)
	}
	for _, trim := range []bool{false, true} {
		buf := []byte(raw.String())
		if trim {
			buf = buf[:len(buf)-1]
		}
		got, err := parseCommits(buf)
		clear(buf)
		if err != nil || !EqualCommitWindows(got, want) {
			t.Fatal("page", trim, got, err)
		}
	}
	input := []byte(raw.String())
	got, err := parseHistoryStream(iotest.OneByteReader(bytes.NewReader(input)))
	clear(input)
	if err != nil || !EqualCommitWindows(got, want) {
		t.Fatal("stream", got, err)
	}
	if results, err := parseHistoryStream(strings.NewReader(strings.TrimSuffix(raw.String(), "\x00"))); !errors.Is(err, io.ErrUnexpectedEOF) || results != nil {
		t.Fatal("stream accepted missing separator", err)
	}
}

func TestFullHistoryBlocksRespectOrderAndStreamErrors(t *testing.T) {
	// Repeated leading bytes force collisions. Some parent IDs also cross
	// block boundaries, alternate hash widths, or point beyond this walk.
	id := func(i int) string {
		width := 40
		if i%4 == 3 {
			width = 64
		}
		return fmt.Sprintf("%0*x", width, i+1)
	}
	for _, n := range []int{0, 1, 511, 512, 513, 1024, 1025, 4113} {
		var input strings.Builder
		for i := range n {
			parents := id(i + 1)
			if i%7 == 0 {
				parents = id(i+2) + " " + id(i+1)
			}
			if i%9 == 0 {
				parents = ""
			}
			fmt.Fprintf(&input, "%s\x00%s\x00A%d\x00a@test\x00%d\x00C\x00%d\x00c@test\x00title %d\n\x00", id(i), parents, i%3, i, i+1234, i)
		}
		data := []byte(input.String())
		want, err := parseCommits(data)
		if err != nil {
			t.Fatal(n, err)
		}
		got, err := parseHistoryStream(iotest.HalfReader(bytes.NewReader(data)))
		clear(data)
		if err != nil || !EqualCommitWindows(got, want) || len(got) != n || n > 512 && cap(got) != n {
			t.Fatal("blocked read", n, len(got), cap(got), err)
		}
		for i, c := range got {
			if c.OID != id(i) || c.Time != int64(i) || c.Identity().CommitTime != int64(i+1234) {
				t.Fatal("reused an unequal ID or metadata", i)
			}
		}
		if n > 512 {
			failure := errors.New("broken pipe")
			bad := io.MultiReader(strings.NewReader(input.String()), iotest.ErrReader(failure))
			if rows, err := parseHistoryStream(bad); !errors.Is(err, failure) || rows != nil {
				t.Fatal("partial block escaped", n, err)
			}
		}
	}
}

func TestFullHistoryParentCandidatesRequireExactID(t *testing.T) {
	id := func(c string) string { return "ff" + strings.Repeat(c, 38) }
	a, b, c := id("a"), id("b"), id("c")
	var data strings.Builder
	for i, oid := range []string{a, b, c} {
		parents := []string{c + " " + a, c, strings.Repeat(" ", 4096) + a}[i]
		fmt.Fprintf(&data, "%s\x00%s\x00A\x00e\x001\x00C\x002\x00f\x00x\x00", oid, parents)
	}
	rows, err := parseHistoryStream(strings.NewReader(data.String()))
	if err != nil || len(rows) != 3 || rows[1].OID != b || rows[2].OID != c || !slices.Equal(rows[0].Parents, []string{c, a}) || !slices.Equal(rows[2].Parents, []string{a}) {
		t.Fatal("bad parent lookup", err)
	}
	rows[1].Parents[0] = "changed"
	if rows[2].OID != c || rows[0].Parents[0] != c {
		t.Fatal("writable parent array alias")
	}
}

func TestHistoryFieldsPreserveShapeAndErrorPriority(t *testing.T) {
	id := strings.Repeat("c", 40)
	line := strings.Join([]string{id, "", "author", "email", "1", "committer", "2", "c@test", "message", ""}, "\x00")
	if got, err := parseCommits(nil); err != nil || got != nil {
		t.Fatal(got, err)
	}
	for _, tc := range []struct{ data, want string }{
		{"\x00", "提交数据格式错误"},
		{line + "unfinished", "提交数据格式错误"},
		{strings.ToUpper(line), "提交 ID 格式错误"},
		{strings.ToUpper(line) + "unfinished", "提交数据格式错误"},
	} {
		if rows, err := parseCommits([]byte(tc.data)); err == nil || err.Error() != tc.want || rows != nil {
			t.Fatal("error changed", err, rows)
		}
	}
	many, err := parseCommits([]byte(strings.Repeat(line, 1001)))
	if err != nil || len(many) != 1001 || !slices.Equal(many[0].Parents, []string{}) {
		t.Fatal(len(many), err)
	}
}

func BenchmarkHistoryPageRecords(b *testing.B) {
	for _, n := range []int{1, 200, 1000} {
		var raw strings.Builder
		for i := range n {
			fmt.Fprintf(&raw, "%040x\x00%040x\x00A%d\x00a%d@example.test\x001700000000\x00C%d\x001700000001\x00c%d@example.test\x00title\n\ndetails\n\x00", i+1, i+2, i%40, i%40, i%40, i%40)
		}
		data := []byte(raw.String())
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				rows, err := parseCommits(data)
				if err != nil || len(rows) != n || rows[0].Message != "title\n\ndetails" {
					b.Fatal(len(rows), err)
				}
			}
		})
	}
}
