package gitread

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func noSummaryReplacements(_ context.Context, q gitQuery) gitResult {
	if q.Operation != "for-each-ref" || !slices.Contains(q.Args, "refs/replace/") {
		return gitResult{Err: errors.New("unexpected summary probe")}
	}
	return gitResult{}
}

func TestSummarySubjectMatchesFirstParagraph(t *testing.T) {
	for raw, want := range map[string]string{
		"first\nsecond\n\nbody":                  "first second",
		"\n\r\n  first  \r\n  second\t\n \nbody": "  first   second",
		"one line\n":                             "one line",
		"\n \n":                                  "",
	} {
		c := Commit{Message: raw}
		if got := c.Subject(); got != want || c.Message != raw {
			t.Errorf("subject of %q = %q, want %q", raw, got, want)
		}
	}
}

// A prefix can outlive a canceled continuation. It must be complete for
// display, but must never stand in for validated records or cached bodies.
func TestPreviewSummariesAreNeverReused(t *testing.T) {
	dir, git := fixture(t)
	git("commit", "--allow-empty", "-qm", "base")
	git("commit", "--allow-empty", "-qm", "tip", "-m", "body")
	ctx := t.Context()
	repo, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	index, err := repo.HistoryIndex(ctx, Query{Tips: []string{repo.Head}})
	if err != nil {
		t.Fatal(err)
	}
	last := uint64(0)
	for _, e := range Diagnostics() {
		last = max(last, e.ID)
	}
	rows, err := index.ReadPreviewSummaries(ctx, 0, 1)
	if err != nil || len(rows) != 1 || rows[0].originalSummary || !rows[0].SummaryOnly || rows[0].OID != repo.Head || rows[0].Message != "tip" {
		t.Fatal("unexpected preview", rows, err)
	}
	var ops []string
	for _, e := range Diagnostics() {
		if e.ID > last && e.Repository == DiagnosticRepository(index.path) {
			ops = append(ops, e.Operation)
		}
	}
	if !slices.Equal(ops, []string{"log"}) {
		t.Fatal("extra preview probes", ops)
	}
	full, err := repo.CompleteCommit(ctx, rows[0])
	if err != nil || full.Message != "tip\n\nbody" || full.SummaryOnly {
		t.Fatal(full, err)
	}
	rows[0].Message = "changed"
	final, err := index.ReadSummaries(ctx, 0, index.Len(), rows)
	if err != nil || len(final) != 2 || final[0].Message != "tip" || !final[0].originalSummary {
		t.Fatal("preview replaced validated record", final, err)
	}
}

func TestSummaryReuseRequiresTwoCleanProbes(t *testing.T) {
	cfg := SSHConfig{Host: "history.test"}
	b := NewBinding(Executor{SSH: cfg})
	ctx := WithBinding(t.Context(), b)
	id := strings.Repeat("a", 40)
	index := &HistoryIndex{binding: b, endpoint: cfg, path: "/repo", ids: []string{id}}
	repo := &Repo{binding: b, Endpoint: cfg, Path: index.path, details: &commitDetails{}}
	var probe gitResult
	var message string
	b.runner = fakeGitRunner{
		run: func(context.Context, gitQuery) gitResult { return probe },
		stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
			fields := []string{id, "", "Author", "1700000000"}
			if slices.Contains(q.Args, "--format="+historyRecordFormat) {
				fields = []string{id, "", "Author", "a@example.test", "1700000000", "C", "1700000001", "c@example.test"}
			}
			return gitResult{Err: parse(strings.NewReader(strings.Join(append(fields, message, ""), "\x00")))}
		},
	}
	var previous []Commit
	for _, step := range []struct {
		probe gitResult
		text  string
	}{
		{gitResult{}, "original"},
		{gitResult{Output: []byte(id + "\n")}, "redirected"},
		{gitResult{}, "original"},
		{gitResult{Err: io.ErrUnexpectedEOF}, "unknown"},
		{gitResult{}, "original"},
	} {
		probe, message = step.probe, step.text
		rows, err := index.ReadSummaries(ctx, 0, 1, previous)
		if err != nil || len(rows) != 1 || rows[0].Message != message {
			t.Fatal("stale summary", rows, err)
		}
		full, err := repo.CompleteCommit(ctx, rows[0])
		if err != nil || full.Message != message {
			t.Fatal("stale detail", full, err)
		}
		previous = rows
	}
}

