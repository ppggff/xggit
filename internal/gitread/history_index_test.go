package gitread

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func BenchmarkFullHistoryStream(b *testing.B) {
	const count = 10000
	var raw strings.Builder
	for i := range count {
		person := i % 100
		fmt.Fprintf(&raw, "%040x\x00%040x\x00", i+1, i+2)
		fmt.Fprintf(&raw, "Author %d\x00a%d@example.test\x00%d\x00", person, person, 1700000000)
		fmt.Fprintf(&raw, "Committer %d\x00%d\x00c%d@example.test\x00title\n\nbody\n\x00", person, 1700000001, person)
	}
	data := raw.String()
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		cs, err := parseHistoryStream(strings.NewReader(data))
		if err != nil || len(cs) != count {
			b.Fatal(len(cs), err)
		}
	}
}

func TestEqualCommitWindowsChecksEveryField(t *testing.T) {
	window := func() []Commit {
		return []Commit{{OID: "tip", Parents: []string{"base"}}, {OID: "base"}}
	}
	a, b := window(), window()
	if !EqualCommitWindows(a, b) || EqualCommitWindows(a, b[:1]) || EqualCommitWindows(a, []Commit{b[1], b[0]}) {
		t.Fatal("window length or order")
	}
	b[0].Parents[0] = "different"
	if EqualCommitWindows(a, b) {
		t.Fatal("ignored parent identity")
	}
	// Keep the comparison exhaustive as the Git record evolves.
	typ := reflect.TypeFor[Commit]()
	for i := range typ.NumField() {
		b = window()
		field := typ.Field(i)
		v := reflect.ValueOf(&b[1]).Elem().Field(i)
		switch {
		case field.Name == "originalSummary":
			b[1].originalSummary = true
		case field.Name == "commitTime":
			b[1] = b[1].WithIdentity(CommitIdentity{CommitTime: 1})
		case field.Name == "identity":
			identity := reflect.TypeFor[CommitIdentity]()
			for k := range identity.NumField() {
				var extra CommitIdentity
				f := reflect.ValueOf(&extra).Elem().Field(k)
				switch f.Kind() {
				case reflect.String:
					f.SetString("changed")
				case reflect.Int64:
					f.SetInt(1)
				default:
					t.Fatal("uncovered identity field", identity.Field(k).Name)
				}
				b[1] = b[1].WithIdentity(extra)
				if EqualCommitWindows(a, b) {
					t.Fatal("ignored change to", identity.Field(k).Name)
				}
				other := window()
				other[1] = other[1].WithIdentity(extra)
				if !EqualCommitWindows(other, b) {
					t.Fatal("compared identity addresses instead of values")
				}
			}
			continue
		case field.Name == "Parents":
			b[1].Parents = []string{}
		case v.Kind() == reflect.Bool:
			v.SetBool(true)
		case v.Kind() == reflect.Int64:
			v.SetInt(1)
		case v.Kind() == reflect.String:
			v.SetString("changed")
		default:
			t.Fatal("uncovered field", field.Name)
		}
		if EqualCommitWindows(a, b) {
			t.Fatal("ignored change to", field.Name)
		}
	}
}

func TestIndexedHistoryMatchesFilteredTraversalAndPaging(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "old.txt", "one\n")
	g("add", ".")
	g("commit", "-m", "root")
	g("checkout", "-b", "side")
	write(t, d, "side.txt", "side\n")
	g("add", ".")
	g("commit", "-m", "side subject\n\nfull body")
	side := g("rev-parse", "HEAD")
	g("checkout", "main")
	g("mv", "old.txt", "new.txt")
	g("commit", "-m", "rename")
	write(t, d, "new.txt", "two\n")
	g("add", ".")
	g("commit", "-m", "main subject")
	g("merge", "--no-ff", "side", "-m", "merge")
	ctx := context.Background()
	r, e := Open(ctx, d)
	if e != nil {
		t.Fatal(e)
	}
	before := map[string][]byte{}
	for _, name := range []string{"HEAD", "index", "config"} {
		before[name], _ = os.ReadFile(filepath.Join(d, ".git", name))
	}
	for _, q := range []Query{
		{Tips: []string{r.Head}, Order: "date"},
		{Tips: []string{r.Head, side}, Order: "topo"},
		{Tips: []string{r.Head}, Path: "new.txt"},
		{Tips: []string{r.Head}, Path: "new.txt", Follow: true},
		{Tips: []string{r.Head}, Text: "side"},
		{Tips: []string{r.Head}, Text: "Test", Kind: "作者"},
		{Tips: []string{r.Head}, Text: "two", Kind: "代码变更"},
		{Tips: []string{r.Head}, Since: "2000-01-01", Until: "2100-01-01"},
	} {
		q.Limit = 1000
		expected, e := r.History(ctx, q)
		if e != nil {
			t.Fatal(q, e)
		}
		index, e := r.HistoryIndex(ctx, q)
		if e != nil {
			t.Fatal(q, e)
		}
		var actual []Commit
		for skip := 0; ; skip += 2 {
			page, more, e := index.Read(ctx, skip, 2)
			if e != nil {
				t.Fatal(q, e)
			}
			actual = append(actual, page...)
			if !more {
				break
			}
		}
		if !reflect.DeepEqual(actual, expected) {
			t.Fatalf("query %+v: indexed %+v != original %+v", q, actual, expected)
		}
		all, more, e := index.Read(ctx, 0, 0)
		if e != nil || more || !reflect.DeepEqual(all, expected) {
			t.Fatal("all order/filter changed", q, e)
		}
	}
	for name, data := range before {
		after, _ := os.ReadFile(filepath.Join(d, ".git", name))
		if !bytes.Equal(data, after) {
			t.Fatal("read changed repository", name)
		}
	}
}

