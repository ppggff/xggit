package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/historycommand"
	"xggit/internal/historyui"
	"xggit/internal/historyview"
	"xggit/internal/stdwidgets"
	"xggit/internal/viewui"
)

func TestHistoryReadonlyRendererPublishesActualSelectionAndRejectsForgedAck(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.search", cmdexec.Args{Query: cmdexec.Text(""), Kind: "message"})
	s := a.current()
	runtime := historyui.New()
	var failure error
	tt := ui.NewTester(func(c *ui.Context) {
		frame := a.projectHistory(c, s, p)
		bridge, commands := a.bindHistoryCommands(frame)
		report := runtime.Render(c, frame.model, commands)
		if err := a.consumeHistoryReport(frame, bridge, report); err != nil {
			failure = err
		}
	}, 1100, 700)
	target := p.timeline.Graph().Rows[p.timeline.Visible()-1].Commit
	roots := len(a.commands.order)
	if err := clickCommitTitle(tt, target.Subject(), 0, false); err != nil {
		t.Fatal(err)
	}
	if failure != nil {
		t.Fatal(failure)
	}
	if !p.timeline.Selected().Has(target.OID) || p.timeline.Selected().Len() != 1 || p.commit.OID != target.OID || len(a.commands.order) != roots+1 {
		t.Fatalf("native candidate did not publish actual business selection: target=%s selected=%v commit=%s roots=%d/%d", target.OID, p.timeline.Selected().Len(), p.commit.OID, len(a.commands.order), roots)
	}
	result := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	result = wait(result)
	if result.CommandID != "history.select" || result.Status != "completed" || len(presentationFacts(result, "history.selection.applied")) != 1 {
		t.Fatal("selection lost real execution facts", result.Status)
	}
	var frame historyFrame
	_ = ui.NewTester(func(c *ui.Context) { frame = a.projectHistory(c, s, p) }, 1100, 700)
	bridge, _ := a.bindHistoryCommands(frame)
	proposal := historyview.Selection{Sequence: 7, Projection: historyProjectionToken(p), Base: historySelectionToken(p), Mode: "clear"}
	forged := historycommand.SelectionResult{Sequence: 7, Accepted: true, RequestID: result.RequestID, Proposal: cmdkernel.Key(proposal)}
	if bridge.selectionAcknowledged(proposal, forged) == nil {
		t.Fatal("unissued UI summary substituted for actual receipt")
	}
	if a.verifyHistoryMenuResult(frame, historycommand.Result{Status: "completed", RequestID: result.RequestID}) {
		t.Fatal("unissued menu completion accepted")
	}
}

func TestHistoryNativeCheckboxPendingGestureCannotReplaceNewAppliedValue(t *testing.T) {
	for _, field := range []string{"only", "follow"} {
		t.Run(field, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			s := a.current()
			p.kind = "file"
			{
				nextQuery := p.timeline.Query()
				nextQuery.Path = "README.md"
				p.timeline = p.timeline.WithQuery(nextQuery)
			}
			{
				nextQuery := p.timeline.Query()
				nextQuery.Path = "README.md"
				p.timeline = p.timeline.WithQuery(nextQuery)
			}
			p.onlyFile = false
			p.timeline = p.timeline.WithFollow(false)
			tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 700)
			label := "详情仅看此文件"
			args := cmdexec.Args{OnlyFile: cmdexec.Bool(true)}
			if field == "follow" {
				label = "追溯改名前的历史"
				args = cmdexec.Args{Follow: cmdexec.Bool(true)}
			}
			rect, ok := tt.Find(label)
			if !ok {
				t.Fatal("missing switch")
			}
			x, y := rect.X+rect.W/2, rect.Y+rect.H/2
			tt.Press(x, y)
			readRun(t, a, wait, "file.history.configure", args)
			roots := len(a.commands.order)
			tt.Release(x, y)
			if len(a.commands.order) != roots || field == "only" && !p.onlyFile || field == "follow" && !p.timeline.Follow() {
				t.Fatal("pending gesture overwrote later applied value", a.error, p.onlyFile, p.timeline.Follow(), len(a.commands.order)-roots)
			}
		})
	}
}