func TestSummaryStartupVerificationRequiresSameExecutable(t *testing.T) {
	dir, git := fixture(t)
	git("commit", "--allow-empty", "-qm", "base")
	ctx := WithBinding(t.Context(), NewBinding(Executor{}))
	r, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	h, err := r.HistoryIndex(ctx, Query{Tips: []string{r.Head}})
	if err != nil {
		t.Fatal(err)
	}
	verified, err := ProbeExecutable(ctx, "")
	if err != nil || !h.CanReuseSummaries(r, NewBinding(verified)) {
		t.Fatal("same executable rejected", err)
	}
	if h.Binding().Executor() != (Executor{}) || h.WithLocalBinding(WithExecutor(ctx, verified), r) != nil {
		t.Fatal("summary eligibility changed the admitted index or execution binding")
	}
	for _, edit := range []func(*Executor){
		func(e *Executor) { e.Executable = e.Path },
		func(e *Executor) { e.Path += ".other" },
		func(e *Executor) { e.Version += "-changed" },
		func(e *Executor) { e.SSH.Host = "elsewhere" },
	} {
		other := verified
		edit(&other)
		if h.CanReuseSummaries(r, NewBinding(other)) {
			t.Fatal("different Git executor reused startup summaries", other)
		}
	}
	fresh, err := Open(WithExecutor(ctx, verified), dir)
	if err != nil || !h.CanReuseSummaries(fresh, NewBinding(verified)) {
		t.Fatal("metadata refresh discarded the original executable probe", err)
	}
	unprobed := r.newHistoryIndex(WithBinding(ctx, NewBinding(Executor{})), Query{})
	if unprobed.CanReuseSummaries(fresh, NewBinding(verified)) {
		t.Fatal("borrowed a probe from a different binding")
	}
	other := *fresh
	other.Capabilities.localProbePath += ".other"
	if h.CanReuseSummaries(&other, NewBinding(verified)) {
		t.Fatal("refreshed repo reports another executable")
	}
	other = *fresh
	other.Common += "/other"
	if h.CanReuseSummaries(&other, NewBinding(verified)) {
		t.Fatal("different repository reused summaries")
	}
	other = *r
	other.Path += "/other"
	if h.CanReuseSummaries(&other, h.Binding()) {
		t.Fatal("different worktree reused summaries")
	}
}