func TestHistoryIndexReusesTraversalAndPinsObjects(t *testing.T) {
	d, g := fixture(t)
	for i := 0; i < 5; i++ {
		g("commit", "--allow-empty", "-m", "original")
	}
	ctx := context.Background()
	r, e := Open(ctx, d)
	if e != nil {
		t.Fatal(e)
	}
	q := Query{Tips: []string{r.Head}, Limit: 2}
	index, e := r.HistoryIndex(ctx, q)
	if e != nil {
		t.Fatal(e)
	}
	// Observe the actual page command; it must not traverse or --skip.
	realGit, e := exec.LookPath("git")
	if e != nil {
		t.Fatal(e)
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "calls")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" >> \"$XGGIT_TEST_ARGS\"\nexec \"$XGGIT_TEST_REAL_GIT\" \"$@\"\n"
	if e = os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("XGGIT_TEST_REAL_GIT", realGit)
	t.Setenv("XGGIT_TEST_ARGS", log)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	first, _, e := index.Read(ctx, 0, 2)
	if e != nil {
		t.Fatal(e)
	}
	second, _, e := index.Read(ctx, 2, 2)
	if e != nil {
		t.Fatal(e)
	}
	calls, _ := os.ReadFile(log)
	if strings.Count(string(calls), "--no-walk=unsorted") != 2 || strings.Contains(string(calls), "--skip") || strings.Contains(string(calls), "--date-order") {
		t.Fatalf("page retraversed history: %s", calls)
	}
	if first[1].OID == second[0].OID {
		t.Fatal("overlap")
	}
	// A new ref tip does not alter this index's membership or page boundaries.
	g("commit", "--allow-empty", "-m", "new head")
	rest, more, e := index.Read(ctx, 4, 2)
	if e != nil || more || len(rest) != 1 || index.Len() != 5 {
		t.Fatal(len(rest), more, e)
	}
	q.Skip = 10
	q.Limit = 500
	if !index.Matches(r, q) {
		t.Fatal("page sizes invalidated snapshot")
	}
	q.Text = "new head"
	if index.Matches(r, q) {
		t.Fatal("filter change reused index")
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, e = index.Read(ctx, 0, 2); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}

func TestHistoryStreamBoundsTruncationAndLargeTotal(t *testing.T) {
	co := strings.Repeat("a", 40) + "\x00\x00Author\x00a@example.test\x001\x00Committer\x002\x00c@example.test\x00" + strings.Repeat("body", 20000) + "\x00"
	// Total can exceed the old whole-command cap while each record is bounded.
	data := strings.Repeat(co, 420)
	cs, e := parseHistoryStream(strings.NewReader(data))
	if e != nil || len(cs) != 420 {
		t.Fatal(len(cs), e)
	}
	if _, e = parseHistoryStream(strings.NewReader(co[:len(co)-1])); !errors.Is(e, io.ErrUnexpectedEOF) {
		t.Fatal("truncation accepted", e)
	}
	if _, e = parseHistoryStream(strings.NewReader(strings.Repeat("x", MaxOutput+1) + "\x00")); !errors.Is(e, ErrLimit) {
		t.Fatal("oversize accepted", e)
	}
}

func TestHistoryIDsAreNotLimitedByWholeIndexOutput(t *testing.T) {
	id := strings.Repeat("a", 40)
	n := MaxOutput/41 + 1
	ids, e := parseHistoryIDs(strings.NewReader(strings.Repeat(id+"\x00", n)))
	if e != nil || len(ids) != n {
		t.Fatal("whole-index cap regressed first-page availability", len(ids), e)
	}
}

func TestHistoryActiveCancellationReapsProcess(t *testing.T) {
	bin := t.TempDir()
	started := filepath.Join(bin, "started")
	sleep, e := exec.LookPath("sleep")
	if e != nil {
		t.Fatal(e)
	}
	// exec replaces the script process so cancellation cannot leave a child.
	script := "#!/bin/sh\n: > \"$XGGIT_TEST_STARTED\"\nexec \"$XGGIT_TEST_SLEEP\" 30\n"
	if e = os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XGGIT_TEST_STARTED", started)
	t.Setenv("XGGIT_TEST_SLEEP", sleep)
	ctx, deadline := context.WithTimeout(context.Background(), 3*time.Second)
	defer deadline()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		for {
			if _, err := os.Stat(started); err == nil {
				cancel()
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Millisecond):
			}
		}
	}()
	index := &HistoryIndex{path: bin, ids: []string{strings.Repeat("a", 40)}}
	start := time.Now()
	_, _, e = index.Read(ctx, 0, 1)
	if !errors.Is(e, context.Canceled) || time.Since(start) > 2*time.Second {
		t.Fatal("active process not promptly cancelled/reaped", e, time.Since(start))
	}
}
