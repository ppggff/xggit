package logs

import (
	"context"
	"math"
	"strings"
	"testing"
	"xggit/internal/gitread"

	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
	"xggit/internal/logui"
	"xggit/internal/logview"
	"xggit/internal/stdreader"
	"xggit/internal/stdwidgets"

	"github.com/egoist/mygo/ui/editor"
)

func frame() Frame {
	return Frame{Text: func(key string) string { return key }, Task: func(operation string) string { return "task " + operation }, Reader: Reader{Token: "reader", Source: "source"}}
}

// used is a control of the frame as its component reports it.
func used(p Panel, kind logview.ActionKind, value string) logui.Action {
	v, d := p.Model.Values(), p.Model.Detail()
	return logui.Action{Kind: kind, Scene: v.Scene, Token: v.Token, DetailScene: d.Scene, ReaderToken: d.ReaderToken, ReaderVersion: d.ReaderVersion, Value: value}
}

func TestControlsNameTheirCommands(t *testing.T) {
	h := opened(t)
	p := h.engine.Panel(h, frame())
	filter := used(p, logview.Filter, "all")
	filter.Name = "source"
	for _, c := range []struct {
		action    logui.Action
		id, holds string
		continues bool
	}{
		{filter, "diagnostics.filter", `"source":"all"`, true},
		{used(p, logview.ClearAssociation, ""), "diagnostics.filter", `"action":"","`, false},
		{used(p, logview.ClearFilters, ""), "diagnostics.filters.clear", "", false},
		{used(p, logview.Follow, ""), "diagnostics.follow", `"enabled":false`, false},
		{used(p, logview.Refresh, ""), refreshCommand, "", false},
		{used(p, logview.Close, ""), closeCommand, "", false},
		{used(p, logview.Clean, "expired"), cleanCommand, `"mode":"expired"`, false},
		{used(p, logview.Copy, "section"), copyCommand, `"scope":"section"`, false},
		{used(p, logview.Export, "record"), exportCommand, `"scope":"record"`, false},
		{used(p, logview.SelectRecord, h.key("3")), "diagnostics.select", h.key("3"), false},
		{used(p, logview.SelectTask, h.key("1")), "diagnostics.task", h.key("1"), false},
		{used(p, logview.CloseDetail, ""), "diagnostics.detail.close", "", false},
		{used(p, logview.Section, "stdin"), "diagnostics.section", `"section":"stdin"`, false},
		{used(p, logview.Wrap, ""), "diagnostics.wrap", `"enabled":false`, false},
	} {
		got, err := h.engine.Resolve(h, p, c.action)
		if err != nil || got.Command != c.id || got.Continues != c.continues || !strings.Contains(string(got.Arguments), c.holds) || !strings.Contains(string(got.Arguments), p.token) {
			t.Fatal(c.id, got, err)
		}
	}
	for _, c := range []logui.Action{used(p, logview.SelectTask, h.key("2")), used(p, logview.SelectRecord, "missing/1"), used(p, logview.Filter, "x"), used(p, 0, "")} {
		if got, err := h.engine.Resolve(h, p, c); err == nil {
			t.Fatal("accepted a control that is not there", got)
		}
	}
}

func TestOldFrameControlsNothing(t *testing.T) {
	other := diagnostic.New()
	t.Cleanup(func() { other.Close(context.Background()) })
	for name, change := range map[string]func(h *fakeHost){
		"session":   (*fakeHost).replace,
		"store":     func(h *fakeHost) { h.store = other },
		"closing":   func(h *fakeHost) { h.closing = true },
		"condition": func(h *fakeHost) { h.engine.State.console.Query = "other" },
	} {
		h := opened(t)
		p := h.engine.Panel(h, frame())
		if err := h.engine.Check(h, p, true); err != nil {
			t.Fatal(err)
		}
		if change(h); h.engine.Check(h, p, false) == nil {
			t.Fatal("accepted a frame from before a change of", name)
		}
	}
	h := opened(t)
	p := h.engine.Panel(h, frame())
	h.engine.State.bodyVersion++
	if h.engine.Check(h, p, false) != nil || h.engine.Check(h, p, true) == nil {
		t.Fatal("a new text concerns the record only")
	}
	if _, err := h.engine.Resolve(h, p, used(p, logview.Reader, "")); err == nil {
		t.Fatal("searched another text")
	}
	h.engine.State.bodyVersion--
	for mode, continues := range map[string]bool{"find.edit": true, "goto": true, "find.move": false} {
		v := used(p, logview.Reader, "")
		v.Reader = logui.ReaderIntent{Mode: mode, Query: "alpha", HasQuery: true}
		if got, err := h.engine.Resolve(h, p, v); err != nil || got.Command != "reader.control" || got.Continues != continues || !strings.Contains(string(got.Arguments), `"query":"alpha"`) {
			t.Fatal(mode, got, err)
		}
	}
	for name, edit := range map[string]func(*logui.Action){
		"version": func(v *logui.Action) { v.ReaderVersion++ }, "text": func(v *logui.Action) { v.ReaderToken = "other" }, "record": func(v *logui.Action) { v.DetailScene = "other" },
	} {
		v := used(p, logview.Reader, "")
		if _, err := h.engine.Resolve(h, p, v); err != nil {
			t.Fatal(err)
		}
		edit(&v)
		if _, err := h.engine.Resolve(h, p, v); err == nil {
			t.Fatal("searched another", name)
		}
	}
	for _, kind := range []logview.ActionKind{logview.CloseDetail, logview.Section, logview.Wrap, logview.Copy, logview.Export} {
		v := used(p, kind, "section")
		v.DetailScene = "other"
		if got, err := h.engine.Resolve(h, p, v); err == nil {
			t.Fatal("used a control of another record", got)
		}
	}
	h.engine.State.bodyVersion++
	h.engine.Next(h, &p)
	if h.engine.Check(h, p, true) != nil {
		t.Fatal("the next control of the same frame was refused")
	}
}