func TestLocalSummaryReuseTracksParentsAndEncoding(t *testing.T) {
	dir, git := fixture(t)
	git("commit", "--allow-empty", "-qm", "base")
	parent := git("rev-parse", "HEAD")
	git("commit", "--allow-empty", "-qm", "café")
	ctx := t.Context()
	r, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	var previous []Commit
	read := func(wantParents []string, subject string, reusable bool) {
		t.Helper()
		index, err := r.HistoryIndex(ctx, Query{Tips: []string{r.Head}})
		if err != nil {
			t.Fatal(err)
		}
		rows, err := index.ReadSummaries(ctx, 0, 1, previous)
		if err != nil || len(rows) != 1 || !slices.Equal(rows[0].Parents, wantParents) || rows[0].Message != subject || rows[0].originalSummary != reusable {
			t.Fatalf("unexpected summary or provenance: %+v, %v", rows, err)
		}
		display, _, err := r.BranchHistoryForDisplay(ctx, Query{Tips: []string{r.Head}}, 1)
		if err != nil || len(display) == 0 || !EqualCommitWindows(rows, display[:1]) {
			t.Fatalf("single walk lost local provenance or Git subject: %+v, %v", display, err)
		}
		previous = rows
	}
	parents := []string{parent}
	read(parents, "café", true)
	git("config", "i18n.logOutputEncoding", "ISO-8859-1")
	read(parents, "caf\xe9", false)
	git("config", "--unset", "i18n.logOutputEncoding")
	read(parents, "café", true)
	grafts := filepath.Join(r.Common, "info", "grafts")
	if err := os.MkdirAll(filepath.Dir(grafts), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(grafts, []byte(r.Head+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	read(nil, "café", false)
	if err := os.Remove(grafts); err != nil {
		t.Fatal(err)
	}
	read(parents, "café", true)
	git("replace", r.Head, parent)
	read(nil, "base", false)
	git("replace", "-d", r.Head)
	read(parents, "café", true)
}

func TestPublishedSummariesCheckOrderSourceAndReplacement(t *testing.T) {
	dir, git := fixture(t)
	for _, subject := range []string{"base", "middle", "tip"} {
		git("commit", "--allow-empty", "-qm", subject)
	}
	ctx := t.Context()
	r, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	h, err := r.HistoryIndex(ctx, Query{Tips: []string{r.Head}})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := h.ReadSummaries(ctx, 0, 3, nil)
	if err != nil || !h.matchesSummaries(rows) {
		t.Fatal("expected reusable records", err)
	}
	for _, change := range []func([]Commit){
		func(p []Commit) { p[1].originalSummary = false; p[1].Message = "restored" },
		func(p []Commit) { p[1].SummaryOnly = false; p[1].Message = "body" },
		func(p []Commit) { p[1].Shallow = true },
		func(p []Commit) { p[1], p[2] = p[2], p[1] },
	} {
		previous := slices.Clone(rows)
		change(previous)
		got, index, err := h.PublishedSummaries(ctx, previous, nil)
		if err != nil || !EqualCommitWindows(got, rows) || &got[0] == &previous[0] || index == h || &index.ids[0] == &h.ids[0] {
			t.Fatal("shared an incompatible window or changed the first index", err)
		}
	}
	partial := []Commit{rows[2], rows[0]}
	got, _, err := h.PublishedSummaries(ctx, partial, nil)
	if err != nil || !EqualCommitWindows(got, rows) || &got[0].Parents[0] != &rows[0].Parents[0] {
		t.Fatal("partial overlap lost Git order or immutable parent list", err)
	}
	if h.matchesSummaries(append(slices.Clone(rows), Commit{})[:3]) {
		t.Fatal("kept a larger backing array")
	}
	git("replace", r.Head, rows[2].OID)
	replaced, _, err := h.PublishedSummaries(ctx, rows, nil)
	if err != nil || len(replaced) != 3 || replaced[0].Message != "base" || len(replaced[0].Parents) != 0 || replaced[0].originalSummary {
		t.Fatal("ignored replacement with the same traversal IDs", err)
	}
	git("replace", "-d", r.Head)
	got, _, err = h.PublishedSummaries(ctx, replaced, nil)
	if err != nil || !EqualCommitWindows(got, rows) {
		t.Fatal("replacement survived removal", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if got, index, err := h.PublishedSummaries(cancelled, rows, nil); !errors.Is(err, context.Canceled) || got != nil || index != nil {
		t.Fatal("canceled window published results", err)
	}
}

func TestSummaryCancellationBetweenBatchesDropsUnpublishedRows(t *testing.T) {
	cfg := SSHConfig{Host: "summary.test"}
	binding := NewBinding(Executor{SSH: cfg})
	ids := []string{strings.Repeat("a", 40), strings.Repeat("b", 40)}
	h := &HistoryIndex{ids: ids, endpoint: cfg, path: "/repo", binding: binding}
	ctx, cancel := context.WithCancel(WithBinding(t.Context(), binding))
	defer cancel()
	calls := 0
	binding.runner = fakeGitRunner{run: noSummaryReplacements, stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
		calls++
		if calls != 1 {
			t.Fatal("started another batch after cancellation")
		}
		err := parse(strings.NewReader(ids[0] + "\x00\x00A\x001700000000\x00title\x00"))
		cancel()
		return gitResult{Err: err}
	}}
	batch := 1
	if rows, err := h.readSummaries(ctx, 0, len(ids), nil, nil, &batch, summaryPreview); calls != 1 || rows != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("published partial summaries", rows, calls, err)
	}
}

func TestSummaryReadsRetryOnlyMissingObjectsAndRejectIncompleteStreams(t *testing.T) {
	cfg := SSHConfig{Host: "summary.test"}
	b := NewBinding(Executor{SSH: cfg})
	h := &HistoryIndex{binding: b, endpoint: cfg, path: "/repo"}
	for i := 0; i < 1200; i++ {
		h.ids = append(h.ids, fmt.Sprintf("%040x", i+1))
	}
	ctx := WithBinding(t.Context(), b)
	var calls []int
	fail := true
	b.runner = fakeGitRunner{run: noSummaryReplacements, stream: func(ctx context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
		raw, err := io.ReadAll(q.Input)
		if err != nil {
			t.Fatal(err)
		}
		ids := strings.Fields(string(raw))
		calls = append(calls, len(ids))
		if fail {
			fail = false
			// A remote read may time out after publishing a prefix to
			// the parser. The smaller retries must replace all of it.
			var prefix strings.Builder
			for _, id := range ids[:600] {
				fmt.Fprintf(&prefix, "%s\x00\x00A\x001700000000\x00stale\x00", id)
			}
			if err := parse(strings.NewReader(prefix.String())); err != nil {
				return gitResult{Err: err}
			}
			return gitResult{Err: context.DeadlineExceeded}
		}
		var response strings.Builder
		for _, id := range ids {
			fmt.Fprintf(&response, "%s\x00\x00A\x001700000000\x00title\x00", id)
		}
		return gitResult{Err: parse(strings.NewReader(response.String()))}
	}}
	rows, err := h.ReadSummaries(ctx, 0, h.Len(), nil)
	if err != nil || !slices.Equal(calls, []int{1000, 500, 700}) {
		t.Fatal(calls, err)
	}
	for i, c := range rows {
		if !c.SummaryOnly || c.OID != h.ids[i] || c.Message != "title" {
			t.Fatal(i)
		}
	}
	h.ids = append([]string{strings.Repeat("e", 40)}, h.ids[:1199]...)
	calls = nil
	next, err := h.ReadSummaries(ctx, 0, h.Len(), rows)
	if err != nil || !slices.Equal(calls, []int{1}) || next[1].OID != rows[0].OID || next[0].OID != h.ids[0] {
		t.Fatal(calls, err)
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if _, err = h.ReadSummaries(canceled, 0, h.Len(), next); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, out := range []string{"", h.ids[0] + "\x00\x00A\x001\x00truncated", h.ids[1] + "\x00\x00A\x001\x00wrong-order\x00", strings.Repeat(h.ids[0]+"\x00\x00A\x001\x00extra\x00", 2)} {
		b.runner = fakeGitRunner{run: noSummaryReplacements, stream: func(_ context.Context, _ gitQuery, parse func(io.Reader) error) gitResult {
			return gitResult{Err: parse(strings.NewReader(out))}
		}}
		if rows, err := h.ReadSummaries(ctx, 0, 1, nil); err == nil || rows != nil {
			t.Fatal("invalid stream returned partial rows")
		}
	}
}

func TestSummaryAuthorCachePreservesExactValues(t *testing.T) {
	var raw strings.Builder
	names := []string{"", "A", "A", "作者", strings.Repeat("a", 257), "作者", "A\xff"}
	for i := range 600 {
		names = append(names, fmt.Sprint(i))
	}
	names = append(names, "作者", "599")
	for i, name := range names {
		fmt.Fprintf(&raw, "%040x\x00\x00%s\x001\x00title\x00", i, name)
	}
	var got []string
	err := scanSummaries(strings.NewReader(raw.String()), nil, summarySlots{}, func(_ int, c Commit) error {
		got = append(got, c.Author)
		return nil
	})
	if err != nil || !slices.Equal(got, names) {
		t.Fatal("author changed while scanning repeated or uncached values", err)
	}
}

func TestSSHProgressiveSummariesCarryOnlySuccessfulBatchHints(t *testing.T) {
	cfg := SSHConfig{Host: "summary.test"}
	b := NewBinding(Executor{SSH: cfg})
	ctx := WithBinding(t.Context(), b)
	h := &HistoryIndex{endpoint: cfg, binding: b}
	for i := range 7000 {
		h.ids = append(h.ids, fmt.Sprintf("%040x", i+1))
	}
	var calls []int
	b.runner = fakeGitRunner{run: noSummaryReplacements, stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
		input, err := io.ReadAll(q.Input)
		if err != nil {
			t.Fatal(err)
		}
		ids := strings.Fields(string(input))
		calls = append(calls, len(ids))
		if len(calls) == 4 {
			return gitResult{Err: context.DeadlineExceeded}
		}
		var response strings.Builder
		for _, id := range ids {
			fmt.Fprintf(&response, "%s\x00\x00A\x001700000000\x00title\x00", id)
		}
		return gitResult{Err: parse(strings.NewReader(response.String()))}
	}}
	first, next, err := h.NextSummaries(ctx, 200, 1800)
	if err != nil || len(first) != 1800 || next.summaryBatch != 2000 || h.summaryBatch != 0 {
		t.Fatal("short tail trained the next window or mutated the original index", calls, err)
	}
	_, last, err := next.NextSummaries(ctx, 2000, 2000)
	if err != nil || next.summaryBatch != 2000 || last.summaryBatch != 4000 {
		t.Fatal("lost progressive batch", calls, err)
	}
	rows, _, err := last.NextSummaries(ctx, 4000, 3000)
	if err != nil || !slices.Equal(calls, []int{1000, 800, 2000, 3000, 1500, 1500}) || len(rows) != 3000 || rows[0].OID != h.ids[4000] {
		t.Fatal("retry changed the requested range", calls, err)
	}
	if _, err := last.ReadSummaries(ctx, 0, 1200, nil); err != nil || !slices.Equal(calls[6:], []int{1000, 200}) {
		t.Fatal("independent read inherited a batch hint", calls, err)
	}
}

func TestSSHIndexTimeoutFallsBackToPinnedPages(t *testing.T) {
	cfg := SSHConfig{Host: "summary.test"}
	b := NewBinding(Executor{SSH: cfg})
	r := &Repo{Endpoint: cfg, Path: "", binding: b}
	tip := strings.Repeat("a", 40)
	calls := 0
	b.runner = fakeGitRunner{stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
		calls++
		if !slices.Contains(q.Args, tip) {
			t.Fatal("lost pinned tip")
		}
		switch calls {
		case 1, 2:
			return gitResult{Err: context.DeadlineExceeded}
		case 3:
			if !slices.Contains(q.Args, "--max-count=5000") || !slices.Contains(q.Args, "--skip=0") {
				t.Fatal(q.Args)
			}
			var out strings.Builder
			for i := 1; i <= 5000; i++ {
				fmt.Fprintf(&out, "%040x\x00", i)
			}
			return gitResult{Err: parse(strings.NewReader(out.String()))}
		case 4:
			if !slices.Contains(q.Args, "--skip=5000") {
				t.Fatal(q.Args)
			}
			return gitResult{Err: parse(strings.NewReader(tip + "\x00"))}
		default:
			t.Fatal("unexpected extra call")
		}
		return gitResult{}
	}}
	h, err := r.HistoryIndex(WithBinding(t.Context(), b), Query{Tips: []string{tip}})
	if err != nil || calls != 4 || h.Len() != 5001 || h.ids[5000] != tip {
		t.Fatal(err, calls)
	}
}

func TestSummaryCachesOnlyCompleteDetachedDetails(t *testing.T) {
	cfg := SSHConfig{Host: "summary.test"}
	b := NewBinding(Executor{SSH: cfg})
	ctx := WithBinding(t.Context(), b)
	r := &Repo{Endpoint: cfg, binding: b, details: &commitDetails{}}
	id, parent := strings.Repeat("a", 40), strings.Repeat("b", 40)
	row := Commit{SummaryOnly: true, originalSummary: true, OID: id, Message: "title"}
	calls := 0
	b.runner = fakeGitRunner{run: noSummaryReplacements, stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
		calls++
		if calls == 1 {
			return gitResult{Err: io.ErrUnexpectedEOF}
		}
		response := strings.Join([]string{id, parent, "A", "a@example.test", "1700000000", "C", "1700000001", "c@example.test", "title\n\nbody\n", ""}, "\x00")
		return gitResult{Err: parse(strings.NewReader(response))}
	}}
	if _, err := r.CompleteCommit(ctx, row); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	full, err := r.CompleteCommit(ctx, row)
	if err != nil || full.SummaryOnly || len(full.Parents) != 1 {
		t.Fatal(err, full)
	}
	full.Parents[0] = "changed"
	hit, err := r.CompleteCommit(ctx, row)
	if err != nil || calls != 2 || hit.Parents[0] != parent || !strings.Contains(hit.Message, "body") {
		t.Fatal(err, calls, hit)
	}
}

func TestSummaryPrefixRejectsDifferentOrder(t *testing.T) {
	cfg := SSHConfig{Host: "summary.test"}
	b := NewBinding(Executor{SSH: cfg})
	ctx := WithBinding(t.Context(), b)
	repo := &Repo{Endpoint: cfg, binding: b}
	id, other := strings.Repeat("a", 40), strings.Repeat("b", 40)
	q := Query{Tips: []string{id}, Limit: 1}
	b.runner = fakeGitRunner{run: noSummaryReplacements, stream: func(_ context.Context, query gitQuery, parse func(io.Reader) error) gitResult {
		if slices.Contains(query.Args, "--max-count=2") {
			return gitResult{Err: parse(strings.NewReader(id + "\x00\x00A\x001\x00one\x00" + other + "\x00\x00A\x001\x00two\x00"))}
		}
		return gitResult{Err: parse(strings.NewReader(other + "\x00" + id + "\x00"))}
	}}
	rows, prefix, err := repo.FirstSummaries(ctx, q)
	if err != nil || prefix.TotalKnown() || len(rows) != 1 || rows[0].OID != id {
		t.Fatal(err, rows)
	}
	for _, spare := range rows[len(rows):cap(rows)] {
		if spare.OID != "" || spare.Message != "" {
			t.Fatal("prefix retained lookahead payload")
		}
	}
	if _, err = prefix.Resolve(ctx, repo, q); err == nil {
		t.Fatal("mismatched prefix accepted")
	}
	b.runner = fakeGitRunner{run: noSummaryReplacements, stream: func(_ context.Context, _ gitQuery, parse func(io.Reader) error) gitResult {
		return gitResult{Err: parse(strings.NewReader(strings.Repeat(id+"\x00\x00A\x001\x00title\x00", 3)))}
	}}
	if rows, _, err := repo.FirstSummaries(ctx, q); err == nil || rows != nil {
		t.Fatal("accepted more than one lookahead row")
	}
}
