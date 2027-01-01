package app

import (
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/historycommand"
	"xggit/internal/historyui"
	"xggit/internal/historyview"
	"xggit/internal/stdwidgets"
	"xggit/internal/viewui"

	"github.com/egoist/mygo/ui"
)

func TestHistoryReadonlyRendererPublishesActualSelectionAndRejectsForgedAck(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text(""), Kind: "message"})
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
	roots := a.commands.Len()
	if err := clickCommitTitle(tt, target.Subject(), 0, false); err != nil {
		t.Fatal(err)
	}
	if failure != nil {
		t.Fatal(failure)
	}
	if !p.timeline.Selected().Has(target.OID) || p.timeline.Selected().Len() != 1 || p.CommitID() != target.OID || a.commands.Len() != roots+1 {
		t.Fatalf("native candidate did not publish actual business selection: target=%s selected=%v commit=%s roots=%d/%d", target.OID, p.timeline.Selected().Len(), p.CommitID(), a.commands.Len(), roots)
	}
	result := mustUICommandResult(t, a, a.commands.LatestID())
	result = wait(result)
	if result.CommandID != "history.select" || result.Status != "completed" || len(presentationFacts(result, "history.selection.applied")) != 1 {
		t.Fatal("selection lost real execution facts", result.Status)
	}
	var frame historyFrame
	_ = ui.NewTester(func(c *ui.Context) { frame = a.projectHistory(c, s, p) }, 1100, 700)
	bridge, _ := a.bindHistoryCommands(frame)
	proposal := historyview.Selection{Sequence: 7, Projection: historyProjectionToken(p), Base: historySelectionToken(p), Mode: "clear"}
	forged := historycommand.SelectionResult{Sequence: 7, Accepted: true, RequestID: result.RequestID, Proposal: cmdkernel.Key(proposal)}
	if a.consumeHistoryReport(frame, bridge, historyui.Report{Scene: frame.scene, HasSelection: true, SelectionSubmitted: true, Selection: proposal, SelectionResult: forged}) == nil {
		t.Fatal("unissued UI summary substituted for actual receipt")
	}
	if a.consumeHistoryReport(frame, bridge, historyui.Report{Scene: frame.scene, MenuExecuted: true, MenuResult: historycommand.Result{Status: "completed", RequestID: result.RequestID}}) == nil {
		t.Fatal("unissued menu completion accepted")
	}
}

func TestHistoryNativeCheckboxPendingGestureCannotReplaceNewAppliedValue(t *testing.T) {
	for _, field := range []string{"only", "follow"} {
		t.Run(field, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			s := a.current()
			p.installPageState(p.WithKind("file"))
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
			p.installPageState(p.WithOnlyFile(false))
			p.timeline = p.timeline.WithFollow(false)
			tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 700)
			label := "详情仅看此文件"
			args := historyMenuInput{OnlyFile: cmdexec.Bool(true)}
			if field == "follow" {
				label = "追溯改名前的历史"
				args = historyMenuInput{Follow: cmdexec.Bool(true)}
			}
			rect, ok := tt.Find(label)
			if !ok {
				t.Fatal("missing switch")
			}
			x, y := rect.X+rect.W/2, rect.Y+rect.H/2
			tt.Press(x, y)
			readRun(t, a, wait, "file.history.configure", args)
			roots := a.commands.Len()
			tt.Release(x, y)
			if a.commands.Len() != roots || field == "only" && !p.OnlyFile() || field == "follow" && !p.timeline.Follow() {
				t.Fatal("pending gesture overwrote later applied value", a.error, p.OnlyFile(), p.timeline.Follow(), a.commands.Len()-roots)
			}
		})
	}
}

