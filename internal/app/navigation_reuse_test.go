package app

import (
	"encoding/json"
	"testing"

	"xggit/internal/automation"
	"xggit/internal/sourceread"
)

// Install the same dormant snapshot as session restoration, leaving the
// foreground reader live so no lifecycle tick can preload the main page.
func dormantMain(t *testing.T, a *App, main *page) *page {
	t.Helper()
	s := a.current()
	reader := s.current()
	if reader == main {
		t.Fatal("missing foreground reader")
	}
	saved := capturePage(main)
	p := newPage(s.repo, saved.Title, saved.Kind)
	applyPageInputs(p, saved)
	p.restore = &saved
	s.installSourcePages([]*page{p, reader}, 1, map[string]*page{})
	a.maintainPageRestores()
	if p.restore == nil || p.historyJob.busy {
		t.Fatal("inactive main was preloaded")
	}
	return p
}

func TestLocationFromRestoredReader(t *testing.T) {
	for _, target := range []string{"latest", "HEAD", "HEAD~1", "outside", "missing", "switch", "cancel"} {
		t.Run(target, func(t *testing.T) {
			a, p, wait := collaborationFixture(t)
			readRun(t, a, wait, "history.filters.clear", uiCommandArgs{})
			if target == "latest" || target == "outside" {
				readRun(t, a, wait, "history.search", uiCommandArgs{Query: uiText("First"), Kind: "message"})
			}
			readRun(t, a, wait, "file.blame", uiCommandArgs{Path: "README.md"})
			s := a.current()
			reader := s.current()
			main := dormantMain(t, a, p)
			snapshot := main.restore
			command, arg := "history.locate", target
			switch target {
			case "latest":
				command, arg = "history.latest", ""
			case "outside", "switch", "cancel":
				arg = "HEAD"
			}
			pending := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, Source: "automation", ID: command, Arguments: commandArguments(uiCommandArgs{Repository: a.repositoryCommandKey(s), Page: reader.id, Target: arg})})
			if pending.Status != "accepted" {
				t.Fatal(pending.Status, pending.Error)
			}
			if target == "switch" || target == "cancel" {
				if target == "switch" {
					readRun(t, a, wait, "todo.open", uiCommandArgs{})
				} else {
					request := a.jobCancelRequest(&reader.locationJob)
					if request == nil {
						t.Fatal("missing location cancel")
					}
					a.cancelTaskFromUI(request)
				}
				current := s.current()
				got := wait(pending)
				if got.Status == "completed" || s.current() != current || current == main || main.restore != snapshot || main.primaryReady {
					t.Fatal("late location took over restored page", got.Status, got.Error)
				}
				return
			}
			got := wait(pending)
			if target == "missing" {
				if got.Error == nil || s.current() != reader || main.restore != snapshot {
					t.Fatal("failed navigation changed saved page", got.Error)
				}
				return
			}
			if got.Error != nil {
				t.Fatal(got.Error)
			}
			if target == "outside" {
				if s.current().kind != "revision" || s.current().commit.Subject() != "Second" || main.restore != snapshot || main.query.Text != "First" {
					t.Fatal("outside location lost saved scope", s.current().kind, main.query)
				}
				return
			}
			want := "First"
			if target == "HEAD" {
				want = "Second"
			}
			if s.current() != main || !main.primaryReady || main.restore != nil || main.restoreReading != nil || main.commit.Subject() != want || main.selected.Len() != 1 || s.pages.Len() != 2 {
				t.Fatalf("wrong restored selection: %s, ready %v, %s", s.current().kind, main.primaryReady, main.commit.Subject())
			}
			if target == "latest" && main.query.Text != "First" {
				t.Fatal("lost saved filter", main.query)
			}
			a.maintainPageRestores()
			if main.historyJob.busy || pageSnapshot(main).Commit != main.commit.OID {
				t.Fatal("replayed old selection")
			}
		})
	}
}

