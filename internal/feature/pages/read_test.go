package pages

import (
	"errors"
	"fmt"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/gitread"
)

const commit = "1234567890123456789012345678901234567890"

type source struct {
	featuretest.Host
	view        Conditions
	capability  gitread.Capability
	retryReason string
	guard, fail error
	captured    string
	request     Request
	step        Step
}

func (s *source) Current() Source                 { return s }
func (s *source) Conditions() Conditions          { return s.view }
func (s *source) WorkingTree() gitread.Capability { return s.capability }
func (s *source) RetryBlocked() string            { return s.retryReason }
func (s *source) RetryGuard() error               { return s.guard }
func (s *source) Locations() Locations            { return s }
func (s *source) CaptureArtifact(target string) error {
	s.captured = "artifact " + target
	return s.fail
}
func (s *source) CaptureMessage() error         { s.captured = "message"; return s.fail }
func (s *source) CaptureRecord(id string) error { s.captured = "record " + id; return s.fail }
func (s *source) Worktree(path string) bool     { return path == "/tree" }
func (s *source) Stash(name string) string {
	if name == "stash@{0}" {
		return commit
	}
	return name
}
func (s *source) File(history bool, revision, path string) (string, string) {
	if revision == "" {
		revision = commit
	}
	if history && path == "" {
		path = "old"
	}
	return revision, path
}
func (s *source) CurrentRevision() string { return commit }
func (s *source) Match(path, line string) error {
	if path != "found" || line != "12" {
		return errors.New("stale row")
	}
	return nil
}
func (s *source) Read(r Request) (feature.Intent[Host], error) {
	s.request = r
	var err error
	s.step, err = r.Prepare(s)
	return nil, err
}
func (s *source) prepare(id, raw string) error {
	commands := featuretest.Commands[Host]{Feature: Feature(), Host: s, Base: &s.Host}
	_, err := commands.Prepare(id, raw)
	return err
}

type destination struct{ applied string }

func (d *destination) Working()                { d.applied = "working" }
func (d *destination) Worktree(path string)    { d.applied = "tree " + path }
func (d *destination) Reload(retry bool) error { d.applied = fmt.Sprint("reload ", retry); return nil }
func (d *destination) File(revision, path string, blame bool) {
	d.applied = fmt.Sprint("file ", revision, " ", path, " ", blame)
}
func (d *destination) Code(query string, regexp bool) {
	d.applied = fmt.Sprint("code ", query, " ", regexp)
}
func (d *destination) Match(path, line string) error {
	d.applied = "match " + path + " " + line
	return nil
}
func (d *destination) Stash(revision string)        { d.applied = "stash " + revision }
func (d *destination) Module(revision, path string) { d.applied = "module " + revision + " " + path }
func (d *destination) Pin()                         { d.applied = "pin" }
func (d *destination) Artifact(kind string) error   { d.applied = "artifact " + kind; return nil }
func (d *destination) Results()                     { d.applied = "results" }
func (d *destination) Replay()                      { d.applied = "replay" }

