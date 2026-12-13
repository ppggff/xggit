package gitread

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

func displayRecord(i, width int) string {
	id := fmt.Sprintf("%0*x", width, i+1)
	parents := fmt.Sprintf("%0*x", width, i+2)
	switch i % 17 {
	case 0:
		parents = ""
	case 1:
		parents += " " + fmt.Sprintf("%0*x", width, i+3)
	case 2:
		parents += " " + parents + " " + parents
	}
	return strings.Join([]string{id, parents, "name", "mail", "157", "committer", "159", "other", "full\n\nbody\n", fmt.Sprintf("标题-%d", i), ""}, "\x00")
}
func TestDisplayBranchStreamBoundaries(t *testing.T) {
	for _, width := range []int{40, 64} {
		var data strings.Builder
		const count = 1027
		for i := range count {
			data.WriteString(displayRecord(i, width))
		}
		for _, minimum := range []int{1, 2, 511, 512, 513, 514, 1024, 1025, count, count + 1} {
			raw := []byte(data.String())
			r := io.Reader(bytes.NewReader(raw))
			if minimum == 513 {
				r = iotest.OneByteReader(r)
			}
			got, err := parseBranchStream(r, minimum)
			clear(raw)
			if err != nil || len(got) != count {
				t.Fatal(width, minimum, len(got), err)
			}
			summary := count >= minimum
			for i, c := range got {
				parts := strings.Split(displayRecord(i, width), "\x00")
				want := Commit{OID: parts[0], Parents: strings.Fields(parts[1]), Author: "name", Time: 157, SummaryOnly: summary, Message: parts[9]}
				if !summary {
					want.Message = "full\n\nbody"
					want = want.WithIdentity(CommitIdentity{Email: "mail", Committer: "committer", CommitTime: 159, CommitterEmail: "other"})
				}
				if !reflect.DeepEqual(c, want) {
					t.Fatalf("width=%d minimum=%d row=%d got %+v want %+v", width, minimum, i, c, want)
				}
			}
			got[2].Parents[0] = "changed"
			if got[3].OID == "changed" || got[2].Parents[1] == "changed" {
				t.Fatal("parents not independent")
			}
		}
	}
}
func TestDisplayBranchStreamRejectsMalformedInput(t *testing.T) {
	valid := displayRecord(1, 40)
	for _, bad := range []string{
		valid[:len(valid)-1], strings.TrimSuffix(valid, "标题-1\x00"),
		strings.Replace(valid, strings.Repeat("0", 39)+"2", "bad", 1),
		strings.Replace(valid, strings.Repeat("0", 39)+"3", "bad", 1),
	} {
		if rows, err := parseBranchStream(strings.NewReader(valid+bad), 2); err == nil || rows != nil {
			t.Fatal("accepted partial data", err)
		}
	}
	// A body still counts against the full-record cap after crossing the threshold.
	raw := strings.NewReader(valid + strings.Replace(valid, "full\n\nbody", strings.Repeat("z", MaxOutput), 1))
	if rows, err := parseBranchStream(raw, 1); !errors.Is(err, ErrLimit) || rows != nil {
		t.Fatal("dropped oversized body without error", err)
	}
}

func TestDisplayBranchHistoryMatchesGitAndCompletesDetails(t *testing.T) {
	dir, git := fixture(t)
	git("commit", "--allow-empty", "-m", "root", "-m", "first body")
	git("commit", "--allow-empty", "-m", "主题\ncontinued", "-m", "body only text")
	git("commit", "--allow-empty", "--allow-empty-message", "-m", "")
	ctx := t.Context()
	r, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	q := Query{Tips: []string{r.Head}, Order: "date"}
	full, _, err := r.FullBranchHistory(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	small, _, err := r.BranchHistoryForDisplay(ctx, q, len(full)+1)
	if err != nil || !EqualCommitWindows(small, full) {
		t.Fatal("missing small history details", err)
	}
	rows, index, err := r.BranchHistoryForDisplay(ctx, q, len(full))
	if err != nil || len(rows) != 3 || index.Len() != 3 {
		t.Fatal("expected summary window", err)
	}
	expected, err := index.ReadSummaries(ctx, 0, index.Len(), nil)
	if err != nil || !EqualCommitWindows(rows, expected) {
		t.Fatal("different Git subjects or provenance", err)
	}
	for i, row := range rows {
		hydrated, err := r.CompleteCommit(ctx, row)
		if err != nil || !row.SummaryOnly || !reflect.DeepEqual(hydrated, full[i]) || index.Position(row.OID) != i {
			t.Fatal("lost details", i, err)
		}
	}
	for _, bad := range []Query{{Text: "search"}, {Follow: true}, {Skip: 1}, {Path: "test.go"}} {
		if _, _, err := r.BranchHistoryForDisplay(ctx, bad, 1); err == nil {
			t.Fatal("accepted filtered traversal")
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := r.BranchHistoryForDisplay(canceled, q, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
