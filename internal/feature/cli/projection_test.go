package cli

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

func mustPanic(t *testing.T, run func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Error("accepted incomplete registration")
		}
	}()
	run()
}
func TestOrderedSummariesAndStableRevision(t *testing.T) {
	entries := []Entry[string]{{"first", func(v *string) { *v += "a" }}, {"last", func(v *string) { *v += "b" }}}
	for _, bad := range [][]Entry[string]{nil, {{"first", nil}}, {{"", entries[0].Fill}}, {entries[0], entries[0]}} {
		mustPanic(t, func() { Register(bad...) })
	}
	table := Register(entries...)
	entries[0].Fill = nil
	var order string
	table.Fill(&order)
	if order != "ab" {
		t.Fatal(order)
	}
	obs := Observation[string]{State: "v", Collections: nil, Builtins: [][4]string{{"x", "y", "z", ""}}}
	wire, _ := json.Marshal(obs)
	if string(wire) != `{"State":"v","Collections":null,"Builtins":[["x","y","z",""]]}` {
		t.Fatal(string(wire))
	}
	var rev Revision
	var report automation.ReportVersion
	old, token := rev.Observe("run", obs, report)
	if token.Run != "run" || token.Revision != 1 || old == rev {
		t.Fatal(token)
	}
	if same, repeat := old.Observe("run", &obs, report); repeat != token || same != old {
		t.Fatal(repeat)
	}
	unobserved := old
	unobserved.initialized = false
	if _, initial := unobserved.Observe("run", obs, report); initial.Revision != 2 {
		t.Fatal("first observation skipped")
	}
	obs.Collections = []Collections{}
	second, next := old.Observe("run", obs, report)
	if next.Revision != 2 {
		t.Fatal("nil and empty collections collapsed")
	}
	obs.Collections = append(obs.Collections, Collections{"one", "two"})
	third, token := second.Observe("run", obs, report)
	if token.Revision != 3 || second == third {
		t.Fatal(token)
	}
	obs.Builtins[0][3] = "disabled"
	if _, tok := third.Observe("run", obs, report); tok.Revision != 4 {
		t.Fatal(tok)
	}
	if _, tok := rev.Observe("other", obs, report); tok.Revision != 1 || tok.Run != "other" {
		t.Fatal(tok)
	}
	// Retention and listener replacement can change the subject without
	// changing any visible field, including the counts.
	for i, version := range []automation.ReportVersion{
		{Listener: 1, Revision: 2}, {Listener: 1, Revision: 3}, {Listener: 2, Revision: 3}, {},
	} {
		fresh, observed := rev.Observe("run", obs, version)
		if observed.Revision != uint64(i+1) {
			t.Fatal("lost report transition", version, observed)
		}
		if same, repeated := fresh.Observe("run", &obs, version); same != fresh || repeated != observed {
			t.Fatal("unchanged report advanced the revision", version)
		}
		rev = fresh
	}
}
func TestLoadingStatePrecedenceAndViewReadiness(t *testing.T) {
	for _, v := range []struct {
		slot            cmdexec.Slot
		loaded, pending bool
		want            string
	}{
		{cmdexec.Slot{Busy: true, Err: "bad"}, true, true, "loading"}, {cmdexec.Slot{Err: "bad"}, true, true, "error"}, {cmdexec.Slot{Completed: true}, true, true, "unloaded"},
		{cmdexec.Slot{Completed: true}, false, false, "loaded"}, {cmdexec.Slot{Result: "canceled"}, true, false, "loaded"},
		{cmdexec.Slot{Result: "canceled"}, false, false, "canceled"}, {cmdexec.Slot{}, false, false, "unloaded"},
	} {
		if got := v.slot.LoadStatus().State(v.loaded, v.pending); got != v.want {
			t.Fatal(got, v.want)
		}
	}
	for _, v := range []struct {
		flags          Readiness
		status, reason string
	}{
		{Readiness{true, true, true, true}, "unavailable", "repository_unavailable"},
		{Readiness{false, true, true, true}, "loading", "reading_pending"},
		{Readiness{Failed: true, Restoring: true}, "failed", "reading_failed"},
		{Readiness{Restoring: true}, "loading", "reading_pending"},
		{Readiness{}, "ready", ""},
	} {
		status, reason := v.flags.Status("ready")
		if status != v.status || reason != v.reason {
			t.Fatal(status, reason)
		}
		view := View[int]{Readiness: status, View: "token"}
		if view.CanReadSelection(true, false) != (status == "ready") || view.CanReadTargets([]string{"targets"}) != (status == "ready") || view.Response().Ready != (status != "loading") {
			t.Fatal(view)
		}
		if view.CanReadSelection(false, false) || view.CanReadSelection(true, true) || view.CanReadTargets([]string{"jobs"}) {
			t.Fatal("read despite grant or selection")
		}
		view.View = ""
		if view.CanReadSelection(true, false) || view.CanReadTargets([]string{"targets"}) {
			t.Fatal("background page")
		}
	}
}

