package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaborationui"
	"xggit/internal/filebodyui"
	"xggit/internal/filebodyview"
	"xggit/internal/gitread"
)

func TestFileBodySubmittedDraftAndSelectAllAreOneActualExecution(t *testing.T) {
	a, _, p, _ := keyboardFixture(t)
	body := "old new old new\n"
	p.preview = 1
	setBodySourceFixture(p, textCode("fixture.txt", []byte(body)))
	installFileBodyFixture(p)
	themeRun(t, a, "content.find", cmdexec.Args{Target: "source", Query: cmdexec.Text("old")})
	tt := ui.NewTester(func(c *ui.Context) { a.fileView(c, a.current(), p) }, 800, 350)
	if err := tt.Click(a.tr("查找文本")); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Frame()
	tt.Type("new")
	before := len(a.commands.order)
	// Tester settles each input event. This verifies the actual AltEnter UI
	// route; coalesced native draft payloads are checked independently below.
	tt.Key(ui.Alt, ui.KeyEnter)
	settleKeyboard(tt)
	if len(a.commands.order) != before+1 {
		t.Fatal("submit split user roots", len(a.commands.order)-before)
	}
	result, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	reading := p.fileBodyReadingValue().Code
	if result.CommandID != "reader.control" || result.Status != "completed" || len(result.Receipts) != 1 || reading.Find != "new" || reading.FindOpen || len(reading.Selections) != 2 {
		t.Fatal("select-all did not publish submitted query", result.Status, reading, a.error)
	}
	for _, selection := range reading.Selections {
		if bodyTextSnapshotForTest(t, p, "source").Slice(selection.Anchor, selection.Head) != "new" {
			t.Fatal("selected old query", selection)
		}
	}
	themeRun(t, a, "content.goto", cmdexec.Args{Target: "source"})
	settleKeyboard(tt)
	if err := tt.Click(a.tr("跳转到行")); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Frame()
	tt.Type("invalid line")
	before = len(a.commands.order)
	tt.Key(0, ui.KeyEnter)
	settleKeyboard(tt)
	result, _ = a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	reading = p.fileBodyReadingValue().Code
	if len(a.commands.order) != before || !strings.Contains(a.error, "跳行草稿无效") || reading.GoToText != "invalid line" || !reading.GoToOpen {
		t.Fatal("invalid submitted draft lost actual prefix", result.Status, reading, a.error)
	}
	saved := capturePage(p)
	if saved.Reading.Code.GoToText != "invalid line" {
		t.Fatal("saved applied draft differs")
	}
}

