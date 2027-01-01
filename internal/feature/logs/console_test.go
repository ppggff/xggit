package logs

import (
	"reflect"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/stdreader"
)

func TestDecisionBelongsToTheConsoleItWasPreparedFor(t *testing.T) {
	h := fixture(t)
	l := &h.engine
	for name, change := range map[string]func(){
		"session":   h.replace,
		"condition": func() { l.State.console.Query = "other" },
		"task":      func() { l.task.Seq++ },
		"follow":    func() { l.follow.Seq++ },
		"closing":   func() { h.closing = true },
	} {
		before, task, follow := l.State, l.task, l.follow
		v, e, err := h.prepare("diagnostics.filter", `{"query":"prepared"}`)
		if err != nil {
			t.Fatal(name, err)
		}
		change()
		changed := l.Console()
		if v.Apply(h, e) == nil || l.Console() != changed || len(h.kinds(e)) != 0 {
			t.Fatal("changed another console:", name)
		}
		l.State, l.task, l.follow, h.closing = before, task, follow, false
	}
	if e := h.run(t, "diagnostics.filter", `{"query":"prepared"}`); l.State.Query() != "prepared" || !reflect.DeepEqual(h.kinds(e), []string{"log.filters.applied"}) {
		t.Fatal(l.Console(), h.kinds(e))
	}
	if e := h.run(t, "diagnostics.filter", `{"query":"prepared"}`); len(h.kinds(e)) != 0 {
		t.Fatal("recorded a change that did not happen", h.kinds(e))
	}
}

func TestSelectedRecordIsACopy(t *testing.T) {
	h := fixture(t)
	l := &h.engine
	l.State.readings = map[string]stdreader.ReadingState{"stdout": {Find: "of another record"}}
	h.run(t, "diagnostics.select", `{"target":"`+h.key("2")+`"}`)
	h.run(t, "diagnostics.section", `{"section":"stdout"}`)
	at, _ := l.find(h.key("2"))
	at.Detail.Stdout[0] = '!'
	text, err := l.Text(h.Run())
	if err != nil || text.Text.String()[0] != 'A' || text.Reading.Find != "" {
		t.Fatal(err, text)
	}
	if _, _, err := h.prepare("diagnostics.select", `{"target":"missing/1"}`); err == nil {
		t.Fatal("opened a record that is not there")
	}
}

func TestOpenedRecordStaysAsItWasWhenTheListIsReadAgain(t *testing.T) {
	h := fixture(t)
	l := &h.engine
	h.run(t, "diagnostics.select", `{"target":"`+h.key("2")+`"}`)
	h.run(t, "diagnostics.section", `{"section":"stdout"}`)
	before, err := l.Text(h.Run())
	if err != nil {
		t.Fatal(err)
	}
	entries := h.entries()
	entries[2].Result, entries[2].Detail.Stdout = "changed", []byte("other")
	l.Adopt(NewSnapshot(h.store.Run(), nil, entries))
	if e, _ := l.find(h.key("2")); e.Result != "changed" {
		t.Fatal("the list was not read again")
	}
	after, err := l.Text(h.Run())
	if err != nil || l.record.entry.Result != "ok" || after.Text != before.Text {
		t.Fatal("the opened record followed the list", l.record.entry.Result, err)
	}
}

func TestClosingStopsOnlyItsOwnReading(t *testing.T) {
	h := fixture(t)
	l := &h.engine
	w := l.own(h, h.store)
	stopped := 0
	l.follow = cmdexec.Slot{Busy: true, Seq: 9}
	l.task = cmdexec.Slot{Busy: true, Seq: 4, OnResult: func(error) {
		l.follow = cmdexec.Slot{Busy: true, Seq: 11, Cancel: func() { stopped++ }}
	}}
	if intent, err := CloseConsole(h, "stale", true); err == nil || intent != nil || !l.State.Shown() || !l.task.Busy || !l.follow.Busy || w.ctx.Err() != nil {
		t.Fatal("stale dismissal disturbed active readers", err)
	}
	e := h.run(t, closeCommand, `{}`)
	if l.State.Shown() || l.task.Busy || w.ctx.Err() == nil || l.watch != nil || len(h.kinds(e)) != 3 {
		t.Fatal("the console was not closed", h.kinds(e))
	}
	if stopped != 0 || !l.follow.Busy {
		t.Fatal("stopped a reading that started later")
	}
}

func TestOffersEndWithTheStateTheyWereMadeFor(t *testing.T) {
	h := fixture(t)
	token := h.engine.Token(h.Run())
	h.run(t, "diagnostics.follow", `{"enabled":true,"projectionToken":"`+token+`"}`)
	for id, arguments := range map[string]string{
		"diagnostics.follow": `{"enabled":false`, "diagnostics.filter": `{"query":"x"`, refreshCommand: `{"projectionToken":""`, openCommand: `{"projectionToken":""`, cleanCommand: `{"mode":"all"`, exportCommand: `{"scope":"filtered"`, copyCommand: `{"scope":"filtered"`,
	} {
		if _, _, err := h.offer(id, arguments+`,"projectionToken":"`+token+`"}`); err == nil {
			t.Fatal("accepted an old offer:", id)
		}
		if _, _, err := h.offer(id, arguments+`,"projectionToken":"`+h.engine.Token(h.Run())+`"}`); err != nil {
			t.Fatal(id, err)
		}
	}
}

func TestClosingAHiddenConsoleDoesNothing(t *testing.T) {
	h := fixture(t)
	h.run(t, closeCommand, `{}`)
	before := h.engine.State
	if e := h.run(t, closeCommand, `{}`); len(h.kinds(e)) != 0 || h.engine.State.console != before.console {
		t.Fatal("closed twice", h.kinds(e))
	}
}