func TestHistoryFrozenMenuCannotCopyFromLaterSelectionOrReplacement(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(map[bool]string{false: "selection", true: "page"}[replace], func(t *testing.T) {
			a, p, wait := readingFixture(t)
			readRun(t, a, wait, "history.search", cmdexec.Args{Query: cmdexec.Text("")})
			s := a.current()
			tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, s.current()) }, 1100, 700)
			original := p.timeline.Graph().Rows[p.timeline.Visible()-1].Commit
			if err := clickCommitTitle(tt, original.Subject(), 0, true); err != nil {
				t.Fatal(err)
			}
			if len(tt.Menu()) == 0 {
				t.Fatal("no actual original menu")
			}
			if replace {
				next := newPage(p.repo, "replacement", "history")
				next.timeline = next.timeline.WithCommits(p.timeline.Commits())
				next.timeline = next.timeline.WithGraph(p.timeline.Graph())
				s.pages.Replace(0, next)
			} else {
				readRun(t, a, wait, "history.select", cmdexec.Args{Mode: "replace", Commits: []string{p.timeline.VisibleID(0)}})
			}
			roots := len(a.commands.order)
			if err := tt.ChooseMenuItem("复制完整 hash"); err != nil {
				t.Fatal(err)
			}
			if len(a.commands.order) != roots || tt.Clipboard() != "" {
				t.Fatal("original menu retargeted later owner/selection", a.error)
			}
		})
	}
}
func TestHistoryExplicitArtifactRowUsesFrozenLoadedCommit(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.search", cmdexec.Args{Query: cmdexec.Text("")})
	s := a.current()
	target := p.timeline.Graph().Rows[p.timeline.Visible()-1].Commit
	if p.commit.OID == target.OID {
		t.Fatal("fixture needs independent current comparison")
	}
	before := len(a.commands.order)
	r := a.ExecuteUICommand(a.pageCommandRequest("artifact.open", string(cmdexec.EncodeArgs(cmdexec.Args{Repository: a.repositoryCommandKey(s), Page: p.id, Kind: "patch", Target: target.OID}))))
	if r.Error != nil {
		t.Fatal(r.Error)
	}
	artifact := s.current()
	if artifact == p || artifact.commit.OID != target.OID || artifact.Comparison.New != target.OID || artifact.Comparison.Old != p.repo.EmptyTree || artifact.fileBody.ArtifactKind() != "mail-patch" {
		t.Fatal("row artifact used ambient comparison", artifact.Comparison, artifact.commit.OID, r.Error)
	}
	r = wait(r)
	if lifecycleOf(a.commands.executions[r.RequestID]).artifact != nil {
		t.Fatal("terminal artifact execution retained frozen repository source")
	}
	if r.Status != "completed" || r.Target.Revision != target.OID || len(artifact.fileBody.Raw()) == 0 || len(a.commands.order) != before+1 {
		t.Fatal("actual artifact facts/payload missing", r.Status, r.Error)
	}
	roots := len(a.commands.order)
	if rejected := a.ExecuteUICommand(a.pageCommandRequest("artifact.open", string(cmdexec.EncodeArgs(cmdexec.Args{Page: p.id, Kind: "diff", Target: "missing"})))); rejected.Status != "rejected" || len(a.commands.order) != roots {
		t.Fatal("missing row acquired root")
	}
}