func TestFileBodySurfaceRequestsUseRegisteredParameterContracts(t *testing.T) {
	for _, kind := range []string{"text", "module", "large", "artifact"} {
		t.Run(kind, func(t *testing.T) {
			a, _, p, _ := keyboardFixture(t)
			switch kind {
			case "module":
				p.fileBody = p.fileBody.WithNotice(&gitread.SubmoduleInfo{Initialized: true, HasRecorded: true, LocalPath: "/owned/module"}, p.fileBody.Large(), p.fileBody.Size(), p.fileBody.DiffSize())
			case "large":
				p.fileBody = p.fileBody.WithNotice(p.fileBody.Module(), true, p.fileBody.Size(), p.fileBody.DiffSize())
				p.fileBody = p.fileBody.WithNotice(p.fileBody.Module(), p.fileBody.Large(), 1<<24, p.fileBody.DiffSize())
			case "artifact":
				p.kind = "artifact"
				p.fileBody = p.fileBody.WithArtifact("diff", p.fileBody.ArtifactName())
			}
			ui.NewTester(func(c *ui.Context) {
				frame, err := a.projectFileBodySurface(c, a.current(), p)
				if err != nil {
					t.Fatal(err)
				}
				for _, request := range frame.requests {
					definition, ok := findCommand(request.ID)
					if !ok {
						t.Fatal("unknown projected command", request.ID)
					}
					if _, err := parseCommandArguments(definition, request.Arguments); err != nil {
						t.Fatal("UI request violates its registered parameter contract", request.ID, string(request.Arguments), err)
					}
				}
			}, 800, 350)
		})
	}
}
func TestFileBodyRemountDoesNotReplayConsumedFocusOrNavigation(t *testing.T) {
	a, _, p, _ := keyboardFixture(t)
	p.preview = 1
	setBodySourceFixture(p, textCode("fixture.txt", []byte(strings.Repeat("row contents\n", 160))))
	installFileBodyFixture(p)
	shown := true
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginWorkspaceFrame()
		defer a.endWorkspaceFrame(c)
		ui.Column(c).Fill().Children(func() {
			ui.Button(c, "Other focus").Height(24)
			if shown {
				a.fileView(c, a.current(), p)
			}
		})
	}, 800, 400)
	themeRun(t, a, "content.goto", cmdexec.Args{Target: "source", Line: "120"})
	themeRun(t, a, "content.goto.apply", cmdexec.Args{Target: "source"})
	settleKeyboard(tt)
	original := p.fileBodyReadingValue().Code
	if original.Y <= 0 || p.bodyDelivery.Kind != "" || a.readerFocus.Kind != "" {
		t.Fatal("native publication not consumed", original.Y, p.bodyDelivery, a.readerFocus)
	}
	count := len(a.commands.order)
	shown = false
	settleKeyboard(tt)
	if err := tt.Click("Other focus"); err != nil {
		t.Fatal(err)
	}
	shown = true
	settleKeyboard(tt)
	after := p.fileBodyReadingValue().Code
	if after.Y != original.Y || !reflect.DeepEqual(after.Selections, original.Selections) || !tt.Focused("Other focus") || len(a.commands.order) != count {
		t.Fatal("remount replayed reading/focus", original, after, tt.Focused("Other focus"), a.error)
	}
	copied := *p
	if _, ok := copied.fileBodyComponentPose(); ok {
		t.Fatal("copied page borrowed native pose")
	}
	// Querying matches must not materialize semantic scope in the Core reader.
	before := cmdkernel.Key(p.fileBodyReadingValue().Code)
	_ = a.contentUIState(p)
	_ = a.UIState()
	if before != cmdkernel.Key(p.fileBodyReadingValue().Code) {
		t.Fatal("query wrote Core reading")
	}
	data, err := json.Marshal(capturePage(p))
	if err != nil {
		t.Fatal(err)
	}
	var saved savedPage
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	q := newPage(p.repo, "restored", "history")
	applyPageInputs(q, saved)
	q.files, q.file, q.commit = p.files, p.file, p.commit
	setBodySourceFixture(q, textCode("fixture.txt", []byte(p.bodyDocumentValue().Values().Source)))
	installFileBodyFixture(q)
	restoreReadingPreview(q)
	if q.bodyDelivery.Kind != "" || !reflect.DeepEqual(q.fileBodyReadingValue().Code.Selections, after.Selections) {
		t.Fatal("snapshot installs user request")
	}
}
func TestFileBodyLateReportCannotWriteReplacedDocumentOrBusinessPreferences(t *testing.T) {
	a, _, p, _ := keyboardFixture(t)
	p.preview = 1
	var frame fileBodyFrame
	var report filebodyui.Report
	ui.NewTester(func(c *ui.Context) {
		var err error
		frame, err = a.projectFileBodySurface(c, a.current(), p)
		if err != nil {
			t.Fatal(err)
		}
		if a.fileBodyUI == nil {
			a.fileBodyUI = filebodyui.New()
		}
		report = a.fileBodyUI.Render(c, frame.model)
		a.bindFileBodySource(frame)
	}, 700, 400)
	before := p.fileBodyReadingValue().Code
	report.Reading.Code.Find = "injected"
	report.Reading.Code.Folds = [][2]int{{0, 99}}
	report.Reading.Code.GoToText = "999"
	p.captureBodyComponentPose()
	if p.fileBodyReadingValue().Code.Find != before.Find || len(p.fileBodyReadingValue().Code.Folds) != len(before.Folds) {
		t.Fatal("component pose port installed preferences")
	}
	setBodySourceFixture(p, textCode("replacement.txt", []byte("replacement\n")))
	installFileBodyFixture(p)
	count := len(a.commands.order)
	report.Actions = []filebodyui.ReaderAction{{Scene: frame.scene, DocumentID: frame.document, Token: frame.token, Mode: "find.open", Target: "source", Source: "shortcut"}}
	if err := a.consumeFileBodyReport(frame, report); err == nil || len(a.commands.order) != count || p.fileBodyReadingValue().Code.FindOpen {
		t.Fatal("late intent acquired replacement")
	}
	if _, ok := p.fileBodyComponentPose(); ok {
		t.Fatal("replacement accepted old reading source")
	}
}