type largeSnapshot struct{}

func (largeSnapshot) Header() Header {
	return Header{Repositories: 134, Jobs: 74, ActiveRepository: "current", ActivePage: "p", AppVersion: "ab", Build: "b", Token: cmdkernel.StateToken{Run: "r", Revision: 2}}
}
func (largeSnapshot) Repository(i int) Tab {
	return Tab{ID: fmt.Sprint(i), Name: "repo", Active: i == 130, Pages: 75}
}
func (largeSnapshot) Page(i, j int) Page {
	if i != 130 || j >= 64 {
		panic("excess page detail")
	}
	return Page{ID: fmt.Sprint(j), Kind: "history", Active: j == 2}
}
func (largeSnapshot) Job(i int) Job {
	return Job{Name: fmt.Sprint(i), Loading: i >= 2, Generation: 12, Owner: "ctx", ExecutionID: "req"}
}

func TestPublicProjectionPreservesBoundsAndExcludesPrivateData(t *testing.T) {
	response := ProjectState(largeSnapshot{})
	v := ObjectMap(response)
	for key, n := range map[string]int{"repositories": 128, "jobs": 64, "pages": 64} {
		if len(v[key].([]any)) != n {
			t.Fatal(key)
		}
	}
	if !response.Ready || v["readOnly"] != true || v["jobsOmitted"] != 8.0 || v["repositoriesOmitted"] != 6.0 || v["pagesOmitted"] != 11.0 || v["jobs"].([]any)[0].(map[string]any)["name"] != "2" || v["activePage"] != "p" {
		t.Fatal("omitted counts or scope")
	}
	commands := make([]Command, 259)
	for i := range 258 {
		commands[i] = Command{Title: "title", ID: "abc.x", Kind: "action"}
	}
	commands[0].Disabled = "private reason"
	commands[258].ID = "unrelated"
	for _, q := range []string{"AbC", "TITle"} {
		response = ProjectCommands("run", q, commands)
		v = ObjectMap(response)
		list := v["commands"].([]any)
		if !response.Ready || len(list) != 256 || v["total"] != 258.0 || v["omitted"] != 2.0 || list[0].(map[string]any)["available"] != false || list[1].(map[string]any)["available"] != true || list[1].(map[string]any)["externalExecution"] != false || bytes.Contains(response.Data, []byte("private")) {
			t.Fatal("command filter", q)
		}
	}
	execution := cmdexec.Result{RequestID: "x", CommandID: "id", Status: "accepted", OmittedTasks: 5, Tasks: make([]cmdexec.TaskState, 68), Data: "hidden", Error: &cmdkernel.Error{Code: "invalid", Message: "hidden"}, Receipts: []cmdkernel.Receipt{{}}}
	response = ProjectResult(automation.Request{Run: "r"}, execution, &SequenceProgress{Mode: "latest", Cause: "x", Completed: 1, Total: 3})
	v = ObjectMap(response)
	if response.Ready || bytes.Contains(response.Data, []byte("hidden")) || v["errorCode"] != "invalid" || v["taskCount"] != 73.0 || len(v["tasks"].([]any)) != 64 || v["receiptCount"] != 1.0 || v["sequence"].(map[string]any)["total"] != 3.0 {
		t.Fatal(string(response.Data))
	}
	execution.Status = "failed"
	execution.Error = nil
	response = ProjectResult(automation.Request{}, execution, nil)
	if !response.Ready || ObjectMap(response)["sequence"] != nil || ObjectMap(response)["errorCode"] != nil {
		t.Fatal("completion")
	}
	if tooBig := Response(make(chan int), true); tooBig.Error == nil || tooBig.Error.Code != "projection_too_large" {
		t.Fatal("invalid JSON")
	}
	if tooBig := Response(strings.Repeat("a", automation.MaxResponse-257), true); tooBig.Error == nil || tooBig.Error.Code != "projection_too_large" {
		t.Fatal("response envelope")
	}
	if ok := Response(strings.Repeat("a", automation.MaxResponse-258), true); ok.Error != nil || !ok.Ready || len(ok.Key) != 64 {
		t.Fatal("boundary")
	}
}

