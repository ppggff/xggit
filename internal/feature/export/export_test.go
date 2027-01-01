package export

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/gitread"
)

type fakeHost struct {
	featuretest.Host
	c        Engine
	source   Source
	choosing bool
	asked    string // the name in the dialog
	answer   string // where to save
	refuses  error
	bound    []string
	unbound  error
	retried  int
	told     string
}

func (h *fakeHost) Exports() *Engine { return &h.c }
func (h *fakeHost) Choosing() bool   { return h.choosing }
func (h *fakeHost) Source() Source   { return h.source }
func (h *fakeHost) Retry()           { h.retried++ }
func (h *fakeHost) Tell(path string) { h.told = path }
func (h *fakeHost) Bind(location string) (*gitread.Binding, error) {
	h.bound = append(h.bound, location)
	return nil, h.unbound
}
func (h *fakeHost) Ask(name string) func() (string, error) {
	h.asked = name
	return func() (string, error) { return h.answer, h.refuses }
}

func page(change func(*Source)) Source {
	s := Source{Window: true, Owner: cmdkernel.Owner{PageID: "p"}, Kind: "history", Location: "ssh://host/repo", Repository: "/repo"}
	change(&s)
	return s
}

func command(h *fakeHost, id, arguments string) (feature.Export, error) {
	for _, c := range Feature().Commands {
		if c.Definition().ID == id {
			v, err := c.Prepare(h, []byte(arguments))
			if err != nil {
				return feature.Export{}, err
			}
			return *v.Export, nil
		}
	}
	panic(id)
}

func content(t *testing.T, x feature.Export) string {
	t.Helper()
	var b strings.Builder
	if err := x.Write(t.Context(), &b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// begin starts to save x; its work waits for Next.
func begin(t *testing.T, h *fakeHost, x feature.Export) (*Saving, *cmdexec.Execution) {
	t.Helper()
	v, err := Save(h, x)
	if err != nil {
		t.Fatal(err)
	}
	s, err := v.Start(h)
	if err != nil {
		t.Fatal(err)
	}
	e := h.Begin(t, "artifact.export", s, v)
	if err := v.Apply(h, e); err != nil {
		t.Fatal(err)
	}
	e.Kernel.FinishBody(nil)
	return v, e
}

func text(s string) feature.Export {
	return feature.Export{Name: "a.diff", Summary: feature.ExportSummary{Kind: "artifact"}, Write: func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, s)
		return err
	}}
}

func temporaries(t *testing.T, path string) int {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".xggit-export-*"))
	if err != nil {
		t.Fatal(err)
	}
	return len(names)
}

func TestSaving(t *testing.T) {
	path := filepath.Join(t.TempDir(), "saved")
	h := &fakeHost{answer: path}
	h.c.State = h.c.State.Saved("/earlier")
	x := text("content")
	x.Summary.CountPending = true
	x.Count = func() int { return 7 }
	v, e := begin(t, h, x)
	if h.asked != "a.diff" || h.retried != 1 || h.c.State.Path() != "" || !h.c.Slot().Busy {
		t.Error("a new file starts without the last one", h.asked, h.retried, h.c.State)
	}
	h.Finish(t)
	if data, err := os.ReadFile(path); string(data) != "content" || err != nil {
		t.Error(string(data), err)
	}
	receipts := e.Kernel.Result.Receipts
	if len(receipts) != 1 || len(receipts[0].Effects) != 1 || receipts[0].Effects[0].Kind != "file.exported" {
		t.Fatal(receipts)
	}
	before, after := feature.ExportFact.In(receipts[0].Effects[0].Before), feature.ExportFact.In(receipts[0].Effects[0].After)
	if before.Destination != "" || !before.CountPending || after.Destination != path || after.Bytes != 7 || after.Key == "" || after.Count != 7 || after.CountPending || after.Kind != "artifact" {
		t.Error(before, after)
	}
	if h.c.State.Path() != path || h.told != path || h.c.State.Seen().Path() != "" || temporaries(t, path) != 0 {
		t.Error(h.c.State, h.told, temporaries(t, path))
	}
	if v.export.Write != nil || v.export.Count != nil {
		t.Error("a command that has ended keeps its content")
	}
}