func TestFileBodyCoalescedDraftPublishesActualPrefix(t *testing.T) {
	a, _, p, _ := keyboardFixture(t)
	p.preview = 1
	setBodySourceFixture(p, textCode("fixture.txt", []byte("old new old new\n")))
	installFileBodyFixture(p)
	themeRun(t, a, "content.find", cmdexec.Args{Target: "source", Query: cmdexec.Text("old")})
	before := len(a.commands.order)
	result := a.ExecuteUICommand(a.pageCommandRequest("reader.control", `{"scope":"page","target":"source","mode":"find.all","query":"new"}`))
	reading := p.fileBodyReadingValue().Code
	if len(a.commands.order) != before+1 || result.Status != "completed" || len(result.Receipts) != 1 || reading.Find != "new" || len(reading.Selections) != 2 || reading.FindOpen {
		t.Fatal("coalesced select-all lost actual query", result.Status, reading)
	}
	themeRun(t, a, "content.goto", cmdexec.Args{Target: "source", Line: "1"})
	before = len(a.commands.order)
	focusBefore := a.readerFocus
	result = a.ExecuteUICommand(a.pageCommandRequest("reader.control", `{"scope":"page","target":"source","mode":"goto.apply","line":"invalid new draft"}`))
	reading = p.fileBodyReadingValue().Code
	if len(a.commands.order) != before+1 || result.Status == "completed" || result.Status == "rejected" || len(result.Receipts) != 1 || reading.GoToText != "invalid new draft" || !reading.GoToOpen {
		t.Fatal("failed trailing action discarded published raw prefix", result.Status, reading)
	}
	if a.readerFocus != focusBefore || p.bodyDelivery.Kind != "" {
		t.Fatal("failed goto requested focus or viewport navigation", a.readerFocus, p.bodyDelivery)
	}
}

func TestFileBodyNavigationDiscardsOnlyPassiveOldReport(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	p.preview = 1
	setBodySourceFixture(p, textCode("fixture.txt", []byte("source\n")))
	installFileBodyFixture(p)
	var frame fileBodyFrame
	ui.NewTester(func(c *ui.Context) {
		var err error
		frame, err = a.projectFileBodySurface(c, a.current(), p)
		if err != nil {
			t.Fatal(err)
		}
	}, 900, 700).Frame()
	report := filebodyui.Report{Token: frame.token, Scene: frame.scene, DocumentID: frame.document, Reading: frame.model.Reading()}
	readRun(t, a, wait, "todo.open", cmdexec.Args{})
	count := len(a.commands.order)
	before := p.fileBodyReadingValue()
	if err := a.consumeFileBodyReport(frame, report); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) != count || !reflect.DeepEqual(before, p.fileBodyReadingValue()) {
		t.Fatal("passive report changed state")
	}
	report.Error = "error from retired body"
	if err := a.consumeFileBodyReport(frame, report); err != nil {
		t.Fatalf("retired component reported an error to the current page: %v", err)
	}
	report.Error = ""
	for _, kind := range []string{"action", "comment", "fold", "identity"} {
		r := report
		switch kind {
		case "action":
			r.Actions = []filebodyui.ReaderAction{{Mode: "find.open"}}
		case "comment":
			r.Comments = []filebodyui.CommentReport{{Actions: []collaborationui.Action{{}}}}
		case "fold":
			r.Reading.Code.Folds = [][2]int{{0, 99}}
		case "identity":
			r.DocumentID = "wrong"
		}
		if err := a.consumeFileBodyReport(frame, r); err == nil {
			t.Fatal("accepted stale", kind)
		}
	}
	if len(a.commands.order) != count || !reflect.DeepEqual(before, p.fileBodyReadingValue()) {
		t.Fatal("stale action changed state")
	}
}