type threeLines struct{}

func (threeLines) LineCount() int        { return 3 }
func (threeLines) LineStart(i int) int   { return []int{0, 2, 5}[i] }
func (threeLines) LineEnd(i int) int     { return []int{1, 4, 8}[i] }
func (threeLines) Slice(i, j int) string { return "a\nbb\nccc"[i:j] }

func TestContextLimitsReadinessAndRevisionGuard(t *testing.T) {
	source := Context{Instance: "one", Commit: gitread.Commit{OID: "head", Message: "first\nsecond\nthird"}, File: "readme", Revision: "r", Path: "path", Old: Side{"base", "before"}, New: Side{"head", "after"}, Ready: true, Version: 2}
	req := automation.Request{Run: "run", Repository: "repo", Page: "page", Kind: "summary"}
	lookup := func(kind string) Text {
		if kind == "diff-new" {
			return nil
		}
		return threeLines{}
	}
	describe := func(v Context) Data { return ObjectMap(ProjectContext(req, v, lookup)) }
	info := describe(source)
	if info["contentRead"] != false || info["text"] != nil || info["snapshotOnly"] != true || info["textIsUntrusted"] != true || info["maxBytes"] != float64(ContextBytes) || info["maxLines"] != 200.0 || !reflect.DeepEqual(info["available"], []any{"commit", "file", "diff-old"}) {
		t.Fatal(info)
	}
	key := info["revision"].(string)
	copy := source
	copy.Version++
	if describe(copy)["revision"] == key {
		t.Fatal("byte version ignored")
	}
	copy = source
	copy.Instance = "different"
	if describe(copy)["revision"] == key {
		t.Fatal("page pointer ignored")
	}
	read := req
	read.Kind = "file"
	read.Revision = "bad"
	expect := func(v Context, reason string) {
		t.Helper()
		r := ProjectContext(read, v, lookup)
		if r.Error == nil || r.Error.Code != reason || len(r.Data) != 0 {
			t.Fatal(read.Kind, reason, r.Error)
		}
	}
	expect(source, "context_disabled")
	source.ContentRead = true
	source.Ready = false
	expect(source, "context_not_ready")
	if got := ObjectMap(ProjectContext(req, source, func(string) Text { panic("unready buffer") })); len(got["available"].([]any)) != 0 {
		t.Fatal(got)
	}
	source.Ready = true
	expect(source, "stale_context")
	read.Revision = key
	read.Kind = "diff-new"
	expect(source, "context_unavailable")
	read.Kind = "file"
	read.StartLine = 4
	expect(source, "line_out_of_range")
	read.Kind = "commit"
	expect(source, "line_out_of_range")
	read.StartLine = 1
	read.LineCount = 2
	v := ObjectMap(ProjectContext(read, source, lookup))
	if v["text"] != "first\nsecond" || v["hasMore"] != true || v["totalLines"] != 3.0 || v["endLine"] != 2.0 || v["commitInfo"].(map[string]any)["oid"] != "head" {
		t.Fatal(v)
	}
	read.Kind = "diff-old"
	read.StartLine = 2
	read.LineCount = 0
	v = ObjectMap(ProjectContext(read, source, lookup))
	if v["text"] != "bb\nccc" || v["sourceRevision"] != "base" || v["sourcePath"] != "before" || v["normalizedLineEndings"] != true || v["hasMore"] != false {
		t.Fatal(v)
	}
	read.Kind = "file"
	read.StartLine = 0
	read.LineCount = 1
	v = ObjectMap(ProjectContext(read, source, lookup))
	if v["text"] != "a" || v["hasMore"] != true || v["startLine"] != 1.0 {
		t.Fatal(v)
	}
	source.Commit = gitread.Commit{}
	if slices := describe(source)["available"].([]any); len(slices) != 2 || slices[0] != "file" {
		t.Fatal(slices)
	}
	read.Revision = describe(source)["revision"].(string)
	read.Kind = "commit"
	expect(source, "context_unavailable")
}

