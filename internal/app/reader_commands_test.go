package app

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/feature/palette"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/feature/body"
	"xggit/internal/feature/logs"
	"xggit/internal/filereading"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func readerFactForTest(m *readerMount, mode string) *readerSummary {
	if m.file != nil {
		return fileReaderActualFact(m, mode)
	}
	return textReaderFact(m, m.text.View(m.reading), mode)
}

func readerRun(t *testing.T, b readerBinding, mode string, edit func(*readerInput)) cmdexec.Result {
	t.Helper()
	r := b.send(mode, "test", edit)
	if r.Status != "completed" || r.Error != nil || r.Target == nil || readerFact.In(*r.Target) == nil || len(r.Receipts) != 1 {
		t.Fatalf("reader command not committed: %+v", r)
	}
	m, err := b.app.readerMount(b.args)
	if err != nil {
		t.Fatal(err)
	}
	actual := readerFactForTest(m, mode)
	if !reflect.DeepEqual(readerFact.In(r.Receipts[0].Effects[0].After), actual) {
		t.Fatalf("receipt not actual reading state: %+v / %+v", readerFact.In(r.Receipts[0].Effects[0].After), actual)
	}
	return r
}

func TestReaderMountScopesAndActualReceipts(t *testing.T) {
	for _, scope := range []string{"source", "old", "new", "artifact", "diagnostic", "definition", "command-output"} {
		t.Run(scope, func(t *testing.T) {
			a, _, p, _ := keyboardFixture(t)
			body := "cat cat\nCat\nend\n"
			setBodySourceFixture(p, textCode("test.txt", []byte(body)))
			setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer(body), New: editor.NewBuffer(body)}})
			args := readerInput{Scope: "page", Target: scope}
			switch scope {
			case "source":
				p.installPageState(p.WithPreview(1))
			case "artifact":
				p.installPageState(p.WithKind("artifact"))
				args.Target = "source"
			case "diagnostic":
				setLogs(a, func(v *logs.Saved) { v.Diagnostics = true })
				showLogRecord(a, diagnostic.Entry{ID: 1, Run: "r", Detail: &diagnostic.Detail{Stdout: []byte(body)}}, "stdout")
				args = readerInput{Scope: "diagnostic", Target: "source"}
			case "definition":
				id := "user.reader-test"
				a.commandLibrary = a.commandLibrary.WithVisibility(true, a.commandLibrary.Session())
				a.commandLibrary = a.commandLibrary.WithSelected(id)
				a.commandBook.Book = a.commandBook.Restore(savedDefinitionDrafts{Editing: id, Drafts: map[string]*definitionDraft{id: {ID: id, Source: &body}}})
				a.commandBook.texts = map[string]*commandText{id: newCommandText("definition.json", body)}
				args = readerInput{Scope: "definition", Source: id, Target: "source"}
			case "command-output":
				a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
				a.commandPanel.State = a.commandPanel.WithForm("ui.state", a.commandPanel.Values())
				a.commandPanel.output = commandTextFixture("output.json", []byte(body))
				args = readerInput{Scope: "command-output", Target: "source"}
			}
			b := a.bindReader(args)
			readerRun(t, b, "find", func(a *readerInput) { a.Query = cmdexec.Text("cat"); a.CaseSensitive = cmdexec.Bool(true) })
			readerRun(t, b, "find.move", func(a *readerInput) { a.Direction = "next" })
			readerRun(t, b, "find.move", func(a *readerInput) { a.Direction = "previous" })
			readerRun(t, b, "find.all", nil)
			reading := func() stdreader.ReadingState {
				current, err := a.readerMount(b.args)
				if err != nil {
					t.Fatal(err)
				}
				if current.file != nil {
					return bodyReaderViewForTest(t, p, args.Target).Reading
				}
				return current.reading
			}
			cursor := func() UIContentPosition {
				current, err := a.readerMount(b.args)
				if err != nil {
					t.Fatal(err)
				}
				view, err := readerState(current)
				if err != nil {
					t.Fatal(err)
				}
				return view.Cursor
			}
			if r := reading(); r.FindOpen || len(r.Selections) != 2 {
				t.Fatal("select-all-find regressed", r)
			}
			readerRun(t, b, "goto", func(a *readerInput) { a.Line = "3" })
			before := cursor()
			readerRun(t, b, "goto", func(a *readerInput) { a.Line = ""; a.LineSet = true })
			if got := reading().GoToText; got != "" {
				t.Fatal("empty goto draft lost", got)
			}
			readerRun(t, b, "goto", func(a *readerInput) { a.Line = "3" })
			if cursor() != before {
				t.Fatal("goto draft executed before apply")
			}
			readerRun(t, b, "goto.apply", nil)
			if cursor().Line != 3 {
				t.Fatal("wrong goto target", cursor())
			}
			if scope == "definition" && a.commandBook.Draft(args.Source).Reading == nil {
				t.Fatal("definition reading not snapshotted")
			}
			state := a.UIState()
			again := a.UIState()
			if state.Token != again.Token || !reflect.DeepEqual(state.Readers, again.Readers) {
				t.Fatal("reader query changed reading")
			}
		})
	}
}

