package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestDiagramModesCommandAndFileScopedRestore(t *testing.T) {
	a, _, p := operationFixture(t)
	const source = "# Diagrams\n\n```mermaid\ngraph LR\n A --> B\n```\n\n```mermaid\ngraph LR\n C --> D\n```\n"
	p.installPageState(p.WithPath("README.md"))
	p.installPageState(p.WithRevision(strings.Repeat("a", 40)))
	p.fileBody = p.fileBody.WithRaw([]byte(source))
	p.fileBody = p.fileBody.WithOutline(parsedMarkdownTOC(source))
	installMarkdownViewFixture(p)
	p.installPageState(p.WithPreview(2))
	d := markdownUIState(p).Diagrams[0]
	r := a.invokeReadingPresentation(p, "markdown.diagram", "test", focusExample{Target: fmt.Sprint(d.Index), Revision: d.Key, Mode: "source"})
	if r.Status != "completed" || len(r.Receipts) != 1 || markdownUIState(p).Diagrams[0].Mode != "source" || markdownUIState(p).Diagrams[1].Mode != "graph" {
		t.Fatal(r, markdownUIState(p))
	}
	data, _ := json.Marshal(capturePage(p))
	var saved savedPage
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	q := newPage(p.repo, "history", "history")
	q.installPageState(q.WithPath(p.CurrentPath()))
	q.installPageState(q.WithRevision(p.SourceRevision()))
	q.fileBody = q.fileBody.WithOutline(parsedMarkdownTOC(source))
	installMarkdownViewFixture(q)
	q.detail.PendingDetail = q.detail.KeepReading(&saved)
	before := a.commands.Len()
	restoreReadingPreview(q)
	if markdownUIState(q).Diagrams[0].Mode != "source" || a.commands.Len() != before {
		t.Fatal("diagram restore lost mode or replayed command")
	}
	changed := strings.ReplaceAll(source, "A --> B", "A --> X")
	q.fileBody = q.fileBody.WithOutline(parsedMarkdownTOC(changed))
	q.detail.PendingDetail = q.detail.KeepReading(&saved)
	restoreReadingPreview(q)
	if markdownUIState(q).Diagrams[0].Mode != "graph" {
		t.Fatal("mode applied to replaced block")
	}
	bad := a.invokeReadingPresentation(p, "markdown.diagram", "test", focusExample{Target: fmt.Sprint(d.Index), Revision: "old", Mode: "graph"})
	if bad.Status != "rejected" || markdownUIState(p).Diagrams[0].Mode != "source" {
		t.Fatal("stale block changed mode", bad)
	}
	setFileIdentity(p, gitread.File{Path: "other.md"})
	if len(p.fileBody.Diagrams()) != 0 {
		t.Fatal("diagram modes leaked to another file")
	}
}

func TestControlledPopoverDismissalsUseCommands(t *testing.T) {
	for _, panel := range []string{"activity", "search-records"} {
		t.Run(panel, func(t *testing.T) {
			a, s, p := operationFixture(t)
			tt := ui.NewTester(func(c *ui.Context) {
				if panel == "activity" {
					a.titleBarView(c, 1000)
				} else {
					a.historyView(c, s, p)
				}
			}, 1000, 500)
			label := "活动与最近浏览"
			if panel == "search-records" {
				label = "搜索记录与收藏"
			}
			opened := func() bool {
				if panel == "activity" {
					return a.activity.State.Open()
				}
				return p.searchPanel.Open()
			}
			for _, escape := range []bool{false, true} {
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				settleKeyboard(tt)
				if !opened() {
					t.Fatal("did not open", a.error)
				}
				before := a.commands.Len()
				if escape {
					tt.Key(0, ui.KeyEscape)
				} else {
					tt.ClickAt(990, 450)
				}
				settleKeyboard(tt)
				if opened() || a.commands.Len() != before+1 {
					t.Fatal("dismiss bypassed command", panel, opened(), a.commands.RequestIDs(), a.error)
				}
				r, _ := a.UICommandResult(a.commands.LatestID())
				if len(r.Receipts) == 0 {
					t.Fatal("no close receipt", r)
				}
			}
		})
	}
}