func TestPreparedDestinations(t *testing.T) {
	tests := []struct{ id, fields, applied, captured string }{
		{"worktree.activate", `,"path":"/tree"`, "tree /tree", ""},
		{"workspace.open", "", "working", ""},
		{"page.refresh", "", "reload false", ""},
		{"page.query.retry", "", "reload true", ""},
		{"file.history", "", "file " + commit + " old false", ""},
		{"file.blame", `,"path":"next"`, "file " + commit + " next true", ""},
		{"code.search", `,"query":"word"`, "code word true", ""},
		{"code.search", `,"query":"word","regexp":false`, "code word false", ""},
		{"search.open", `,"path":"found","line":"12"`, "match found 12", ""},
		{"stash.open", `,"target":"stash@{0}"`, "stash " + commit, ""},
		{"submodule.open", `,"path":"module"`, "module " + commit + " module", ""},
		{"comparison.pin", "", "pin", ""},
		{"artifact.open", `,"kind":"patch","target":"id"`, "artifact patch", "artifact id"},
		{"results.open", "", "results", ""},
		{"search.replay", `,"target":"last"`, "replay", "record last"},
	}
	for _, tc := range tests {
		s := &source{view: Conditions{Marked: true, Pair: true, Search: true, Regexp: true}, capability: gitread.Capability{Available: true}}
		raw := `{"repository":"owner","page":"p"` + tc.fields + `}`
		if err := s.prepare(tc.id, raw); err != nil {
			t.Fatal(tc.id, err)
		}
		if s.request.Command != tc.id || s.request.Owner != (cmdexec.Address{Repository: "owner", Page: "p"}) || s.captured != tc.captured {
			t.Error("wrong owner or capture", tc.id, s.request, s.captured)
		}
		d := destination{}
		if err := s.step.Apply(&d); err != nil || d.applied != tc.applied {
			t.Error(tc.id, d.applied, err)
		}
		if s.step.SwitchesTree != (tc.id == "worktree.activate") || s.step.LeavesPage != (tc.id != "worktree.activate" && tc.id != "page.query.retry" && tc.id != "page.refresh") {
			t.Error("handoff", tc.id)
		}
	}

	s := &source{view: Conditions{History: true, HistoryRow: true}}
	if err := s.prepare("search.open", `{}`); err != nil || s.captured != "message" || s.step.LeavesPage {
		t.Fatal("history message", err)
	}
	if err := s.step.Apply(&destination{}); err == nil {
		t.Error("allowed an unprepared message")
	}
}

func TestUnavailablePageRequests(t *testing.T) {
	failure := errors.New("unavailable")
	cases := []struct {
		id, raw string
		view    Conditions
	}{
		{"worktree.activate", `{"path":"/tree"}`, Conditions{RestoreUnfinished: true}},
		{"worktree.activate", `{"path":"/other"}`, Conditions{}},
		{"workspace.open", `{}`, Conditions{}},
		{"file.history", `{}`, Conditions{RestorePending: true}},
		{"file.history", `{}`, Conditions{DetailPending: true}},
		{"file.blame", `{"path":"mod"}`, Conditions{CurrentPath: "mod", Module: true}},
		{"file.blame", `{"path":"../bad"}`, Conditions{}},
		{"file.history", `{}`, Conditions{EmptyTree: commit}},
		{"file.history", `{"revision":"HEAD"}`, Conditions{}},
		{"file.blame", `{}`, Conditions{}},
		{"stash.open", `{"target":"gone"}`, Conditions{}},
		{"submodule.open", `{"path":"../bad"}`, Conditions{}},
		{"submodule.open", `{"path":"mod","revision":"HEAD"}`, Conditions{}},
		{"code.search", `{}`, Conditions{}},
		{"code.search", `{"query":""}`, Conditions{}},
		{"code.search", `{"query":"a"}`, Conditions{RestorePending: true}},
		{"search.open", `{"path":"found","line":"12"}`, Conditions{Search: true, Reading: true}},
		{"search.open", `{}`, Conditions{History: true, HistoryRow: true, RestorePending: true}},
		{"search.open", `{}`, Conditions{Search: true}},
		{"search.open", `{}`, Conditions{History: true}},
		{"search.open", `{}`, Conditions{HistoryRow: true}},
		{"search.open", `{}`, Conditions{History: true, HistoryRow: true}},
		{"search.replay", `{"target":"lost"}`, Conditions{}},
		{"results.open", `{}`, Conditions{Search: true, Marked: true, Reading: true}},
		{"results.open", `{}`, Conditions{Search: true, Marked: true, RestorePending: true}},
		{"results.open", `{}`, Conditions{History: true}},
		{"results.open", `{}`, Conditions{Marked: true}},
		{"artifact.open", `{}`, Conditions{RestorePending: true}},
		{"artifact.open", `{}`, Conditions{}},
		{"comparison.pin", `{}`, Conditions{}},
		{"comparison.pin", `{}`, Conditions{Pair: true, RestorePending: true}},
	}
	for _, tc := range cases {
		s := &source{view: tc.view, fail: failure}
		if err := s.prepare(tc.id, tc.raw); err == nil || s.step.Apply != nil {
			t.Error("accepted", tc)
		}
		if tc.id == "search.open" && !tc.view.RestorePending && (!tc.view.History || !tc.view.HistoryRow) && s.captured != "" {
			t.Error("captured a missing history row", tc)
		}
		if tc.view.RestorePending && s.captured != "" {
			t.Error("captured before restore", tc)
		}
	}
	s := &source{guard: failure, retryReason: "no failure"}
	if !errors.Is(s.prepare("page.query.retry", `{}`), failure) {
		t.Error("lost the history guard")
	}
	s.guard = nil
	if err := s.prepare("page.query.retry", `{}`); err == nil || err.Error() != s.retryReason {
		t.Error(err)
	}
}

