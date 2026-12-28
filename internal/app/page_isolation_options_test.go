package app

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/pages"
	"xggit/internal/workspacesnapshot"
)

func TestPageIsolationReadingOptionsDefaultsAndBackground(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	other := newPage(p.repo, "other", "history")
	s.pages.Append(other)
	a.initializeSessionReadingOptions(s)
	before, defaults := a.effectiveReadingOptions(p), a.prefs
	readRun(t, a, wait, "editor.configure", displayExample{Scope: "page", Page: other.ID(), Columns: "1", Wrap: cmdexec.Bool(true), Whitespace: cmdexec.Bool(true)})
	if a.effectiveReadingOptions(other).Layout != 1 || !a.effectiveReadingOptions(other).Wrap || a.effectiveReadingOptions(p) != before || s.current() != p {
		t.Fatal("page options leaked or activated background")
	}
	if !reflect.DeepEqual(a.prefs, defaults) {
		t.Fatal("page options changed application defaults")
	}
	saved := checkpoints.page.Decoded(checkpoints.page.Encoded(capturePage(other)))
	restored := newPage(p.repo, "restored", "history")
	applyPageInputs(restored, saved)
	if a.effectiveReadingOptions(restored) != a.effectiveReadingOptions(other) {
		t.Fatal("page options lost in durable codec")
	}
	readRun(t, a, wait, "editor.configure", displayExample{Scope: "defaults", Columns: "1", Wrap: cmdexec.Bool(true), Context: "full"})
	if a.effectiveReadingOptions(p) != before || a.pageDiffContext(p) != before.Context {
		t.Fatal("default change retroactively changed existing page")
	}
	next := newPage(p.repo, "next", "history")
	a.initializePageReadingOptions(next, nil)
	if a.effectiveReadingOptions(next).Layout != 1 || a.pageDiffContext(next) != "full" {
		t.Fatal("new page did not use new defaults")
	}
	inherited := newPage(p.repo, "inherited", "history")
	a.initializePageReadingOptions(inherited, p)
	if a.effectiveReadingOptions(inherited) != before {
		t.Fatal("source page options not inherited")
	}
	inherited.readingOptions.Wrap = !before.Wrap
	if a.effectiveReadingOptions(p) != before {
		t.Fatal("new page aliases source options")
	}
}

func TestIndependentWrapSettingsMigrationAndPageCommands(t *testing.T) {
	a, p, wait := readingFixture(t)
	if err := os.WriteFile(prefPath(), []byte(`{"Wrap":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	a.load()
	layout := a.UIState().Layout
	if !layout.DiffWrap || !layout.SourceWrap || layout.BlameWrap || layout.SearchContextWrap || layout.MarkdownCodeWrap || layout.CommandOutputWrap {
		t.Fatal("legacy preferences", layout)
	}
	var legacy workspacesnapshot.AppPageReadingOptions
	if err := json.Unmarshal([]byte(`{"Wrap":true}`), &legacy); err != nil {
		t.Fatal(err)
	}
	p.readingOptions = pages.RestoreReadingOptions(&legacy)
	if !p.readingOptions.SourceWrap || !p.readingOptions.Wrap {
		t.Fatal("legacy page lost wrap")
	}

	other := newPage(p.repo, "other", "history")
	s := a.current()
	s.pages.Append(other)
	a.initializeSessionReadingOptions(s)
	change := func(view string, wrap bool) {
		t.Helper()
		readRun(t, a, wait, "editor.configure", displayExample{Scope: "page", Page: p.ID(), WrapEditor: view, Wrap: cmdexec.Bool(wrap)})
	}
	change("diff", false)
	if o := a.effectiveReadingOptions(p); o.Wrap || !o.SourceWrap {
		t.Fatal(o)
	}
	change("source", false)
	change("diff", true)
	if o := a.effectiveReadingOptions(p); !o.Wrap || o.SourceWrap {
		t.Fatal(o)
	}
	if o := a.effectiveReadingOptions(other); !o.Wrap || !o.SourceWrap {
		t.Fatal("sibling changed", o)
	}
	if rest := pages.RestoreReadingOptions(pages.SaveReadingOptions(p.readingOptions)); *rest != *p.readingOptions {
		t.Fatal("split page lost on restore", rest)
	}
	if r := a.ExecuteUICommand(a.pageExportRequest("editor.configure", displayExample{Scope: "page", Page: p.ID(), WrapEditor: "source", Columns: "1"})); r.Error == nil {
		t.Fatal("accepted wrap target without a value")
	}
	change("", false)
	if o := a.effectiveReadingOptions(p); o.Wrap || o.SourceWrap {
		t.Fatal("old command did not set both", o)
	}
}