func TestComponentReportsOnlyWhereItsUserIs(t *testing.T) {
	h := opened(t)
	l := &h.engine
	l.State = l.State.withReading("stderr", stdreader.ReadingState{Find: "chosen"})
	p := l.Panel(h, frame())
	d := p.Model.Detail()
	body := func(edit func(*logui.BodyReading)) logui.Report {
		v := logui.BodyReading{Identity: d.ReaderToken, Version: d.ReaderVersion, Reading: stdreader.ReadingState{Find: "forged", FindOpen: true, Y: 14, Selections: []editor.Selection{{Anchor: 1, Head: 3}}}}
		edit(&v)
		return logui.Report{HasBody: true, Body: v}
	}
	if err := l.Install(p, body(func(*logui.BodyReading) {}), true); err != nil {
		t.Fatal(err)
	}
	if r := l.State.reading("stderr"); r.Find != "chosen" || r.FindOpen || r.Y != 14 || len(r.Selections) != 1 || r.Selections[0].Head != 3 {
		t.Fatal("the component decided what to search", r)
	}
	for name, edit := range map[string]func(*logui.BodyReading){
		"identity":  func(v *logui.BodyReading) { v.Identity = "other" },
		"version":   func(v *logui.BodyReading) { v.Version++ },
		"selection": func(v *logui.BodyReading) { v.Reading.Selections[0].Head = 900 },
		"position":  func(v *logui.BodyReading) { v.Reading.Y = math.NaN() },
		"offset":    func(v *logui.BodyReading) { v.Reading.Y = -1 },
		"column":    func(v *logui.BodyReading) { v.Reading.X = -1 },
	} {
		if l.Install(p, body(edit), true) == nil {
			t.Fatal("accepted a wrong", name)
		}
	}
	list := func(row int, version uint64) logui.Report {
		return logui.Report{HasReading: true, Reading: logui.Reading{Position: stdwidgets.ListPosition{Row: row, Offset: 2}, Version: version}}
	}
	if l.Install(p, list(-1, l.State.version), false) == nil || l.Install(p, list(1, l.State.version+1), false) == nil || l.Install(p, list(1, l.State.version), true) == nil {
		t.Fatal("accepted a wrong list position")
	}
	l.State.anchor = h.key("3")
	l.task.Busy = true
	if err := l.Install(p, list(1, l.State.version), false); err != nil || l.State.anchor == "" {
		t.Fatal("forgot the record to scroll to before it was read", err)
	}
	l.task.Busy = false
	if err := l.Install(p, list(2, l.State.version), false); err != nil || l.State.anchor != "" || l.State.position.Row != 2 {
		t.Fatal("did not follow the list", err, l.State.position)
	}
	h.run(t, "diagnostics.select", `{"target":"`+h.key("3")+`"}`)
	if l.Install(p, body(func(*logui.BodyReading) {}), true) == nil {
		t.Fatal("a reading crossed to another record")
	}
}

// fakeComponent reports whatever a test sets.
type fakeComponent struct {
	scene string
	list  logui.Reading
	body  logui.BodyReading
}

func (c *fakeComponent) ConsoleReading() (string, logui.Reading, bool) { return c.scene, c.list, true }
func (c *fakeComponent) BodyReading(string) (logui.BodyReading, bool)  { return c.body, true }

