package app

import (
	"encoding/json"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestContentCommandsTargetsScopeAndRestore(t *testing.T) {
	for _, mode := range []string{"source", "split", "unified"} {
		t.Run(mode, func(t *testing.T) {
			a, _, p, tt := keyboardFixture(t)
			const body = "你好 cat cat\nCAT cat\nend\n"
			setBodySourceFixture(p, textCode(p.CurrentPath(), []byte(body)))
			setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer(body), New: editor.NewBuffer(body), Layout: editor.DiffSplit}})
			p.installPageState(p.WithPreview(0))
			if mode == "source" {
				p.installPageState(p.WithPreview(1))
			}
			if mode == "unified" {
				a.prefs.Layout = int(editor.DiffUnified)
			}
			targets := []string{"source"}
			if mode == "split" {
				targets = []string{"old", "new"}
			}
			if mode == "unified" {
				targets = []string{"new"}
			}
			for _, target := range targets {
				r := bodyReaderViewForTest(t, p, target).Reading
				r.Selections = []editor.Selection{{Anchor: 0, Head: len("你好 cat cat")}}
				if target == "source" {
					restoreBodySourceFixture(p, r)
				} else {
					v := p.fileBodyReadingValue().Diff
					side := 1
					if target == "old" {
						side = 0
					}
					v.Sides[side] = r
					restoreBodyDiffFixture(p, v)
				}
				themeRun(t, a, "content.find", textExample{Target: target, Query: cmdexec.Text("cat"), CaseSensitive: cmdexec.Bool(true), InSelection: cmdexec.Bool(true)})
				v := a.contentUIState(p)
				var selected UIContentSide
				for _, s := range v.Sides {
					if s.Target == target {
						selected = s
					}
				}
				if selected.Find.Matches != 2 || !selected.Active || len(selected.FindScope) != 1 {
					t.Fatalf("scope/target: %+v", selected)
				}
				before := bodyReaderViewForTest(t, p, target).Reading
				state1 := a.UIState()
				state2 := a.UIState()
				if state1.Token != state2.Token || !reflect.DeepEqual(before, bodyReaderViewForTest(t, p, target).Reading) {
					t.Fatal("state query navigated or changed token")
				}
				themeRun(t, a, "content.find.move", textExample{Target: target, Direction: "next"})
				if reflect.DeepEqual(before.Selections, bodyReaderViewForTest(t, p, target).Reading.Selections) {
					t.Fatal("next did not move")
				}
				themeRun(t, a, "content.find.move", textExample{Target: target, Direction: "previous"})
				if !reflect.DeepEqual(before.Selections, bodyReaderViewForTest(t, p, target).Reading.Selections) {
					t.Fatal("previous failed")
				}
				themeRun(t, a, "content.find", textExample{Target: target, Query: cmdexec.Text("["), Regexp: cmdexec.Bool(true)})
				for _, s := range a.contentUIState(p).Sides {
					if s.Target == target && (s.Find.Error == "" || s.Find.Query != "[") {
						t.Fatal("invalid regex lost", s)
					}
				}
				themeRun(t, a, "content.find.close", textExample{Target: target})
				caret := bodyReaderViewForTest(t, p, target).Reading.Selections
				themeRun(t, a, "content.goto", textExample{Target: target, Line: "1:3"})
				if !reflect.DeepEqual(caret, bodyReaderViewForTest(t, p, target).Reading.Selections) {
					t.Fatal("draft executed")
				}
				themeRun(t, a, "content.goto.apply", textExample{Target: target})
				if got := bodyReaderViewForTest(t, p, target).Cursor; got.Line != 0 || got.Col != 6 {
					t.Fatalf("unicode column: %+v", got)
				}
				themeRun(t, a, "content.goto", textExample{Target: target, Line: "+1:2"})
				before = bodyReaderViewForTest(t, p, target).Reading
				data, _ := json.Marshal(capturePage(p))
				var saved savedPage
				if err := json.Unmarshal(data, &saved); err != nil {
					t.Fatal(err)
				}
				q := newPage(p.repo, "history", "history")
				applyPageInputs(q, saved)
				setBodySourceFixture(q, textCode(q.CurrentPath(), []byte(body)))
				setBodyDiffFixture(q, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer(body), New: editor.NewBuffer(body), Layout: editor.DiffLayout(a.prefs.Layout)}})
				restoreReadingPreview(q)
				after := bodyReaderViewForTest(t, q, target).Reading
				if after.GoToText != "+1:2" || !after.GoToOpen || !reflect.DeepEqual(before.Selections, after.Selections) || !reflect.DeepEqual(before.FindScope, after.FindScope) {
					t.Fatal("restore replayed navigation or lost scope", after)
				}
				// Resuming is an explicit action; relative input is resolved from the
				// restored caret, rather than being saved as a previously executed jump.
				a.current().pages.Replace(a.current().pages.Index(), q)
				themeRun(t, a, "content.goto.apply", textExample{Target: target})
				if pos := bodyReaderViewForTest(t, q, target).Cursor; pos.Line != 1 || pos.Col != 1 {
					t.Fatal("relative jump", pos)
				}
				a.current().pages.Replace(a.current().pages.Index(), p)
			}
			settleKeyboard(tt)
		})
	}
}
func TestContentCommandsGuardAndUIPath(t *testing.T) {
	a, _, p, tt := keyboardFixture(t)
	p.installPageState(p.WithPreview(1))
	themeRun(t, a, "content.find", textExample{Target: "source", Query: cmdexec.Text("package")})
	settleKeyboard(tt)
	if err := tt.Click(a.tr("关闭文件内查找")); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if a.contentUIState(p).Sides[0].Find.Open {
		t.Fatal("UI close diverged from command state", a.error, a.commands.RequestIDs())
	}
	themeRun(t, a, "content.goto", textExample{Target: "source", Line: "2"})
	settleKeyboard(tt)
	if _, ok := tt.Find(a.tr("跳转到行")); !ok {
		t.Fatal("command did not open bar")
	}
	if err := tt.Click(a.tr("跳转到行")); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	settleKeyboard(tt)
	if a.contentUIState(p).Sides[0].GoTo.Open {
		t.Fatal("keyboard close diverged")
	}
	for _, raw := range []string{`{"target":"old"}`, `{"target":"active"}`, `{}`, `{"target":"source","line":"nonsense"}`} {
		id := "content.goto.apply"
		if raw == `{"target":"source","line":"nonsense"}` {
			id = "content.find"
		}
		got := a.ExecuteUICommand(a.pageCommandRequest(id, raw))
		if got.Status == "completed" {
			t.Fatal("invalid command passed", raw)
		}
	}
	themeRun(t, a, "content.goto", textExample{Target: "source", Line: "nonsense"})
	got := a.ExecuteUICommand(a.pageCommandRequest("content.goto.apply", `{"target":"source"}`))
	if got.Status == "completed" {
		t.Fatal("invalid draft applied")
	}
	for _, reason := range []string{"loading", "preview", "restore", "modal", "unified-old"} {
		p.installPageState(p.WithPreview(1))
		p.fileJob.Busy = false
		p.detail.PendingDetail = p.detail.Clear()
		showSettings(a, false)
		switch reason {
		case "loading":
			p.fileJob.Busy = true
		case "preview":
			p.installPageState(p.WithPreview(2))
		case "restore":
			p.reopenAt(&savedPage{})
		case "modal":
			showSettings(a, true)
		case "unified-old":
			p.installPageState(p.WithPreview(0))
			a.prefs.Layout = int(editor.DiffUnified)
		}
		target := "source"
		if reason == "unified-old" {
			target = "old"
		}
		got := a.ExecuteUICommand(a.pageCommandRequest("content.find", `{"target":"`+target+`","query":"x"}`))
		if got.Status == "completed" {
			t.Fatal("unavailable target accepted", reason)
		}
	}
}
func TestContentCommandsRealGitNoWrite(t *testing.T) {
	a, p, wait := readingFixture(t, "sha256")
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	before := viewerFingerprint(t, p.repo.Path)
	readRun(t, a, wait, "file.view", displayExample{Mode: "source"})
	readRun(t, a, wait, "content.find", textExample{Target: "source", Query: cmdexec.Text("new")})
	if got := a.contentUIState(p).Sides[0]; got.Find.Matches != 1 || got.Find.Query != "new" {
		t.Fatal(got)
	}
	readRun(t, a, wait, "content.goto", textExample{Target: "source", Line: "1"})
	readRun(t, a, wait, "content.goto.apply", textExample{Target: "source"})
	readRun(t, a, wait, "file.view", displayExample{Mode: "diff"})
	a.prefs.Layout = int(editor.DiffSplit)
	for _, v := range []struct{ target, query string }{{"old", "old"}, {"new", "new"}} {
		readRun(t, a, wait, "content.find", textExample{Target: v.target, Query: cmdexec.Text(v.query)})
	}
	state := a.contentUIState(p)
	if len(state.Sides) != 2 || state.Sides[0].Find.Matches != 1 || state.Sides[1].Find.Matches != 1 {
		t.Fatal(state)
	}
	if !reflect.DeepEqual(before, viewerFingerprint(t, p.repo.Path)) {
		t.Fatal("reading modified repository")
	}
}