func TestReaderLateCallbacksCannotChangeReplacementOrClosedPage(t *testing.T) {
	a, s, p, _ := keyboardFixture(t)
	p.installPageState(p.WithPreview(1))
	b := a.pageReader(p, "source")
	setBodySourceFixture(p, textCode("replacement.go", []byte("replacement")))
	r := b.send("find", "test", func(a *readerInput) { a.Query = cmdexec.Text("old query") })
	if r.Status != "rejected" || p.fileBodyReadingValue().Code.FindOpen {
		t.Fatal("late callback applied to replacement", r)
	}
	b = a.pageReader(p, "source")
	s.pages = workspacenav.Tabs[*page]{}
	s.workPages = nil
	if r := b.send("goto", "test", nil); r.Status != "rejected" {
		t.Fatal("closed page accepted", r)
	}
}

func TestReaderUIShortcutAndToolbarShareCommandPath(t *testing.T) {
	for _, side := range []string{"source", "old", "new"} {
		t.Run(side, func(t *testing.T) {
			a, _, p, tt := keyboardFixture(t)
			body := strings.Repeat("cat cat\n", 20)
			setBodySourceFixture(p, textCode("test.go", []byte(body)))
			setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer(body), New: editor.NewBuffer(body)}})
			label := "新文本"
			if side == "source" {
				p.installPageState(p.WithPreview(1))
				label = "文本内容"
			} else if side == "old" {
				label = "旧文本"
			}
			installFileBodyFixture(p)
			settleKeyboard(tt)
			if side == "old" {
				themeRun(t, a, "content.goto", textExample{Target: "old"})
				themeRun(t, a, "content.goto.close", textExample{Target: "old"})
			}
			focusBodyForTest(a, p)
			_ = label
			settleKeyboard(tt)
			before := a.commands.Len()
			tt.Key(ui.Cmd, ui.KeyF)
			settleKeyboard(tt)
			if a.commands.Len() <= before {
				t.Fatal("native find shortcut bypassed commands", a.error)
			}
			opened, _ := a.UICommandResult(a.commands.LatestID())
			if opened.CommandID != "reader.control" || len(opened.Receipts) == 0 {
				t.Fatal("native find did not enter reader command", opened)
			}
			tt.Type("cat")
			settleKeyboard(tt)
			if r := bodyReaderViewForTest(t, p, side).Reading; !r.FindOpen || r.Find != "cat" {
				t.Fatal("query did not reach explicit side", r, a.error)
			}
			if err := tt.Click(a.tr("下一个匹配")); err != nil {
				t.Fatal(err)
			}
			settleKeyboard(tt)
			last, ok := a.UICommandResult(a.commands.LatestID())
			if !ok || last.CommandID != "reader.control" || len(last.Receipts) == 0 {
				t.Fatal("toolbar bypassed", last)
			}
			data, _ := json.Marshal(last.Receipts)
			if strings.Contains(string(data), body) {
				t.Fatal("reader receipt retained buffer")
			}
		})
	}
}