func TestSearchReplayDismissesOnlyAfterActualSuccess(t *testing.T) {
	for _, mode := range []string{"success", "failed", "canceled", "reopened", "reopened-restored-inputs", "edited", "edited-reverted", "closed-source", "recording-disabled"} {
		t.Run(mode, func(t *testing.T) {
			a, p, queue := historyReadFixture(t)
			s := a.current()
			v := search.Record{ID: "record", Worktree: p.repo.Path, Mode: "history", Query: gitread.Query{Tips: []string{p.repo.Head}, Kind: "提交信息", Text: ""}}
			if mode == "failed" {
				v.Query.Text = "["
				v.Query.Regexp = true
			}
			a.prefs.Searches = map[string][]search.Record{recordKey(p.repo): {v}}
			p.searchPanel = p.searchPanel.Showing(true)
			if mode == "recording-disabled" {
				a.operationStore().SetEnabled(false)
			}
			r := a.invokePageCommandResult("search.replay", s, p, actionExample{Target: v.ID})
			if r.Status != "accepted" || !p.searchPanel.Open() {
				t.Fatal("admission closed source", r, a.error)
			}
			destination := s.current()
			switch mode {
			case "canceled":
				a.ExecuteUICommand(a.pageCommandRequest("task.cancel", string(cmdexec.EncodeArgs(jobExample{Job: "history", Repository: a.repositoryCommandKey(s), Page: destination.ID(), Generation: fmt.Sprint(destination.primaryJob.Seq)}))))
			case "reopened", "reopened-restored-inputs":
				a.invokeReadingPresentation(p, "layout.panel", "test", focusExample{Panel: "search-records", Visible: cmdexec.Bool(false)})
				a.invokeReadingPresentation(p, "layout.panel", "test", focusExample{Panel: "search-records", Visible: cmdexec.Bool(true)})
				if mode == "reopened-restored-inputs" {
					applyInputs(p, captureInputs(p))
				}
			case "edited":
				a.invokeReadingPresentation(p, "search.input", "test", focusExample{Target: "search-records", Query: cmdexec.Text("later")})
			case "edited-reverted":
				a.invokeReadingPresentation(p, "search.input", "test", focusExample{Target: "search-records", Query: cmdexec.Text("later")})
				a.invokeReadingPresentation(p, "search.input", "test", focusExample{Target: "search-records", Query: cmdexec.Text("")})
			case "closed-source":
				s.pages = workspacenav.Restore(s.pages.Snapshot()[1:], 0)
				delete(s.workPages, p.repo.Path)
			}
			done := finishHistorySelection(t, a, queue, r)
			wantClosed := mode == "success" || mode == "recording-disabled"
			if p.searchPanel.Open() == wantClosed {
				t.Fatal("wrong source panel state", mode, done.Status, a.error)
			}
			if wantClosed && done.Status != "completed" {
				t.Fatal(done)
			}
			closed := false
			for _, receipt := range done.Receipts {
				for _, effect := range receipt.Effects {
					if effect.Kind == "panel.closed" && feature.PresentationFact.In(effect.After) != nil && feature.PresentationFact.In(effect.After).Field == "search-records" {
						closed = true
					}
				}
			}
			if closed != wantClosed {
				t.Fatal("close fact did not match", mode, done.Receipts)
			}
		})
	}
}

// Preserve the stable page command path while returning its execution to tests.
func (a *App) invokePageCommandResult(id string, s *session, p *page, args actionExample) cmdexec.Result {
	args.Repository = a.repositoryCommandKey(s)
	args.Page = p.ID()
	return a.invokeCommand(id, "test", args)
}