func TestFileBodyCurrentLoadingSnapshotKeepsPreviousContract(t *testing.T) {
	a, p, _ := readingFixture(t)
	rememberDetail(p)
	p.detail.next.selected = true
	d := displayedDetailPage(p)
	if d == p || !d.loadingSnapshot {
		t.Fatal("no displayed snapshot")
	}
	ui.NewTester(func(c *ui.Context) {
		f, err := a.projectFileBodySurface(c, a.current(), d)
		if err != nil {
			t.Fatal(err)
		}
		if a.fileBodyUI == nil {
			a.fileBodyUI = filebodyui.New()
		}
		r := a.fileBodyUI.Render(c, f.model)
		a.bindFileBodySource(f)
		r.Reading.Code.Folds = [][2]int{{0, 99}}
		if err := a.consumeFileBodyReport(f, r); err != nil {
			t.Fatal(err)
		}
	}, 900, 700).Frame()
}

// The two pages display the same path with different Git content. Both navigation
// commands can finish before the next native frame or the old report arrives.
func TestFileBodyCompareWorkingMountLifetime(t *testing.T) {
	for _, view := range []string{"source", "diff"} {
		t.Run(view, func(t *testing.T) {
			a, history, wait := readingFixture(t)
			readRun(t, a, wait, "history.search", cmdexec.Args{Query: cmdexec.Text(""), Kind: "commit"})
			readRun(t, a, wait, "history.select", cmdexec.Args{Mode: "replace", Commits: []string{history.timeline.ID(0), history.timeline.ID(1)}})
			readRun(t, a, wait, "comparison.pin", cmdexec.Args{})
			compare := a.current().current()
			readRun(t, a, wait, "file.select", cmdexec.Args{Path: "other.txt"})
			readRun(t, a, wait, "file.view", cmdexec.Args{Mode: view})
			if err := os.WriteFile(filepath.Join(history.repo.Path, "other.txt"), []byte("working bytes\n"), 0600); err != nil {
				t.Fatal(err)
			}
			readRun(t, a, wait, "workspace.open", cmdexec.Args{})
			working := a.current().current()
			readRun(t, a, wait, "file.select", cmdexec.Args{Path: "other.txt"})
			readRun(t, a, wait, "file.view", cmdexec.Args{Mode: view})
			if compare.kind != "compare" || working.kind != "working" || string(compare.fileBody.Raw()) == string(working.fileBody.Raw()) {
				t.Fatal("fixture must show independent bodies")
			}
			otherRepoPage := openOtherNavigationRepo(t, a, wait)
			readRun(t, a, wait, "repo.activate", cmdexec.Args{Repository: working.repo.Identity()})
			var frame fileBodyFrame
			var report filebodyui.Report
			a.fileBodyUI = filebodyui.New()
			tester := ui.NewTester(func(c *ui.Context) {
				p := a.current().current()
				var err error
				frame, err = a.projectFileBodySurface(c, a.current(), p)
				if err != nil {
					t.Fatal(err)
				}
				a.fileBodyUI.ReleaseScenes([]string{frame.scene})
				report = a.fileBodyUI.Render(c, frame.model)
				a.bindFileBodySource(frame)
				if err := a.consumeFileBodyReport(frame, report); err != nil {
					t.Fatal(err)
				}
			}, 900, 650)
			failed := report
			failed.Error = "error from current body"
			if err := a.consumeFileBodyReport(frame, failed); err == nil || err.Error() != failed.Error {
				t.Fatal("lost current renderer error", err)
			}
			staleFrame, stale, oldSource := frame, report, working.bodySource.native
			readRun(t, a, wait, "page.activate", cmdexec.Args{Page: compare.id})
			if _, ok := working.fileBodyComponentPose(); ok {
				t.Fatal("background page still reads previous mount")
			}
			readRun(t, a, wait, "page.activate", cmdexec.Args{Page: working.id})
			if _, ok := working.fileBodyComponentPose(); ok {
				t.Fatal("A-B-A revived old pose before render")
			}
			oldPose := working.fileBody.Reading()
			stale.Reading.Code.Y, stale.Reading.Diff.Y = 211, 399
			stale.Inputs = []filebodyui.Input{{Key: "expired input"}}
			stale.Error = "expired reader error"
			count := len(a.commands.order)
			if err := a.consumeFileBodyReport(staleFrame, stale); err != nil {
				t.Fatal("stale passive report registered an input", err)
			}
			tester.Frame()
			if frame.scene == staleFrame.scene || frame.document != staleFrame.document || oldSource.Owns(report.Mount) {
				t.Fatal("returned page reused revoked mount")
			}
			if !reflect.DeepEqual(oldPose, working.fileBody.Reading()) {
				t.Fatal("stale report moved current viewport")
			}
			stale.Actions = []filebodyui.ReaderAction{{Scene: staleFrame.scene, Token: staleFrame.token, DocumentID: staleFrame.document, Mode: "find.open", Target: "source", Source: "button"}}
			if a.consumeFileBodyReport(staleFrame, stale) == nil || len(a.commands.order) != count {
				t.Fatal("old semantic action dispatched")
			}
			// A hidden/recreated surface can have the same logical scene and document.
			staleFrame, stale, oldSource = frame, report, working.bodySource.native
			a.fileBodyUI.ReleaseScenes(nil)
			tester.Frame()
			if _, ok := oldSource.Read(); ok || report.Mount == stale.Mount {
				t.Fatal("released handle reacquired recreated reader")
			}
			stale.Actions = []filebodyui.ReaderAction{{Mode: "find.open"}}
			if a.consumeFileBodyReport(staleFrame, stale) == nil || len(a.commands.order) != count {
				t.Fatal("old report retargeted identical scene")
			}
			activePose := working.fileBody.Reading()
			beforeCompare := compare.fileBody.Reading()
			if view == "source" {
				report.Reading.Code.Y = 45
				report.Reading.Diff.Y = activePose.Diff.Y + 17
			} else {
				report.Reading.Diff.Y = 52
				report.Reading.Code.Y = activePose.Code.Y + 17
			}
			if err := a.consumeFileBodyReport(frame, report); err != nil {
				t.Fatal("valid new mount", err)
			}
			if reflect.DeepEqual(working.fileBody.Reading(), activePose) || !reflect.DeepEqual(compare.fileBody.Reading(), beforeCompare) {
				t.Fatal("fresh pose not installed on its own page")
			}
			after := working.fileBody.Reading()
			if view == "source" && !reflect.DeepEqual(after.Diff, activePose.Diff) || view == "diff" && !reflect.DeepEqual(after.Code, activePose.Code) {
				t.Fatal("visible reader overwrote the other view")
			}
			// A batch may contain another control from the view that just closed.
			var switchKey string
			for _, choice := range frame.model.Surface().Views {
				if !choice.Selected && (choice.Label == "Diff" || choice.Label == a.tr("源码")) {
					switchKey = choice.Key
				}
			}
			if switchKey == "" {
				t.Fatal("missing opposite file view")
			}
			switchView := filebodyui.ReaderAction{Scene: frame.scene, DocumentID: frame.document, Token: frame.token, Mode: "control", Key: switchKey, Source: "button"}
			oldViewAction := switchView
			oldViewAction.Key = "copy-path"
			report.Actions = []filebodyui.ReaderAction{switchView, oldViewAction}
			before := len(a.commands.order)
			if err := a.consumeFileBodyReport(frame, report); err == nil || len(a.commands.order) != before+1 || working.preview == frame.preview {
				t.Fatal("remaining action survived its view switch", err)
			}
			tester.Frame()
			staleFrame, stale = frame, report
			otherReading := otherRepoPage.fileBody.Reading()
			readRun(t, a, wait, "repo.activate", cmdexec.Args{Repository: otherRepoPage.repo.Identity()})
			if _, ok := working.fileBodyComponentPose(); ok {
				t.Fatal("reader survived switch to another repository")
			}
			readRun(t, a, wait, "repo.activate", cmdexec.Args{Repository: working.repo.Identity()})
			if _, ok := working.fileBodyComponentPose(); ok {
				t.Fatal("repository round trip revived a reader between frames")
			}
			before = len(a.commands.order)
			stale.Actions = []filebodyui.ReaderAction{{Scene: staleFrame.scene, DocumentID: staleFrame.document, Token: staleFrame.token, Mode: "control", Key: "copy-path", Source: "button"}}
			if a.consumeFileBodyReport(staleFrame, stale) == nil || len(a.commands.order) != before || !reflect.DeepEqual(otherReading, otherRepoPage.fileBody.Reading()) {
				t.Fatal("old reader affected a repository after a round trip")
			}
		})
	}
}