func TestSavingWithoutAsking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "named")
	h := &fakeHost{refuses: errors.New("asked")}
	x := text("content")
	x.Destination = path
	begin(t, h, x)
	// Another file appears before this one is in place.
	install := h.Next(t)
	if err := os.WriteFile(path, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	install()
	if data, _ := os.ReadFile(path); string(data) != "other" || h.Result.Error == nil || h.Result.Error.Code != "content_read_failed" || h.c.Slot().Err == "" || h.c.Slot().Result != "failed" || h.c.State.Path() != "" || h.told != "" || temporaries(t, path) != 0 {
		t.Error(string(data), h.Result.Error, h.c.Slot())
	}
	if _, err := Save(h, x); err == nil {
		t.Error("a file that exists was accepted without asking")
	}
}

func TestSavingIsGivenUp(t *testing.T) {
	failure := errors.New("failure")
	for name, tc := range map[string]struct {
		change func(*fakeHost, *feature.Export)
		late   func(*fakeHost, *cmdexec.Execution)
	}{
		"nowhere":   {change: func(h *fakeHost, _ *feature.Export) { h.answer = "" }},
		"no dialog": {change: func(h *fakeHost, _ *feature.Export) { h.refuses = failure }},
		"no content": {change: func(_ *fakeHost, x *feature.Export) {
			x.Write = func(context.Context, io.Writer) error { return failure }
		}},
		"canceled":    {late: func(_ *fakeHost, e *cmdexec.Execution) { e.Kernel.Cancel("canceled", "test") }},
		"closing":     {late: func(h *fakeHost, _ *cmdexec.Execution) { h.Closes = true }},
		"another one": {late: func(h *fakeHost, _ *cmdexec.Execution) { h.c.Slot().Seq++ }},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "saved")
			h, x := &fakeHost{answer: path}, text("content")
			if tc.change != nil {
				tc.change(h, &x)
			}
			_, e := begin(t, h, x)
			install := h.Next(t)
			if tc.late != nil {
				if temporaries(t, path) != 1 {
					t.Error("nothing waits to be put in place")
				}
				tc.late(h, e)
			}
			install()
			e.Kernel.Cancel("canceled", "the test ends")
			if _, err := os.Stat(path); err == nil || h.c.State.Path() != "" || len(e.Kernel.Result.Receipts) != 0 || temporaries(t, path) != 0 {
				t.Error(err, h.c.State, e.Kernel.Result.Receipts, temporaries(t, path))
			}
		})
	}
}

func TestSavingOneAtATime(t *testing.T) {
	h := &fakeHost{}
	first, err := Save(h, text("1"))
	if err != nil {
		t.Fatal(err)
	}
	start, _ := first.Start(h)
	second, e := begin(t, h, text("2"))
	if err := first.Apply(h, h.Begin(t, "artifact.export", start, first)); err == nil || err.Error() != "保存任务已变化，请重试" {
		t.Error(err)
	}
	if reflect.DeepEqual(second.TaskGuard(1), feature.Gone()) || !reflect.DeepEqual(second.TaskGuard(1), e.Kernel.Guard) {
		t.Error(second.TaskGuard(1))
	}
	if _, err := Save(h, feature.Export{}); err == nil {
		t.Error("an export without content was accepted")
	}
}