func TestHistoryFrozenMenuCannotCopyFromLaterSelectionOrReplacement(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(map[bool]string{false: "selection", true: "page"}[replace], func(t *testing.T) {
			a, p, wait := readingFixture(t)
			readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("")})
			s := a.current()
			tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, s.current()) }, 1100, 700)
			original := p.timeline.Graph().Rows[p.timeline.Visible()-1].Commit
			if err := clickCommitTitle(tt, original.Subject(), 0, true); err != nil {
				t.Fatal(err)
			}
			if len(tt.Menu()) == 0 {
				t.Fatal("no actual original menu")
			}
			// The right click can start a detail read. Replacing the page
			// must also reject its delayed delivery, not just the menu.
			selection, pending := p.detailReadSlot().Root()
			if replace {
				next := newPage(p.repo, "replacement", "history")
				next.timeline = next.timeline.WithCommits(p.timeline.Commits())
				next.timeline = next.timeline.WithGraph(p.timeline.Graph())
				s.pages.Replace(0, next)
			} else {
				readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.VisibleID(0)}})
			}
			roots := a.commands.Len()
			if err := tt.ChooseMenuItem("复制完整 hash"); err != nil {
				t.Fatal(err)
			}
			if a.commands.Len() != roots || tt.Clipboard() != "" {
				t.Fatal("original menu retargeted later owner/selection", a.error)
			}
			if pending {
				r := wait(mustUICommandResult(t, a, selection.RequestID))
				if r.Status != "canceled" || len(presentationFacts(r, "history.detail.ready")) != 0 || a.commands.Len() != roots || tt.Clipboard() != "" {
					t.Fatal("retired selection affected the replacement", r.Status, r.Error)
				}
			}
		})
	}
}
func TestHistoryExplicitArtifactRowUsesFrozenLoadedCommit(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("")})
	s := a.current()
	target := p.timeline.Graph().Rows[p.timeline.Visible()-1].Commit
	if p.CommitID() == target.OID {
		t.Fatal("fixture needs independent current comparison")
	}
	before := a.commands.Len()
	r := a.ExecuteUICommand(a.pageCommandRequest("artifact.open", string(cmdexec.EncodeArgs(historyMenuInput{Repository: a.repositoryCommandKey(s), Page: p.ID(), Kind: "patch", Target: target.OID}))))
	if r.Error != nil {
		t.Fatal(r.Error)
	}
	artifact := s.current()
	if artifact == p || artifact.CommitID() != target.OID || artifact.Comparison().New != target.OID || artifact.Comparison().Old != p.repo.EmptyTree || artifact.fileBody.ArtifactKind() != "mail-patch" {
		t.Fatal("row artifact used ambient comparison", artifact.Comparison(), artifact.CommitID(), r.Error)
	}
	r = wait(r)
	if lifecycleOf(a.commands.Execution(r.RequestID)).artifact != nil {
		t.Fatal("terminal artifact execution retained frozen repository source")
	}
	if r.Status != "completed" || r.Target.Revision != target.OID || len(artifact.fileBody.Raw()) == 0 || a.commands.Len() != before+1 {
		t.Fatal("actual artifact facts/payload missing", r.Status, r.Error)
	}
	roots := a.commands.Len()
	if rejected := a.ExecuteUICommand(a.pageCommandRequest("artifact.open", string(cmdexec.EncodeArgs(historyMenuInput{Page: p.ID(), Kind: "diff", Target: "missing"})))); rejected.Status != "rejected" || a.commands.Len() != roots {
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
	p.primary = p.primary.Begin(primaryTarget{saved: &saved, unverified: true}, p.primaryJob.Seq)
	_ = ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 500)
	snapshot := capturePage(p)
	if snapshot.Reading.History.Row != 80 || snapshot.Reading.History.Offset != 3 || snapshot.Reading.GraphX != 200 || a.commands.Len() != 0 {
		t.Fatal("empty pending restore lost original viewport", snapshot.Reading)
	}
}