func TestHistoryHoverModifierGatesActualMessageRenderer(t *testing.T) {
	for _, policy := range []string{"always", "shift", "alt"} {
		t.Run(policy, func(t *testing.T) {
			a, s, p := selectionFixture(t, 2, 40)
			a.refreshTheme()
			tt := ui.NewTester(func(c *ui.Context) { viewui.ConfigureHover(c, policy); a.historyView(c, s, p) }, 1100, 700)
			rect, ok := tt.Find(p.timeline.Commits()[0].Subject())
			if !ok {
				t.Fatal("missing subject")
			}
			tt.Move(rect.X+3, rect.Y+3)
			tt.Advance(time.Second)
			if tt.HasText("提交信息浮层") != (policy == "always") {
				t.Fatal("original modifier policy lost")
			}
			if policy != "always" {
				required, wrong := ui.Shift, ui.Alt
				if policy == "alt" {
					required, wrong = ui.Alt, ui.Shift
				}
				tt.HoldModifiers(wrong)
				tt.Advance(time.Second)
				if tt.HasText("提交信息浮层") {
					t.Fatal("wrong modifier opened actual message")
				}
				tt.HoldModifiers(required)
				tt.Advance(time.Second)
				if !tt.HasText("提交信息浮层") {
					t.Fatal("required modifier did not open actual message")
				}
				tt.HoldModifiers(0)
				if tt.HasText("提交信息浮层") {
					t.Fatal("modifier release retained actual message")
				}
			}
		})
	}
}

func TestHistorySnapshotCapturesFinalLayoutBeforeAnotherFrame(t *testing.T) {
	a, s, p := selectionFixture(t, 100, 40)
	a.refreshTheme()
	p.revealHistoryRow(70, ui.Start)
	_ = ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 500)
	pose, ok := a.historyUI.Reading(a.historyScene(s, p))
	if !ok || pose.Reading.Position.Row < 50 {
		t.Fatal("counterexample did not reach final native reveal", pose.Reading.Position)
	}
	// A pending read changes command admission, but leaves the displayed rows
	// and their final native reading valid until actual row installation.
	p.primaryJob.Seq++
	frozen := capturePage(p)
	copyPage := *p
	copyPage.timeline = copyPage.timeline.WithPosition(stdwidgets.ListPosition{Row: 3})
	if captureReading(&copyPage).History.Row != 3 {
		t.Fatal("detached page copy consumed another native owner")
	}
	if frozen.Reading.History != pose.Reading.Position || frozen.TopCommit != p.timeline.VisibleID(pose.Reading.Position.Row) {
		t.Fatal("snapshot before next paint saved pre-layout position", frozen.Reading.History, pose.Reading.Position, frozen.TopCommit)
	}
	p.restoreHistoryPosition(stdwidgets.ListPosition{Row: 5, Offset: 2})
	if captureReading(p).History.Row != 5 {
		t.Fatal("stale native pose overwrote newer snapshot install")
	}
}

func TestHistoryEmptyNativeFrameCannotReplacePendingSnapshotPosition(t *testing.T) {
	a, s, p := selectionFixture(t, 0, 40)
	a.refreshTheme()
	saved := savedPage{Reading: &pageReading{History: stdwidgets.ListPosition{Row: 80, Offset: 3}, GraphX: 200}}
	applyPageInputs(p, saved)
	p.primary.begin(primaryTarget{saved: &saved, unverified: true}, p.primaryJob.Seq)
	_ = ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 500)
	snapshot := capturePage(p)
	if snapshot.Reading.History.Row != 80 || snapshot.Reading.History.Offset != 3 || snapshot.Reading.GraphX != 200 || len(a.commands.order) != 0 {
		t.Fatal("empty pending restore lost original viewport", snapshot.Reading)
	}
}

func TestHistoryQueryResetAdvancesNativeGraphReadingVersion(t *testing.T) {
	a, p, wait := readingFixture(t)
	version := p.historyGraphReadingVersion
	readRun(t, a, wait, "history.search", cmdexec.Args{Query: cmdexec.Text("")})
	if p.historyGraphReadingVersion <= version || p.timeline.GraphX() != 0 {
		t.Fatal("actual query reset did not revoke old native graph position")
	}
}