func TestExportIsRefused(t *testing.T) {
	document := &Document{Text: []byte("x")}
	matches := &Matches{Token: "t", SelectionToken: "s", Rows: func(bool) []gitread.Match { return []gitread.Match{{}} }}
	commits := &History{Token: "t", SelectionToken: "s", Rows: func(bool) []gitread.Commit { return []gitread.Commit{{}} }}
	const all = `{"mode":"all","format":"csv"}`
	for name, tc := range map[string]struct {
		id, arguments string
		source        Source
		host          func(*fakeHost)
		reason        string
	}{
		"saving":            {"artifact.export", `{}`, page(func(s *Source) { s.Document = document }), func(h *fakeHost) { h.c.Slot().Busy = true }, "请等待当前保存任务结束或先取消"},
		"choosing":          {"artifact.export", `{}`, page(func(s *Source) { s.Document = document }), func(h *fakeHost) { h.choosing = true }, "请等待当前保存任务结束或先取消"},
		"no window":         {"artifact.export", `{}`, page(func(s *Source) { s.Window = false }), nil, "此命令需要应用窗口"},
		"no results window": {"results.export", all, page(func(s *Source) { s.Window = false; s.Matches = matches }), nil, "此命令需要应用窗口"},
		"restoring":         {"artifact.export", `{}`, page(func(s *Source) { s.Restoring, s.Document = true, document }), nil, "请等待页面恢复完成"},
		"nothing read":      {"artifact.export", `{}`, page(func(*Source) {}), nil, "Diff/Patch 尚未读取"},
		"other text":        {"artifact.export", `{"revision":"old"}`, page(func(s *Source) { s.Document = document }), nil, "产物内容已变化，请重新查询"},
		"no source":         {"artifact.export", `{}`, page(func(s *Source) { s.Document = document }), func(h *fakeHost) { h.unbound = errors.New("unbound") }, "unbound"},
		"mode":              {"results.export", `{"mode":"some","format":"csv"}`, page(func(s *Source) { s.Matches = matches }), nil, "导出范围或格式无效"},
		"format":            {"results.export", `{"mode":"all","format":"xml"}`, page(func(s *Source) { s.Matches = matches }), nil, "导出范围或格式无效"},
		"reading":           {"results.export", all, page(func(s *Source) { s.Reading, s.Matches = true, matches }), nil, "请等待当前结果读取完成"},
		"no results":        {"results.export", all, page(func(*Source) {}), nil, "当前页面没有可导出的结果"},
		"other results":     {"results.export", `{"mode":"all","format":"csv","projectionToken":"old"}`, page(func(s *Source) { s.Matches = matches }), nil, "结果或选集已变化，请重新查询"},
		"other matches":     {"results.export", `{"mode":"all","format":"csv","selectionToken":"old"}`, page(func(s *Source) { s.Matches = matches }), nil, "结果或选集已变化，请重新查询"},
		"other history":     {"results.export", `{"mode":"all","format":"csv","projectionToken":"old"}`, page(func(s *Source) { s.History = commits }), nil, "历史或选集已变化，请重新查询"},
		"no match":          {"results.export", all, page(func(s *Source) { s.Matches = &Matches{Rows: func(bool) []gitread.Match { return nil }} }), nil, "没有可导出的结果"},
		"no commit":         {"results.export", all, page(func(s *Source) { s.History = &History{Rows: func(bool) []gitread.Commit { return nil }} }), nil, "没有可导出的提交"},
		"unknown argument":  {"results.export", `{"mode":"all","format":"csv","x":1}`, page(func(s *Source) { s.Matches = matches }), nil, "命令参数类型无效"},
	} {
		h := &fakeHost{source: tc.source}
		if tc.host != nil {
			tc.host(h)
		}
		if _, err := command(h, tc.id, tc.arguments); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("%s: %v", name, err)
		}
	}
	h := &fakeHost{source: page(func(s *Source) { s.Matches = matches })}
	if _, err := command(h, "results.export", `{"mode":"all","format":"csv","projectionToken":"t","selectionToken":"s"}`); err != nil {
		t.Error("the results that are shown were refused", err)
	}
}