// scrolled is an opened record whose component reports positions that the
// state does not have yet.
func scrolled(t *testing.T) (*fakeHost, *fakeComponent) {
	t.Helper()
	h := opened(t)
	l := &h.engine
	c := &fakeComponent{}
	l.Mount(c)
	p := l.Panel(h, frame())
	l.Drawn(p)
	c.scene = p.Model.Values().Scene
	c.list = logui.Reading{Position: stdwidgets.ListPosition{Row: 1, Offset: 3}, Version: l.State.version}
	c.body = logui.BodyReading{Identity: p.Model.Detail().ReaderToken, Version: l.State.bodyVersion, Reading: stdreader.ReadingState{Y: 14, Find: "forged"}}
	if err := l.Install(p, logui.Report{HasBody: true, Body: logui.BodyReading{Identity: c.body.Identity, Version: c.body.Version}}, true); err != nil {
		t.Fatal(err)
	}
	if _, ok := l.DrawnText(); !ok {
		t.Fatal("the drawn text is unknown")
	}
	return h, c
}

func TestSavingAsksTheComponentWhereItsUserIs(t *testing.T) {
	h, _ := scrolled(t)
	l := &h.engine
	v := l.Save().Logs
	if v.Position.Row != 1 || v.Position.Offset != 3 || v.Anchor != Key(l.rows()[1].entry) || v.Reading["stderr"].Y != 14 || v.Reading["stderr"].Find != "" {
		t.Fatal("lost where the user is", v)
	}
	for name, edit := range map[string]func(l *Engine, c *fakeComponent){
		"console":      func(_ *Engine, c *fakeComponent) { c.scene = "other" },
		"list version": func(_ *Engine, c *fakeComponent) { c.list.Version++ },
	} {
		h, c := scrolled(t)
		if edit(&h.engine, c); h.engine.Save().Logs.Position.Row != 0 {
			t.Fatal("saved the position of another", name)
		}
	}
	for name, edit := range map[string]func(l *Engine, c *fakeComponent){
		"text":         func(_ *Engine, c *fakeComponent) { c.body.Identity = "other" },
		"text version": func(_ *Engine, c *fakeComponent) { c.body.Version++ },
		"reading":      func(l *Engine, c *fakeComponent) { l.State.bodyVersion++; c.body.Version++ },
		"section":      func(l *Engine, _ *fakeComponent) { l.State.console.Detail.Section = "stdin" },
		"record":       func(l *Engine, _ *fakeComponent) { l.State.console.Detail.Key = "other/1" },
	} {
		h, c := scrolled(t)
		edit(&h.engine, c)
		if _, ok := h.engine.DrawnText(); ok {
			t.Fatal("took the position of another", name)
		}
	}
}

func TestRestoreEndsWhatWasThere(t *testing.T) {
	h, _ := scrolled(t)
	l := &h.engine
	w := l.own(h, h.store)
	l.task, l.follow = cmdexec.Slot{Busy: true, Seq: 4}, cmdexec.Slot{Busy: true, Seq: 9}
	v := l.Save()
	v.Logs.DetailID = 3
	l.Restore(v)
	if l.task.Busy || l.follow.Busy || l.watch != nil || w.ctx.Err() == nil {
		t.Fatal("the reading of the last window goes on")
	}
	if l.record.loaded || l.record.entry.ID != 3 || l.record.entry.Detail != nil || l.mounted != (mounted{}) {
		t.Fatal("shows the record of the last window", l.record)
	}
}

func TestRepositoryReportAndRecordColors(t *testing.T) {
	v := gitread.Capabilities{GitVersion: "test", ObjectFormat: "sha1", PartialClone: true}
	if r := RepositoryReport("", v, false, true); r != "unrecorded · test · sha1 · bare=false · shallow=true · partial=unknown" {
		t.Fatal(r)
	}
	v.PartialCloneKnown = true
	if r := RepositoryReport("id", v, true, false); r != "id · test · sha1 · bare=true · shallow=false · partial=true" {
		t.Fatal(r)
	}
	if RecordColor(false, "warn") != "#653600" || RecordColor(true, "error") != "#ffb4bb" || RecordColor(false, "unknown") != "" {
		t.Fatal("record colors")
	}
}

func TestLogPanelValidatesOwnInputsAndEventSources(t *testing.T) {
	v := Panel{Model: logview.New(logview.Values{}, logview.Detail{FindKey: "find@A", GoToKey: "goto@A"}, logview.Body{}, nil, nil, nil, nil)}
	for _, key := range []string{"diagnostic/query", "find@A", "goto@A"} {
		if err := v.CheckInput(key); err != nil {
			t.Fatal(key, err)
		}
	}
	for _, key := range []string{"", "find@B", "operations/filter"} {
		if err := v.CheckInput(key); err == nil || err.Error() != "未知日志输入组件" {
			t.Fatal(key, err)
		}
	}
	if (Panel{}).CheckInput("") == nil {
		t.Fatal("hidden reader registered the empty key")
	}
	for _, source := range []string{"button", "shortcut", "internal", "menu"} {
		if err := CheckSource(source); err != nil {
			t.Fatal(source, err)
		}
	}
	for _, source := range []string{"", "script", "Shortcut"} {
		if err := CheckSource(source); err == nil || err.Error() != "未知日志事件来源" {
			t.Fatal(source, err)
		}
	}
}