func TestCurrentRendererFailureDelivery(t *testing.T) {
	a, p, wait := readingFixture(t)
	p.preview = 1
	p.bodyReadingVersion = 7
	a.fileBodyUI = filebodyui.New()
	var got filebodyui.Report
	var frame fileBodyFrame
	var accepted error
	ui.NewTester(func(c *ui.Context) {
		f, err := a.projectFileBodySurface(c, a.current(), p)
		if err != nil {
			t.Fatal(err)
		}
		surface := f.model.Surface()
		surface.ImageData = "broken pixels"
		reading := f.model.Reading()
		reading.Code.Folds = [][2]int{{1, 3}}
		f.model = filebodyview.New(f.model.Values(), f.model.Options(), reading, f.model.Document()).WithSurface(surface)
		frame = f
		got = a.fileBodyUI.Render(c, f.model)
		a.bindFileBodySource(f)
		if got.Error == "" {
			t.Fatal("missing real renderer failure")
		}
		if !a.fileBodyFrameValid(f) || !p.bodySource.native.Owns(got.Mount) {
			t.Fatal("frame not current")
		}
		accepted = a.consumeFileBodyReport(f, got)
	}, 700, 500)
	if accepted == nil || accepted.Error() != got.Error {
		t.Fatalf("swallowed current renderer error %q, report version=%d page version=%d", got.Error, got.ReadingVersion, p.bodyReadingVersion)
	}
	readRun(t, a, wait, "todo.open", cmdexec.Args{Page: p.id})
	if err := a.consumeFileBodyReport(frame, got); err != nil {
		t.Fatalf("retired renderer reported its error on Todo: %v", err)
	}
}