func TestDocument(t *testing.T) {
	h := &fakeHost{source: page(func(s *Source) {
		s.Document = &Document{Kind: "mail-patch", Name: "a.patch", Revision: "new", Text: []byte("body")}
	})}
	x, err := command(h, "artifact.export", `{"revision":"`+cmdkernel.Key("body")+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	if x.Name != "a.patch" || x.Location != "ssh://host/repo" || content(t, x) != "body" || !slices.Equal(h.bound, []string{"ssh://host/repo"}) || x.Count != nil {
		t.Error(x.Name, x.Location, h.bound)
	}
	if x.Summary != (feature.ExportSummary{Kind: "artifact", Mode: "all", Format: "mail-patch", Revision: "new", Source: cmdkernel.Owner{PageID: "p"}}) {
		t.Errorf("%+v", x.Summary)
	}
}

func TestMatches(t *testing.T) {
	// The selected row exercises quoting in both CSV and JSON.
	hits := []gitread.Match{
		{Path: "b.go", Line: 8, Text: "second"},
		{Path: "a,\"\tfile.go", Line: 7, Text: "中文,\"quoted\"\t"},
	}
	h := &fakeHost{source: page(func(s *Source) {
		s.Kind = "search"
		s.Matches = &Matches{Revision: "version", Text: "applied", Regexp: true, Rows: func(selected bool) []gitread.Match {
			if selected {
				return hits[1:]
			}
			return hits
		}}
	})}
	x, err := command(h, "results.export", `{"mode":"all","format":"csv"}`)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(content(t, x))).ReadAll()
	want := [][]string{
		{"repo", "revision", "query", "regexp", "path", "line", "text"},
		{"/repo", "version", "applied", "true", "b.go", "8", "second"},
		{"/repo", "version", "applied", "true", hits[1].Path, "7", hits[1].Text},
	}
	if err != nil || !reflect.DeepEqual(rows, want) || x.Name != "xggit-code-search.csv" {
		t.Error(rows, err, x.Name)
	}
	all := x.Summary
	if all.Kind != "search" || all.Mode != "all" || all.Format != "csv" || all.Count != 2 || all.Revision != "version" || all.QueryKey == "" || all.SelectionKey == "" || all.CountPending {
		t.Errorf("%+v", all)
	}
	x, err = command(h, "results.export", `{"mode":"selected","format":"json"}`)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Repo, Revision, Text string
		Regexp               bool
		Matches              []gitread.Match
	}
	if err := json.Unmarshal([]byte(content(t, x)), &got); err != nil || got.Repo != "/repo" || got.Revision != "version" || got.Text != "applied" || !got.Regexp || !reflect.DeepEqual(got.Matches, hits[1:]) {
		t.Error(got, err)
	}
	if x.Name != "xggit-code-search.json" || x.Summary.Count != 1 || x.Summary.QueryKey != all.QueryKey || x.Summary.SelectionKey == all.SelectionKey {
		t.Errorf("%+v", x.Summary)
	}
}

func TestHistory(t *testing.T) {
	commits := []gitread.Commit{{OID: "1", Message: "subject\n\nbody,\"quote\"\n", Author: "中文", Time: 5}, {OID: "2"}}
	h := &fakeHost{source: page(func(s *Source) {
		s.History = &History{Query: gitread.Query{Text: "applied"}, Rows: func(selected bool) []gitread.Commit {
			if selected {
				return commits[1:]
			}
			return commits
		}}
	})}
	x, err := command(h, "results.export", `{"mode":"all","format":"csv"}`)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(content(t, x))).ReadAll()
	if err != nil || len(rows) != 3 || !slices.Equal(rows[0], []string{"repo", "hash", "author", "author_email", "author_time", "committer", "committer_email", "commit_time", "message"}) || rows[1][0] != "/repo" || rows[1][1] != "1" || rows[1][2] != "中文" || rows[1][4] != "5" || rows[1][8] != commits[0].Message {
		t.Error(rows, err)
	}
	if v := x.Summary; x.Name != "xggit-commits.csv" || v.Count != 2 || v.CountPending || v.SelectionKey != "" || v.QueryKey == "" || x.Count != nil {
		t.Errorf("%+v", v)
	}
	x, err = command(h, "results.export", `{"mode":"selected","format":"json"}`)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Repo    string
		Query   gitread.Query
		Commits []gitread.Commit
	}
	if err := json.Unmarshal([]byte(content(t, x)), &got); err != nil || got.Repo != "/repo" || got.Query.Text != "applied" || len(got.Commits) != 1 || got.Commits[0].OID != "2" || x.Summary.Count != 1 || x.Summary.SelectionKey != cmdkernel.Key([]string{"2"}) {
		t.Error(got, err, x.Summary)
	}
}