func TestReaderFocusRequestIsNotReplayedAfterRemount(t *testing.T) {
	for _, mode := range []string{"find.open", "goto"} {
		t.Run(mode, func(t *testing.T) {
			a, _, p, _ := keyboardFixture(t)
			p.installPageState(p.WithPreview(1))
			setBodySourceFixture(p, textCode("test.go", []byte("cat cat\nend\n")))
			binding := a.pageReader(p, "source")
			shown := true
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Children(func() {
					ui.Button(c, "Other focus").Height(24)
					if shown {
						renderFileBodyTextFixture(t, c, a, p, nil)
					}
				})
			}, 600, 300)
			readerRun(t, binding, mode, nil)
			settleKeyboard(tt)
			label := "查找文本"
			if mode == "goto" {
				label = "跳转到行"
			}
			if !tt.Focused(label) {
				t.Fatal("explicit request did not focus its field")
			}
			shown = false
			settleKeyboard(tt)
			if err := tt.Click("Other focus"); err != nil {
				t.Fatal(err)
			}
			settleKeyboard(tt)
			count := a.commands.Len()
			shown = true
			settleKeyboard(tt)
			if !tt.Focused("Other focus") || a.commands.Len() != count {
				t.Fatal("remount replayed old focus or a semantic operation")
			}
			readerRun(t, binding, mode, nil)
			settleKeyboard(tt)
			if !tt.Focused(label) {
				t.Fatal("a new explicit focus request was lost")
			}
		})
	}
}

func TestReaderCommandOutputQueryCannotInvalidateItself(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
	a.commandPanel.State = a.commandPanel.WithForm("ui.state", a.commandPanel.Values())
	a.commandPanel.output = commandTextFixture("state.json", []byte("first"))
	before := a.UIState()
	a.commandPanel.output = newCommandText("state.json", "second")
	after := a.UIState()
	if before.Token != after.Token {
		t.Fatal("output generation changed global UI token")
	}
	if len(before.Readers) != 1 || len(after.Readers) != 1 || before.Readers[0].Token == after.Readers[0].Token {
		t.Fatal("output reader lacks independent document token")
	}
	a.setCommandPanelResult(cmdexec.Result{CommandID: "ui.state", Data: after})
	if strings.Contains(a.commandPanel.JSON(), `"scope": "command-output"`) {
		t.Fatal("ui.state output recursively describes its own generation")
	}
	if got := a.commandPanel.result.Data.(UIStateSnapshot); len(got.Readers) != 1 {
		t.Fatal("external query snapshot lost its reader descriptor")
	}
}

func TestReaderNativeOpenEditAndRepeatSemantics(t *testing.T) {
	a, _, p, _ := keyboardFixture(t)
	p.installPageState(p.WithPreview(1))
	setBodySourceFixture(p, textCode("test.txt", []byte("cat cat cat\n")))
	r := p.fileBodyReadingValue().Code
	r.Selections = []editor.Selection{{Anchor: 4, Head: 7}}
	restoreBodySourceFixture(p, r)
	b := a.pageReader(p, "source")
	readerRun(t, b, "find.open", nil)
	if got := p.fileBodyReadingValue().Code; got.Find != "cat" || got.Selections[0].Anchor != 4 {
		t.Fatal("native selected query seed lost", got)
	}
	for _, q := range []string{"ca", "cat"} {
		readerRun(t, b, "find.edit", func(a *readerInput) { a.Query = cmdexec.Text(q) })
		if got := p.fileBodyReadingValue().Code.Selections[0].Anchor; got != 4 {
			t.Fatal("typing advanced instead of editing", q, got)
		}
	}
	readerRun(t, b, "find.close", nil)
	readerRun(t, b, "find.move", func(a *readerInput) { a.Direction = "next" })
	if got := p.fileBodyReadingValue().Code; got.FindOpen || got.Selections[0].Anchor != 8 {
		t.Fatal("repeat after closing changed behavior", got)
	}
}