func TestHistoryLeavingModulePreservesFinalNativePosition(t *testing.T) {
	a, s, p := selectionFixture(t, 100, 40)
	a.refreshTheme()
	other := newPage(p.repo, "outside", "artifact")
	s.pages.Append(other)
	p.revealHistoryRow(70, ui.Start)
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginWorkspaceFrame()
		if s.current() == p {
			a.historyView(c, s, p)
		} else {
			ui.Text(c, "outside")
		}
		a.endWorkspaceFrame(c)
	}, 1100, 500)
	original, ok := a.historyUI.Reading(a.historyScene(s, p))
	if !ok || original.Reading.Position.Row < 50 {
		t.Fatal("counterexample did not reveal native list")
	}
	result := a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Args{Page: other.id}))))
	if result.Status != "completed" {
		t.Fatal(result)
	}
	tt.Frame()
	if _, live := a.historyUI.Reading(a.historyScene(s, p)); live {
		t.Fatal("absent native pane not released")
	}
	saved := capturePage(p)
	if saved.Reading.History != original.Reading.Position {
		t.Fatal("module leave discarded final native viewport", saved.Reading.History, original.Reading.Position)
	}
	result = a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Args{Page: p.id}))))
	if result.Status != "completed" {
		t.Fatal(result)
	}
	tt.Frame()
	restored, _ := a.historyUI.Reading(a.historyScene(s, p))
	if restored.Reading.Position != original.Reading.Position {
		t.Fatal("recreated native pane lost original position", restored.Reading.Position)
	}
}

func TestHistoryScrollAcrossRowBoundaryKeepsFinalReadingWithoutNotice(t *testing.T) {
	a, s, p := selectionFixture(t, 100, 40)
	a.refreshTheme()
	p.revealHistoryRow(55, ui.Start)
	tt := ui.NewTester(a.view, 1100, 700)
	settleKeyboard(tt)
	area, ok := tt.Find("历史列表")
	if !ok {
		t.Fatal("missing history list")
	}
	before, ok := a.historyUI.Reading(a.historyScene(s, p))
	if !ok || before.Reading.Position.Row != 55 {
		t.Fatal("test did not reveal original row", before.Reading.Position)
	}
	roots := len(a.commands.order)
	tt.Scroll(area.X+area.W/2, area.Y+area.H/2, 0, -21)
	after, ok := a.historyUI.Reading(a.historyScene(s, p))
	if !ok || after.Reading.Position.Row >= before.Reading.Position.Row || after.Reading.Position.Offset < 0 {
		t.Fatal("list did not settle at previous row", after.Reading.Position)
	}
	saved := capturePage(p)
	if saved.Reading.History != after.Reading.Position || saved.TopCommit != p.timeline.VisibleID(after.Reading.Position.Row) {
		t.Fatal("snapshot did not keep final reading anchor", saved.Reading.History, saved.TopCommit)
	}
	if a.error != "" || a.UIState().Notifications.Count != 0 || len(a.commands.order) != roots {
		t.Fatal("scroll generated a notice or semantic operation", a.error, a.UIState().Notifications)
	}
}

func TestHistoryTransientReadingDoesNotBlockOriginalSelection(t *testing.T) {
	a, s, p := selectionFixture(t, 100, 40)
	p.timeline = p.timeline.WithPosition(stdwidgets.ListPosition{Row: 3, Offset: 7})
	var frame historyFrame
	_ = ui.NewTester(func(c *ui.Context) { frame = a.projectHistory(c, s, p) }, 1100, 500)
	bridge, _ := a.bindHistoryCommands(frame)
	reading := frame.model.Values().Reading
	reading.Position = stdwidgets.ListPosition{Row: 3, Offset: -21}
	target := p.timeline.VisibleID(10)
	result := bridge.selectIntent(historyview.Selection{
		Reading: reading, Sequence: 1, Projection: historyProjectionToken(p),
		Base: historySelectionToken(p), Mode: "toggle", Target: target, Cursor: target, Source: "button",
	})
	if !result.Accepted || !p.timeline.Selected().Has(target) {
		t.Fatal("transient viewport blocked selection of original row", result)
	}
	if got := p.timeline.Position(); got.Offset < 0 {
		t.Fatal("transient offset entered page state", got)
	}
}