func TestArtifact(t *testing.T) {
	repo := &gitread.Repo{EmptyTree: "empty"}
	commit := gitread.Commit{OID: "c", Parents: []string{"p"}}
	origin := func(change func(*Origin)) Origin {
		o := Origin{Repo: repo, Commit: commit, Comparison: gitread.Comparison{Old: "p", New: "c"}, Single: true, Listed: true, Commits: []gitread.Commit{commit, {OID: "root"}, {OID: "cut", Shallow: true}, {OID: "merge", Parents: []string{"a", "b"}}}}
		change(&o)
		return o
	}
	same := func(*Origin) {}
	for name, tc := range map[string]struct {
		origin           Origin
		target, old, new string
		patch, reason    string
	}{
		"shown":          {origin(same), "", "p", "c", "mail-patch", ""},
		"several":        {origin(func(o *Origin) { o.Single = false }), "", "p", "c", "patch", ""},
		"other versions": {origin(func(o *Origin) { o.Comparison.Old = "older" }), "", "older", "c", "patch", ""},
		"other commit":   {origin(func(o *Origin) { o.Comparison.New = "newer" }), "", "p", "newer", "patch", ""},
		"no commit":      {origin(func(o *Origin) { o.Commit = gitread.Commit{} }), "", "p", "c", "patch", ""},
		"listed":         {origin(func(o *Origin) { o.Single, o.Reading = false, true }), "c", "p", "c", "mail-patch", ""},
		"first":          {origin(same), "root", "empty", "root", "mail-patch", ""},
		"merge":          {origin(same), "merge", "a", "merge", "patch", ""},
		"whole merge": {origin(func(o *Origin) {
			o.Commit = o.Commits[3]
			o.Comparison = gitread.Comparison{Old: "empty", New: "merge"}
		}), "", "empty", "merge", "patch", ""},
		"cut parent":       {origin(func(o *Origin) { o.Commit.Shallow = true }), "", "p", "c", "patch", ""},
		"shallow":          {origin(same), "cut", "", "", "", "浅克隆提交缺少父版本"},
		"not listed":       {origin(same), "x", "", "", "", "原提交目标已不存在"},
		"no list":          {origin(func(o *Origin) { o.Listed = false }), "c", "", "", "", "当前页面不支持提交产物目标"},
		"reading":          {origin(func(o *Origin) { o.Reading = true }), "", "", "", "", "请等待读取完成"},
		"uncommitted":      {origin(func(o *Origin) { o.Comparison.Scope = "staged" }), "", "", "", "", "请等待读取完成"},
		"nothing compared": {origin(func(o *Origin) { o.Comparison = gitread.Comparison{New: "c"} }), "", "", "", "", "缺少完整比较版本"},
	} {
		v, err := NewArtifact(tc.origin, tc.target)
		if tc.reason != "" {
			if err == nil || err.Error() != tc.reason || v != nil {
				t.Error(name, err)
			}
			continue
		}
		if err != nil || v.Repo != repo || v.Comparison.Old != tc.old || v.Comparison.New != tc.new || v.Kind("patch") != tc.patch || v.Kind("diff") != "diff" {
			t.Error(name, v, err)
		}
	}
	v, _ := NewArtifact(origin(same), "")
	v.Commit.Parents[0] = "changed"
	if commit.Parents[0] != "p" {
		t.Error("an artifact shares the commit of its page")
	}
}

func TestArtifactIsNamed(t *testing.T) {
	english := func(s string) string { return "<" + s + ">" }
	for kind, want := range map[string][2]string{
		"diff":             {"Diff · a → b", "xggit-a-b.diff"},
		"patch":            {"Patch · a → b", "xggit-a-b.patch"},
		"mail-patch":       {"<提交 Patch> · b", "xggit-a-b.patch"},
		"comment-snapshot": {"评论创建时的工作区快照", "xggit-a-b.patch"},
	} {
		if title, name := ArtifactTitle(kind, "a", "b", english), ArtifactName(kind, "a", "b"); title != want[0] || name != want[1] {
			t.Error(kind, title, name)
		}
	}
}