func TestReaderDiffFieldShortcutKeepsExplicitSide(t *testing.T) {
	a, _, p := operationFixture(t)
	p.installPageState(p.WithPath("test.go"))
	setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer("cat cat cat\n"), New: editor.NewBuffer("cat cat cat\n")}})
	themeRun(t, a, "content.find", textExample{Target: "new", Query: cmdexec.Text("cat")})
	themeRun(t, a, "content.find", textExample{Target: "old", Query: cmdexec.Text("cat")})
	beforeNew := bodyReaderViewForTest(t, p, "new").Reading.Selections
	beforeOld := bodyReaderViewForTest(t, p, "old").Reading.Selections
	tt := ui.NewTester(func(c *ui.Context) { renderFileBodyTextFixture(t, c, a, p, nil) }, 700, 240)
	settleKeyboard(tt)
	field, ok := tt.Find("查找文本")
	if !ok || field.X > 350 {
		t.Fatal("old find field not found", field)
	}
	tt.ClickAt(field.X+field.W/2, field.Y+field.H/2)
	tt.Key(ui.Cmd, ui.KeyG)
	settleKeyboard(tt)
	if !reflect.DeepEqual(bodyReaderViewForTest(t, p, "new").Reading.Selections, beforeNew) || reflect.DeepEqual(bodyReaderViewForTest(t, p, "old").Reading.Selections, beforeOld) {
		t.Fatal("old input shortcut operated on new side")
	}
	last, _ := a.UICommandResult(a.commands.LatestID())
	if last.Target == nil || readerFact.In(*last.Target).Side != "old" {
		t.Fatal("wrong explicit side receipt", last)
	}
}

func TestReaderNonPageCannotForgeDiffSide(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
	a.commandPanel.output = commandTextFixture("result", []byte("cat"))
	for _, side := range []string{"old", "new", "other"} {
		r := a.invokeCommand("reader.control", "test", readerInput{Scope: "command-output", Target: side, Mode: "find"})
		if r.Status != "rejected" || palette.ReadingValue(a.commandPanel.Reading()).FindOpen {
			t.Fatal("fake side accepted", side, r)
		}
	}
}

type readerSummary = body.ReaderSummary

var readerFact = body.ReaderFact

func fileReaderFact(m *readerMount, view filereading.View, mode string) *readerSummary {
	reading := view.Reading
	reading.X, reading.Y, reading.AnchorLine, reading.AnchorOffset = 0, 0, 0, 0
	reading.GoToOrigin = nil
	return &readerSummary{Scope: m.args.Scope, Source: m.args.Source, Side: m.args.Target, Identity: m.identity, Mode: mode, StateKey: cmdkernel.Key(reading), FindOpen: reading.FindOpen, GoToOpen: reading.GoToOpen, LineCount: view.LineCount}
}
func fileReaderActualFact(m *readerMount, mode string) *readerSummary {
	view, err := m.file.ReaderView(m.args.Target, m.page.fileBodyReadingValue())
	if err != nil {
		return nil
	}
	return fileReaderFact(m, view, mode)
}
func textReaderFact(m *readerMount, view readingcontrol.TextView, mode string) *readerSummary {
	r := readingcontrol.CloneReading(view.Reading)
	r.X, r.Y, r.AnchorLine, r.AnchorOffset = 0, 0, 0, 0
	r.GoToOrigin = nil
	return &readerSummary{Scope: m.args.Scope, Source: m.args.Source, Side: m.args.Target, Identity: m.identity, Mode: mode, StateKey: cmdkernel.Key(r), FindOpen: r.FindOpen, GoToOpen: r.GoToOpen, LineCount: view.LineCount}
}

func TestMountedLineWireAndControlKey(t *testing.T) {
	v := readerInput{Scope: "page", Mode: "goto", Page: "p", Target: "source"}
	check := func(wire, identity string) {
		t.Helper()
		raw, key := cmdexec.EncodeControlArgs(v)
		// invokeCommand accepts the closed interface, while the projection
		// above has a concrete request. Both must preserve an explicit clear.
		var input cmdexec.Payload = v
		if string(cmdexec.EncodeArgs(input)) != wire || string(cmdexec.EncodeArgs(&v)) != wire {
			t.Fatal("reader bridge lost a supplied line")
		}
		sum := sha256.Sum256([]byte(identity))
		if string(raw) != wire || string(cmdexec.EncodeArgs(v)) != wire || key != fmt.Sprintf("%x", sum) {
			t.Fatal(string(raw), key)
		}
	}
	const open = `{"scope":"page","mode":"goto","page":"p","target":"source"}`
	const entered = `{"scope":"page","line":"23","mode":"goto","page":"p","target":"source"}`
	check(open, open)
	v.LineSet = true
	check(`{"scope":"page","mode":"goto","page":"p","target":"source","line":""}`, open)
	v.Line = "23"
	check(entered, entered)
}
