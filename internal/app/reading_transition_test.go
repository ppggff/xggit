package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/workspacenav"
)

func readingFacts(r cmdexec.Result, kind string) []cmdkernel.Effect {
	var out []cmdkernel.Effect
	for _, receipt := range r.Receipts {
		for _, fact := range receipt.Effects {
			if fact.Kind == kind {
				out = append(out, fact)
			}
		}
	}
	return out
}
func TestReadingTransitionRequestedAppliedAndDetachedFacts(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			a, p, wait := readingFixture(t, format)
			readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
			readRun(t, a, wait, "file.view", displayExample{Mode: "source"})
			q := fileSelectionQueue(a)
			for _, tc := range []struct {
				id, args   string
				mode, side int
				raw        string
			}{
				{"file.side", `{"side":"old"}`, 0, 1, "old\n"},
				{"detail.mode", `{"mode":"tree"}`, 1, 1, "old\n"},
				{"file.side", `{"side":"new"}`, 1, 0, "new\n"},
				{"detail.mode", `{"mode":"changes"}`, 0, 0, "new\n"},
			} {
				old, code := readingValue(p), p.fileBody.Model()
				r := a.ExecuteUICommand(a.pageCommandRequest(tc.id, tc.args))
				if r.Status != "accepted" || p.fileBody.Model() != code || p.Mode() != map[string]int{"changes": 0, "tree": 1}[old.Mode] || p.Side() != map[string]int{"new": 0, "old": 1}[old.Side] {
					t.Fatal("request replaced applied content", r)
				}
				state := a.UIState().Repositories[0].Pages[0]
				if len(readingFacts(r, "reading.requested")) != 1 || state.Reading == nil || state.Reading.PendingMode == "" && state.Reading.PendingSide == "" {
					t.Fatal("missing pending state", r, state)
				}
				saved := capturePage(p)
				if saved.Mode != p.Mode() || saved.Side != p.Side() {
					t.Fatal("saved pending request", saved)
				}
				fileSelectionApply(t, q)
				done, _ := a.UICommandResult(r.RequestID)
				facts := readingFacts(done, "reading.applied")
				if done.Status != "completed" || len(facts) != 1 || p.Mode() != tc.mode || p.Side() != tc.side || p.fileBody.Text() != tc.raw || p.detail.Next().Side != nil || p.detail.Next().Mode != nil {
					t.Fatal("publication", done, readingValue(p), p.fileBody.Text())
				}
				if *readingFact.In(facts[0].After) != readingValue(p) || done.Tasks[0].Binding == nil {
					t.Fatal("actual source fact/binding", facts[0], readingValue(p))
				}
				readingFact.In(facts[0].After).Side = "corrupt"
				again, _ := a.UICommandResult(r.RequestID)
				if readingFact.In(readingFacts(again, "reading.applied")[0].After).Side == "corrupt" {
					t.Fatal("aliased fact")
				}
			}
			// The source reader remains selected after changing versions.
			readRun(t, a, wait, "file.view", displayExample{Mode: "source"})
			r := a.ExecuteUICommand(a.pageCommandRequest("file.side", `{"side":"old"}`))
			fileSelectionApply(t, q)
			r, _ = a.UICommandResult(r.RequestID)
			if r.Status != "completed" || p.Preview() != 1 {
				t.Fatal("source view lost", r, p.Preview())
			}
			noop := a.ExecuteUICommand(a.pageCommandRequest("file.side", `{"side":"old"}`))
			if noop.Status != "completed" || len(noop.Tasks) != 0 || len(noop.Receipts) != 0 {
				t.Fatal("no-op reread", noop)
			}
		})
	}
}
func TestReadingTransitionFailureRetainsLastSuccessfulContent(t *testing.T) {
	for _, id := range []string{"detail.mode", "file.side"} {
		t.Run(id, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
			oldCode, oldRaw := p.fileBody.Model(), p.fileBody.Text()
			args := `{"mode":"tree"}`
			if id == "file.side" {
				{
					updatedComparison := p.Comparison()
					updatedComparison.Old = strings.Repeat("f", 40)
					p.installPageState(p.WithComparison(updatedComparison))
				}
				args = `{"side":"old"}`
			} else {
				{
					updatedComparison := p.Comparison()
					updatedComparison.New = strings.Repeat("f", 40)
					p.installPageState(p.WithComparison(updatedComparison))
				}
			}
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest(id, args))
			fileSelectionApply(t, q)
			r, _ = a.UICommandResult(r.RequestID)
			if r.Status != "failed" || p.fileBody.Model() != oldCode || p.fileBody.Text() != oldRaw || p.Mode() != 0 || p.Side() != 0 || p.detail.Next().Side != nil || p.detail.Next().Mode != nil || len(readingFacts(r, "reading.applied")) != 0 || len(readingFacts(r, "reading.failed")) != 1 {
				t.Fatal("failed request published", r, readingValue(p))
			}
		})
	}
}
func TestReadingTransitionCancellationStaleAndBackground(t *testing.T) {
	for _, id := range []string{"detail.mode", "file.side"} {
		for _, change := range []string{"cancel", "scope", "context", "selection", "closed", "background"} {
			t.Run(id+"/"+change, func(t *testing.T) {
				a, p, wait := readingFixture(t)
				readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
				q := fileSelectionQueue(a)
				args := `{"mode":"tree"}`
				if id == "file.side" {
					args = `{"side":"old"}`
				}
				r := a.ExecuteUICommand(a.pageCommandRequest(id, args))
				oldCode := p.fileBody.Model()
				switch change {
				case "cancel":
					if id == "file.side" {
						p.fileJob.Stop()
					} else {
						p.detailJob.Stop()
					}
				case "scope":
					p.installPageState(p.WithScope("staged"))
				case "context":
					p.fileBody = p.fileBody.WithFull(!p.fileBody.Full())
				case "selection":
					p.timeline = p.timeline.Clearing()
				case "closed":
					a.current().pages = workspacenav.Tabs[*page]{}
				case "background":
					a.current().pages.Append(newPage(p.repo, "foreground", "tag"))
					a.current().pages.SelectAt(1)
				}
				fileSelectionApply(t, q)
				done, _ := a.UICommandResult(r.RequestID)
				if change == "background" {
					if done.Status != "completed" || a.current().pages.Index() != 1 || len(readingFacts(done, "reading.applied")) != 1 {
						t.Fatal(done)
					}
				} else if done.Status != "canceled" || p.fileBody.Model() != oldCode || len(readingFacts(done, "reading.applied")) != 0 {
					t.Fatal("stale publication", done)
				}
				if p.detail.Next().Side != nil || p.detail.Next().Mode != nil {
					t.Fatal("orphan pending request")
				}
			})
		}
	}
}
func TestReadingTransitionRestoreAppliedAndPendingWithoutReplay(t *testing.T) {
	for _, pending := range []bool{false, true} {
		t.Run(map[bool]string{false: "applied", true: "pending"}[pending], func(t *testing.T) {
			a, p, wait := readingFixture(t)
			readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
			readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
			readRun(t, a, wait, "file.side", displayExample{Side: "old"})
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted detail draft"))
			q := fileSelectionQueue(a)
			if pending {
				a.ExecuteUICommand(a.pageCommandRequest("file.side", `{"side":"new"}`))
			}
			data, _ := json.Marshal(capturePage(p))
			var saved savedPage
			json.Unmarshal(data, &saved)
			if saved.Mode != 1 || saved.Side != 1 {
				t.Fatal("saved target instead of applied", saved.Mode, saved.Side)
			}
			if pending {
				p.fileJob.Stop()
				fileSelectionApply(t, q)
			}
			b := &App{prefs: defaults()}
			dest := newPage(p.repo, "restored", "history")
			owner := &session{repo: p.repo, pages: workspacenav.Of(dest)}
			b.sessions = workspacenav.Of(owner)
			rq := fileSelectionQueue(b)
			dest.awaitRestore(&saved)
			b.readRestoredPage(owner, dest)
			for dest.primaryJob.Busy || dest.detailJob.Busy || dest.fileJob.Busy {
				fileSelectionApply(t, rq)
			}
			if dest.Mode() != 1 || dest.Side() != 1 || dest.CurrentPath() != "other.txt" || string(dest.fileBody.Raw()) != "old\n" || dest.timeline.Draft().Text() != p.timeline.Draft().Text() || b.commands.Count() != 0 || dest.detail.Next().Side != nil || dest.detail.Next().Mode != nil {
				t.Fatal("restore lost reading/replayed request", readingValue(dest))
			}
			owner.stop()
			if b.bindingFactory != nil {
				b.bindingFactory.Close()
			}
		})
	}
}
func TestReadingTransitionExplicitOwnerAndValidation(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	owner := a.current()
	other := newPage(p.repo, "foreground", "tag")
	owner.pages.Append(other)
	owner.pages.SelectAt(1)
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("file.side", string(cmdexec.EncodeArgs(displayExample{Side: "old", Page: p.ID()}))))
	fileSelectionApply(t, q)
	r, _ = a.UICommandResult(r.RequestID)
	if r.Status != "completed" || p.Side() != 1 || owner.current() != other {
		t.Fatal("explicit owner/focus", r)
	}
	before := viewerFingerprint(t, p.repo.Path)
	for _, args := range []string{`{"side":"ours"}`, `{"side":"bogus"}`, `{"side":"old","page":"closed"}`} {
		r := a.ExecuteUICommand(a.pageCommandRequest("file.side", args))
		if r.Status != "rejected" {
			t.Fatal("invalid target admitted", r)
		}
	}
	if !reflect.DeepEqual(before, viewerFingerprint(t, p.repo.Path)) {
		t.Fatal("read changed repository")
	}
}
func TestReadingTransitionRenameOldPathAndMissingConflictStage(t *testing.T) {
	a, p, wait := readingFixture(t)
	if err := os.Rename(filepath.Join(p.repo.Path, "other.txt"), filepath.Join(p.repo.Path, "renamed.txt")); err != nil {
		t.Fatal(err)
	}
	creationGit(t, p.repo.Path, "add", ".")
	creationGit(t, p.repo.Path, "commit", "-m", "Rename")
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	query := "Rename"
	readRun(t, a, wait, "history.search", historyMenuInput{Query: &query, Kind: "message"})
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "renamed.txt"})
	r := readRun(t, a, wait, "file.side", displayExample{Side: "old"})
	fact := readingFacts(r, "reading.applied")[0]
	if p.SourcePath() != "other.txt" || p.fileBody.Text() != "new\n" || readingFact.In(fact.After).SourcePath != p.SourcePath() {
		t.Fatal("rename source", fact, readingValue(p))
	}
	// A nonexistent conflict stage is a successful, explicit placeholder,
	// unlike a failed object read. No old code may survive that publication.
	p.installPageState(p.WithKind("working").WithScope("conflicts"))
	p.installPageState(p.WithSide(0))
	{
		updatedFile := p.File()
		updatedFile.Path = "absent.txt"
		p.installPageState(p.WithFile(updatedFile))
	}
	p.installPageState(p.WithPath(p.File().Path))
	r = readRun(t, a, wait, "file.side", displayExample{Side: "base"})
	if p.Side() != 1 || p.hasSource() || p.fileBody.Loaded() || !strings.Contains(p.info.Notice(), "不存在所选版本") || readingFact.In(readingFacts(r, "reading.applied")[0].After).SourceRevision != "STAGE1" {
		t.Fatal("missing stage stale content", r, p.info.Notice())
	}
}