// A page shows the first commits of a list; the file has all of them.
func TestTheWholeHistory(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=T", "-c", "user.email=t@example.org", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatal(string(out), err)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	for _, message := range []string{"fix one", "fix two", "other", "fix three"} {
		git("commit", "-q", "--allow-empty", "-m", message)
	}
	repo, err := gitread.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	q := gitread.Query{Tips: []string{git("rev-parse", "HEAD")}, Kind: "提交信息", Text: "fix", Limit: 1}
	shown, index, err := repo.MessageHistory(t.Context(), q, repo.MessageHistoryStamp(t.Context()), 0)
	if err != nil || index.TotalKnown() || len(shown) != 1 {
		t.Fatal(len(shown), err)
	}
	h := &fakeHost{source: page(func(s *Source) {
		s.History = &History{Repo: repo, Query: q, Index: index, Rows: func(bool) []gitread.Commit { return shown }}
	})}
	lines := func(x feature.Export) int { return strings.Count(content(t, x), "fix ") }
	x, err := command(h, "results.export", `{"mode":"all","format":"csv"}`)
	if err != nil {
		t.Fatal(err)
	}
	if v := x.Summary; !v.CountPending || v.Count != 0 || x.Count == nil || x.Binding != index.Binding() || len(h.bound) != 0 {
		t.Errorf("%+v %v", v, h.bound)
	}
	if lines(x) != 3 || x.Count() != 3 {
		t.Error(x.Count())
	}

	// The rest of the list does not matter for the selected ones.
	x, err = command(h, "results.export", `{"mode":"selected","format":"csv"}`)
	if err != nil || x.Summary.CountPending || x.Summary.Count != 1 || x.Count != nil || lines(x) != 1 || len(h.bound) != 1 {
		t.Errorf("%+v %v", x.Summary, err)
	}

	if h.source.History.Index, err = index.Resolve(t.Context(), repo, q); err != nil {
		t.Fatal(err)
	}
	x, err = command(h, "results.export", `{"mode":"all","format":"csv"}`)
	if err != nil || x.Summary.CountPending || x.Summary.Count != 3 || x.Count != nil || lines(x) != 3 {
		t.Errorf("%+v %v", x.Summary, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if x.Write(ctx, io.Discard) == nil {
		t.Error("a list that could not be read was written")
	}
}

func TestASaveHasItsOwnTurn(t *testing.T) {
	h := &fakeHost{answer: filepath.Join(t.TempDir(), "saved")}
	v, err := Save(h, text("content"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := v.Start(h)
	if err != nil {
		t.Fatal(err)
	}
	e := h.Begin(t, "artifact.export", s, v)
	h.c.slot.Busy = true
	if v.Apply(h, e) == nil {
		t.Error("started next to another save")
	}
	h.c.slot.Busy = false
	h.c.slot.Seq++
	if !reflect.DeepEqual(v.TaskGuard(1), s.Guard) {
		t.Error("a save that runs has no guard")
	}
	if v.Apply(h, e) == nil {
		t.Error("started after another save")
	}
	h.Closes = true
	if !reflect.DeepEqual(v.TaskGuard(1), feature.Gone()) {
		t.Error("saves while the application closes")
	}
	h.Closes = false
	h.c.slot.Seq++
	if !reflect.DeepEqual(v.TaskGuard(1), feature.Gone()) {
		t.Error("saves after another save")
	}
}

func TestExportsAreDeclared(t *testing.T) {
	for _, c := range Feature().Commands {
		d := c.Definition()
		var required []string
		for _, p := range d.Parameters {
			if p.Required {
				required = append(required, p.Name)
			}
		}
		want := map[string][]string{"results.export": {"mode", "format"}, "artifact.export": nil}[d.ID]
		if !d.Async || !slices.Equal(required, want) {
			t.Errorf("%s: %v %v", d.ID, d.Async, required)
		}
	}
}