func TestContextUTF8Windows(t *testing.T) {
	for _, c := range []struct {
		from, count, total, last int
		want                     string
		limited                  bool
	}{
		{1, 1, 4, 1, "a", false}, {2, 2, 4, 3, "b\nc", false}, {4, 1, 4, 4, "", false}, {7, 2, 4, 6, "", false},
	} {
		got, total, last, limited := ContextStringWindow("a\nb\nc\n", c.from, c.count)
		if got != c.want || total != c.total || last != c.last || limited != c.limited {
			t.Fatal(c, got, total, last, limited)
		}
	}
	prefix := strings.Repeat("z", ContextBytes-1)
	part, n, last, limited := ContextStringWindow(prefix+"雪\nnext", 1, 2)
	if part != prefix+"?" || n != 2 || last != 1 || !limited {
		t.Fatal(len(part), n, last, limited)
	}
	if len(ContextLabel(strings.Repeat("x", 1034))) != 1024 || ContextLabel("a") != "a" {
		t.Fatal("label limit")
	}

}

type longLine struct{}

func (longLine) LineCount() int        { return 1 }
func (longLine) LineStart(int) int     { return 0 }
func (longLine) LineEnd(int) int       { return ContextBytes + 1 }
func (longLine) Slice(i, j int) string { return strings.Repeat("a", j-i) }

func TestSingleLineOverflowStillHasMore(t *testing.T) {
	req := automation.Request{Kind: "summary"}
	for _, kind := range []string{"file", "commit"} {
		for _, overflow := range []bool{false, true} {
			v := Context{Ready: true, ContentRead: true, Commit: gitread.Commit{Message: "abc", OID: "r"}}
			if overflow {
				v.Commit.Message = strings.Repeat("a", ContextBytes+1)
			}
			buffer := func(k string) Text {
				if overflow {
					return longLine{}
				}
				return threeLines{}
			}
			r := req
			r.Kind = kind
			r.Revision = ObjectMap(ProjectContext(req, v, buffer))["revision"].(string)
			data := ObjectMap(ProjectContext(r, v, buffer))
			if data["kind"] != kind || data["truncated"] != overflow || data["hasMore"] != overflow || overflow && len(data["text"].(string)) != ContextBytes {
				t.Fatal(kind, overflow, data["truncated"], data["hasMore"])
			}
		}
	}
}

func TestBuiltinRowsKeepObservationWireAndRevision(t *testing.T) {
	type reference struct {
		State       string
		Collections []Collections
		Builtins    [][4]string
	}
	long := make([][4]string, 254)
	for i := range long {
		long[i] = [4]string{fmt.Sprintf("command.%d", i), "菜单 <>& \\ \" \u2028", "action", fmt.Sprint(i)}
	}
	long[0][2] = "query"
	long[11][1] = "bad \xff\n\t\x00 / \u2029"
	long[101][3] = strings.Repeat("disabled ", 5000)
	for _, rows := range [][][4]string{nil, {}, {{"", "", "", ""}}, long} {
		o := Observation[string]{State: "active", Collections: []Collections{{"query", "selection"}}, Builtins: rows}
		original := reference{o.State, o.Collections, rows}
		want, err := json.Marshal(original)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err = jsonv2.MarshalWrite(&buf, &o, json.DefaultOptionsV1()); err != nil || !bytes.Equal(want, buf.Bytes()) {
			t.Fatalf("%d command rows changed wire bytes: %v", len(rows), err)
		}
		if cmdkernel.StateFingerprint(&o) != cmdkernel.StateFingerprint(original) {
			t.Fatalf("revision input omitted rows for %d commands", len(rows))
		}
	}
	o := Observation[int]{Builtins: long[:2]}
	var rev Revision
	var report automation.ReportVersion
	step := func(n uint64) {
		t.Helper()
		var token cmdkernel.StateToken
		rev, token = rev.Observe("r", &o, report)
		if token.Revision != n {
			t.Fatal("revision", token.Revision, "want", n)
		}
		if _, same := rev.Observe("r", o, report); same != token {
			t.Fatal("unchanged command list advanced revision")
		}
	}
	step(1)
	for i := range o.Builtins[0] {
		o.Builtins[0][i] += "!"
		step(uint64(i + 2))
	}
	o.Builtins[0], o.Builtins[1] = o.Builtins[1], o.Builtins[0]
	step(6)
	o.Builtins = nil
	step(7)
	o.Builtins = builtinRows{}
	step(8)
}

func TestBuiltinRowsPropagateEncodingFailure(t *testing.T) {
	enc := jsontext.NewEncoder(io.Discard)
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		t.Fatal(err)
	}
	rows := builtinRows{{"copy", "复制", "action", ""}}
	if err := rows.MarshalJSONTo(enc); err == nil {
		t.Fatal("array accepted in a field name")
	}
}