func TestAvailabilityMatchesPreparedPage(t *testing.T) {
	s := &source{capability: gitread.Capability{Reason: "bare"}, retryReason: "no failure", fail: errors.New("bad artifact")}
	if workingUnavailable(s, feature.Question{}) != "bare" || retryUnavailable(s, feature.Question{}) != "no failure" {
		t.Error("lost reason")
	}
	s.capability.Available = true
	s.view.Covered = true
	if workingUnavailable(s, feature.Question{}) != "" || retryUnavailable(s, feature.Question{}) != "请先关闭当前面板" {
		t.Error("wrong priority")
	}
	for _, id := range []string{"artifact.open", "results.open", "comparison.pin"} {
		q := feature.Question{Command: id}
		if creationUnavailable(s, q) == "" {
			t.Error(id)
		}
		ready := &source{view: Conditions{Pair: true, History: true, Marked: true}}
		if reason := creationUnavailable(ready, q); reason != "" {
			t.Error(id, reason)
		}
	}
	if creationUnavailable(s, feature.Question{Command: "artifact.open", Arguments: []byte(`{"target":9}`)}) == "bad artifact" {
		t.Error("accepted invalid input")
	}
}

func TestFileRequestUsesResolvedPair(t *testing.T) {
	if ValidFile("", commit, "") {
		t.Error("empty path")
	}
	cases := []struct {
		view  Conditions
		path  string
		blame bool
	}{
		{Conditions{DetailPending: true, CurrentPath: "p"}, "p", true},
		{Conditions{Module: true, CurrentPath: "p"}, "another", true},
		{Conditions{Module: true, CurrentPath: "p"}, "p", false},
	}
	for _, tc := range cases {
		if _, err := File(cmdexec.Address{}, commit, tc.path, tc.blame).Prepare(&source{view: tc.view}); err != nil {
			t.Error(tc, err)
		}
	}
}

func TestLeavesOriginOnlyForResolvedForegroundReading(t *testing.T) {
	if (Step{LeavesPage: true}).LeavesOrigin(false, "todo.open", "", nil, nil) || !(Step{LeavesPage: true}).LeavesOrigin(true, "other", "", nil, nil) {
		t.Fatal("activation")
	}
	for _, v := range []struct {
		route, mode string
		want        bool
	}{
		{"todo.open", "", true}, {"history.related.open", "", true}, {"identity.search", "new", true}, {"identity.search", "reuse", false}, {"navigation.back", "", true}, {"navigation.forward", "", false}, {"history.main", "", true}, {"other", "", false},
	} {
		got := Step{}.LeavesOrigin(true, v.route, v.mode, func(delta int) bool { return delta == -1 }, func() bool { return true })
		if got != v.want {
			t.Fatal(v, got)
		}
	}
}