func TestContentCommandPanelFocusAndUnsubmittedDraftRestore(t *testing.T) {
	a, _, p, tt := keyboardFixture(t)
	p.installPageState(p.WithPreview(1))
	openTestPanel(t, a, "commands.open", formExample{Target: "content.goto"})
	settleKeyboard(tt)
	label := a.tr("行[:列]或相对行，留空不跳转")
	rect, ok := tt.Find(label)
	if !ok {
		t.Fatal("missing command field")
	}
	tt.ClickAt(rect.X+rect.W+24, rect.Y+rect.H/2)
	settleKeyboard(tt)
	if !tt.Focused(label) {
		t.Fatal("initial panel input not focused")
	}
	a.commandPanel.State = a.commandPanel.WithField("line", "2")
	d, _ := findCommand("content.goto")
	a.executePanelRequest(commandRequest("content.goto", string(a.panelCommandArguments(d.UICommandSpec))))
	settleKeyboard(tt)
	if bodyFocusedForTest(p) || !a.commandPanel.Open() || bodyReaderViewForTest(t, p, "source").Cursor.Line != 0 {
		t.Fatal("command stole input focus or executed draft", tt.Focused(label), bodyReaderViewForTest(t, p, "source").Cursor)
	}
	a.commandPanel.State = a.commandPanel.WithField("line", "") // explicit empty draft must clear, not omit.
	a.executePanelRequest(commandRequest("content.goto", string(a.panelCommandArguments(d.UICommandSpec))))
	if p.fileBodyReadingValue().Code.GoToText != "" {
		t.Fatal("panel cannot clear draft")
	}
	a.commandPanel.State = a.commandPanel.WithField("line", "+17:2 未提交")
	saved := a.snapshotCommandPanel()
	b, _, q := operationFixture(t)
	b.restoreCommandPanel(saved)
	if !b.commandPanel.Open() || b.commandPanel.Value("line") != "+17:2 未提交" || q.hasSource() || len(b.actions.Snapshot()) != 0 {
		t.Fatal("command form restored by executing it")
	}
}