func TestCLIShowReusesExactReadingTarget(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	s := a.current()
	repo := a.collaborationSpace(s)
	b, err := a.cliSourceBinding(repo)
	if err != nil {
		t.Fatal(err)
	}
	open := func(g automation.GitRequest) *page {
		t.Helper()
		ref := a.rememberCLISource(req.Instance, cliSourcePlan{repository: repo, binding: b}, &sourceread.Reference{Target: sourceread.Target{GitRequest: g}})
		id := cliUIOperationID(cliUICall(t, a, req, "show", automation.UIRequest{Target: ref, View: cliUIViewFor(t, a, req).View}, ""))
		result, ok := a.UICommandResult(id)
		if !ok {
			t.Fatal("missing operation")
		}
		if r := wait(result); r.Error != nil {
			t.Fatal(g, r.Error)
		}
		var out cliShowProjection
		if err := json.Unmarshal(cliUICall(t, a, req, "result", automation.UIRequest{Operation: id}, ""), &out); err != nil || out.Status != "arrived" || out.Page != s.current().id {
			t.Fatalf("wrong arrival: %+v, %v", out, err)
		}
		return s.current()
	}
	head := p.repo.Head
	parent := p.commit.Parents[0]
	file := automation.GitRequest{Version: "head", Path: "README.md"}
	source := open(file)
	count := s.pages.Len()
	file.Start, file.End = 3, 3
	if open(file) != source || s.pages.Len() != count {
		t.Fatal("line jump duplicated source")
	}
	pos := source.bodyReadingVersion
	if pos == 0 || bodyReaderViewForTest(t, source, "source").Cursor.Line != 2 {
		t.Fatal("missing reveal")
	}
	file = automation.GitRequest{Old: head, New: head, Path: file.Path}
	readRun(t, a, wait, "page.activate", uiCommandArgs{Page: p.id})
	if open(file) != source || source.bodyReadingVersion != pos || s.pages.Len() != count {
		t.Fatal("reopen reset reading")
	}
	readRun(t, a, wait, "page.activate", uiCommandArgs{Page: p.id})
	readRun(t, a, wait, "code.search", uiCommandArgs{Query: uiText("e")})
	readRun(t, a, wait, "search.select", uiCommandArgs{Path: "README.md", Line: "1"})
	readRun(t, a, wait, "search.open", uiCommandArgs{})
	if s.current() != source || bodyReaderViewForTest(t, source, "source").Cursor.Line != 0 {
		t.Fatal("UI search did not reuse CLI source")
	}
	first := open(automation.GitRequest{Old: parent, New: parent, Path: file.Path})
	if first == source || open(file) != source {
		t.Fatal("different revisions were merged")
	}
	file.Path = "deep/nested/你好 file.go"
	other := open(file)
	if other == source || open(file) != other {
		t.Fatal("incorrect path reuse")
	}
	diff := automation.GitRequest{Old: parent, New: head, Path: "README.md"}
	d := open(diff)
	if d == source || open(diff) != d {
		t.Fatal("incorrect comparison reuse")
	}
	diff.Start, diff.End, diff.Side = 1, 1, "new"
	if open(diff) != d || d.bodyReadingVersion == 0 {
		t.Fatal("diff line did not reuse page")
	}
	diff.Start, diff.End, diff.Side = 0, 0, "old"
	if old := open(diff); old == d || cliDisplayedTarget(old).Side != "old" || open(diff) != old || cliDisplayedTarget(old).Version != parent {
		t.Fatal("diff side ignored")
	}
	diff.Side = ""
	diff.Path = "other.txt"
	otherDiff := open(diff)
	if otherDiff == d || open(diff) != otherDiff {
		t.Fatal("comparison ignored file")
	}
	list := open(automation.GitRequest{Old: parent, New: head})
	if len(list.files) != 2 || list == otherDiff || list == d {
		t.Fatal("comparison list reused a subset")
	}
	diff.Old, diff.New = diff.New, diff.Old
	if open(diff) == otherDiff {
		t.Fatal("comparison ignored direction")
	}
}

func TestRestoredBlameReportsReadyBeforeLocation(t *testing.T) {
	a, main, wait, req, _ := cliUIFixture(t)
	readRun(t, a, wait, "file.blame", uiCommandArgs{Path: "README.md"})
	s := a.current()
	saved := capturePage(s.current())
	saved.BlameLine = 3
	reader := newPage(s.repo, saved.Title, saved.Kind)
	applyPageInputs(reader, saved)
	reader.restore = &saved
	s.installSourcePages([]*page{main, reader}, 1, map[string]*page{})
	queue := fileSelectionQueue(a)
	main = dormantMain(t, a, main)
	if v := cliUIViewFor(t, a, req); v.Readiness != "loading" {
		t.Fatal("early readiness", v.Readiness)
	}
	for reader.historyJob.busy {
		fileSelectionApply(t, queue)
	}
	v := cliUIViewFor(t, a, req)
	if v.Readiness != "ready" || selectedBlameLine(reader) != 3 || main.restore == nil || reader.restoreReading != nil {
		t.Fatal(v.Readiness, v.Reason, selectedBlameLine(reader), reader.historyJob.err)
	}
	readRun(t, a, waitReadQueue(a, queue, t), "history.latest", uiCommandArgs{})
	if s.current() != main || main.commit.Subject() != "Second" {
		t.Fatal("could not navigate from restored blame")
	}
}