func TestHistoryQueryResetAdvancesNativeGraphReadingVersion(t *testing.T) {
	a, p, wait := readingFixture(t)
	version := p.historyGraphReadingVersion
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("")})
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
	result := a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: other.ID()}))))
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
	result = a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: p.ID()}))))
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
	roots := a.commands.Len()
	tt.Scroll(area.X+area.W/2, area.Y+area.H/2, 0, -21)
	after, ok := a.historyUI.Reading(a.historyScene(s, p))
	if !ok || after.Reading.Position.Row >= before.Reading.Position.Row || after.Reading.Position.Offset < 0 {
		t.Fatal("list did not settle at previous row", after.Reading.Position)
	}
	saved := capturePage(p)
	if saved.Reading.History != after.Reading.Position || saved.TopCommit != p.timeline.VisibleID(after.Reading.Position.Row) {
		t.Fatal("snapshot did not keep final reading anchor", saved.Reading.History, saved.TopCommit)
	}
	if a.error != "" || a.UIState().Notifications.Count != 0 || a.commands.Len() != roots {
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

func TestHistoryReportCannotSubstituteAnotherPageOrRow(t *testing.T) {
	a, s, p := selectionFixture(t, 100, 40)
	var f historyFrame
	_ = ui.NewTester(func(c *ui.Context) { f = a.projectHistory(c, s, p) }, 1100, 500)
	b, _ := a.bindHistoryCommands(f)
	original := historyui.Report{Scene: f.scene, Reading: f.model.Values().Reading}
	if err := a.consumeHistoryReport(f, b, original); err != nil {
		t.Fatal(err)
	}
	selection, projection, count := historySelectionToken(p), historyProjectionToken(p), a.commands.Len()
	check := func(name string, report historyui.Report) {
		t.Helper()
		if err := a.consumeHistoryReport(f, b, report); err == nil || a.commands.Len() != count || historySelectionToken(p) != selection || historyProjectionToken(p) != projection {
			t.Fatalf("%s affected the active history, err=%v", name, err)
		}
	}
	r := original
	r.Scene = "old"
	check("scene", r)
	r = original
	r.Inputs = []historyui.Input{{Key: "other-page"}}
	check("input", r)
	r = original
	r.HasSelection = true
	check("missing submission", r)
	r.SelectionSubmitted = true
	check("missing confirmation", r)
	r = original
	r.MenuExecuted = true
	check("missing menu confirmation", r)
	r = original
	r.CommandError = "menu no longer available"
	check("reported command failure", r)
	row := p.timeline.VisibleID(10)
	for _, request := range []historycommand.MenuRequest{
		{Row: "removed", Column: "subject"},
		{Row: row, Column: "other"},
		{Row: row, Column: "subject", Reference: "other"},
		{Row: row, Column: "reference", Reference: "removed"},
	} {
		if menu := b.describeMenu(request).Values(); menu.Scope != "" || menu.Error == "" {
			t.Fatal("invalid menu acquired a scope", request, menu)
		}
	}
	menu := b.describeMenu(historycommand.MenuRequest{Row: row, Column: "author"}).Values()
	if menu.Error != "" || menu.Scope == "" {
		t.Fatal("valid menu unavailable", menu.Error)
	}
	if result := b.selectIntent(historyview.Selection{Sequence: 1, Mode: "replace", Target: row, Projection: "old", Source: "button", Base: selection}); result.Accepted || result.Error == "" {
		t.Fatal("selection adopted another projection", result)
	}
	for name, action := range map[string]historyui.Action{
		"old token":       {Token: "old", Kind: historyview.Edit, Name: "path", Value: "other"},
		"unknown source":  {Source: "restore", Kind: historyview.Edit, Name: "path", Value: "other"},
		"unknown field":   {Kind: historyview.Edit, Name: "other"},
		"stale copy":      {Kind: historyview.Copy, Name: "hash", Target: "removed"},
		"stale graph":     {Kind: historyview.Fold, Target: "removed"},
		"stale commit":    {Kind: historyview.Button, Key: "history-submit", Target: "removed"},
		"unbound control": {Kind: historyview.Button, Key: "other"},
		"unknown action":  {Kind: 255},
	} {
		action.Scene = f.scene
		if action.Token == "" {
			action.Token = f.token
		}
		if action.Source == "" {
			action.Source = "button"
		}
		r = original
		r.Actions = []historyui.Action{action}
		check(name, r)
	}
	r = original
	r.Actions = []historyui.Action{{Kind: historyview.Edit, Source: "button", Scene: f.scene, Token: f.token, Name: "path", Value: "src/file"}}
	if err := a.consumeHistoryReport(f, b, r); err != nil || p.timeline.Draft().Filter().Path != "src/file" || a.commands.Len() != count+1 {
		t.Fatal("original filter draft no longer accepted", err)
	}
}

func TestHistoryReportGuardRequiresCurrentSceneRowsAndRegisteredButton(t *testing.T) {
	a, s, p := selectionFixture(t, 4, 40)
	var f historyFrame
	_ = ui.NewTester(func(c *ui.Context) { f = a.projectHistory(c, s, p) }, 900, 500)
	bridge, _ := a.bindHistoryCommands(f)
	meta := f.model.Values()
	before := p.timeline.Position()
	wrong := historyui.Report{Reading: meta.Reading, Scene: "replaced"}
	if err := a.installHistoryComponentReading(f, wrong); err == nil {
		t.Fatal("accepted foreign scene")
	}
	wrong.Scene = f.scene
	wrong.Reading.Rows = "replaced"
	wrong.Reading.Position.Row++
	if err := a.installHistoryComponentReading(f, wrong); err != nil || p.timeline.Position() != before {
		t.Fatal("stale rows changed position", err)
	}
	action := historyui.Action{Scene: f.scene, Token: f.token, Kind: historyview.Button, Key: "unregistered", Source: "button"}
	press := func() error {
		return a.consumeHistoryReport(f, bridge, historyui.Report{Reading: meta.Reading, Scene: f.scene, Actions: []historyui.Action{action}})
	}
	if err := press(); err == nil || err.Error() != "历史控件缺少正式命令" {
		t.Fatal(err)
	}
	action.Key = meta.Search.Key
	if _, ok := f.plan.requests[action.Key]; !ok {
		t.Fatal("search command not registered")
	}
	if err := press(); err != nil || a.commands.Len() != 0 {
		t.Fatal("empty search replay", err)
	}
	f.plan.token = "old menu"
	if err := press(); err == nil || err.Error() != "原历史控件目标已变化" || a.commands.Len() != 0 {
		t.Fatal("menu retargeted", err)
	}
}