func TestWrapMenuTargetsOnlyItsReaderOnTheSameGitFile(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "other.txt"})
	var f fileBodyFrame
	tt := ui.NewTester(func(c *ui.Context) {
		var err error
		f, err = a.projectFileBodySurface(c, a.current(), p)
		if err != nil {
			t.Fatal(err)
		}
	}, 800, 400)
	toggle := func(label string) {
		t.Helper()
		tt.Frame()
		for _, item := range f.model.Surface().Options {
			if item.Label == a.tr(label) {
				r := wait(a.ExecuteUICommand(f.requests[item.Key]))
				if r.Status != "completed" {
					t.Fatal(r.Error)
				}
				return
			}
		}
		t.Fatal("missing wrap menu", label)
	}
	check := func(view string, want bool) {
		t.Helper()
		readRun(t, a, wait, "file.view", cmdexec.Args{Mode: view})
		tt.Frame()
		got := f.model.Options().Wrap
		if view == "source" {
			got = f.model.Options().SourceWrap
		}
		if f.model.Values().Kind != view || got != want || p.currentPath != "other.txt" {
			t.Fatalf("wrong %s wrap %v", view, got)
		}
	}
	toggle("源码自动换行")
	check("source", true)
	check("diff", false)
	toggle("Diff 自动换行")
	check("diff", true)
	check("source", true)
	toggle("源码自动换行")
	check("source", false)
	check("diff", true)
}
