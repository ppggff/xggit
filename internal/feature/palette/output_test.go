package palette

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
	"xggit/internal/cmdexec"
	"xggit/internal/commandview"
	"xggit/internal/feature"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
)

func TestOutputUsesTheOriginalResultAndReading(t *testing.T) {
	h := sample()
	p := h.w.Panel
	if p.OutputDisabled() == "" || p.OutputToken("run", "doc", true) != "" {
		t.Fatal("empty result")
	}
	if _, e := output(h, OutputArgs{Expanded: cmdexec.Bool(true)}); e == nil {
		t.Fatal("empty output")
	}
	small, changed := p.WithResult([]byte(`{"name":"好"}`))
	if !changed || small.Limited() || small.JSON() != "{\n  \"name\": \"好\"\n}" {
		t.Fatal(small)
	}
	p2, changed := small.WithReading(&stdreader.ReadingState{Y: 2}).WithResult([]byte(`{"name":"好"}`))
	if changed || p2.Reading().Y != 2 {
		t.Fatal(p2)
	}
	lots := strings.Repeat(`{"a":0},`, 4400)
	padded := []byte("[" + lots + "null]")
	if len(padded) >= PreviewBytes {
		t.Fatal(len(padded))
	}
	if a, _ := p.WithResult(padded); !a.Limited() {
		t.Fatal("indentation expanded past the preview limit")
	}
	raw := []byte(`{"title":"` + strings.Repeat("甲乙", PreviewBytes/4) + `"}`)
	p, changed = p2.WithResult(raw)
	if !changed || !p.Limited() || p.Expanded() || p.OutputDisabled() != "" || p.JSON() != string(raw) || p.Reading() != nil || p.OutputKey() == "" {
		t.Fatal("limited result")
	}
	path, text := p.Document()
	if path != "state-preview.txt" || len(text) > PreviewBytes || len(text) < PreviewBytes-3 || !utf8.ValidString(text) {
		t.Fatal(path, len(text))
	}
	h.w.Panel = p.WithVisibility(true, 3)
	h.w.OutputID = "body"
	h.w.Output = readingcontrol.NewCodeText(path, text)
	token := h.w.OutputToken()
	if token == "" {
		t.Fatal("missing output identity")
	}
	if _, e := output(h, OutputArgs{Expanded: cmdexec.Bool(true), ProjectionToken: "stale"}); e == nil || h.capture != "" {
		t.Fatal("stale output")
	}
	h.failure = fmt.Errorf("capture")
	if _, err := output(h, OutputArgs{Expanded: cmdexec.Bool(true)}); err != h.failure {
		t.Fatal(err)
	}
	h.failure = nil
	if _, e := output(h, OutputArgs{Expanded: cmdexec.Bool(true), ProjectionToken: token}); e != nil {
		t.Fatal(e)
	}
	v := h.proposed
	before, after, kind, changed := v.Effect()
	_, _, _, doc := v.Native()
	b, f := feature.PanelFact.In(before), feature.PanelFact.In(after)
	if !v.Guarded() || !changed || kind != "command.output.applied" || !b.Visible || b.OutputExpanded || !f.OutputExpanded || f.Key != p.OutputKey() || b.OutputBytes != h.w.Output.Len() || doc == nil || f.OutputBytes != doc.Len() || f.Bytes != len(raw) || h.capture != "command-output" {
		t.Fatal("facts were detached from the observed document")
	}
	other := h.w
	other.OutputID = "replacement"
	move := h.w
	move.Panel = p.WithReading(&stdreader.ReadingState{Find: "new"})
	if v.Check(h.w, true) == nil || v.Check(other, false) == nil || v.Check(move, false) == nil || v.Check(h.w, false) != nil {
		t.Fatal("owner, closing or native reading guard")
	}
	h.install(t, "")
	if !h.w.Panel.Expanded() || h.w.Panel.Reading() == nil || h.w.Panel.JSON() != string(raw) || h.w.OutputToken() == token {
		t.Fatal("publication")
	}
	if _, e := output(h, OutputArgs{Expanded: cmdexec.Bool(true)}); e != nil || h.proposed.changed {
		t.Fatal("idempotent expansion", e)
	}
	restored := p.RestoreReading(SavedPanel{Reading: &stdreader.ReadingState{Y: 42}, OutputExpanded: true})
	if !restored.Expanded() || restored.Reading().Y != 42 || small.RestoreReading(SavedPanel{OutputExpanded: true}).Expanded() {
		t.Fatal("restore")
	}
	if path, full := restored.Document(); path != "state.json" || len(full) < len(raw) {
		t.Fatal("failed expansion")
	}
}
func TestLibraryProjectionAndOriginalStoreFences(t *testing.T) {
	h := sample()
	bad := SavedLibrary{Query: strings.Repeat("x", LibraryQueryLimit+1), Kind: "unknown", Source: "unknown", Selected: strings.Repeat("x", 129), ListY: -1, DetailsY: float32(math.Inf(1))}
	l := Library{}.Restore(bad)
	if got := l.Save(); got != (SavedLibrary{Kind: "all", Source: "all", Selected: "ui.state"}) || l.ListVersion() != 1 || l.DetailsVersion() != 1 || l.RevealSerial() != 0 || l.Session() != 1 || l.Revision() != 1 {
		t.Fatal(got, l)
	}
	h.w.Library = l.WithList(commandview.Reading{Y: 33}).WithDetails(commandview.Reading{Y: 20})
	if _, e := library(h, opLibrarySelect, LibraryArgs{Target: "custom.action"}); e == nil {
		t.Fatal("closed library")
	}
	if _, e := library(h, opLibraryOpen, LibraryArgs{Target: "bogus"}); e == nil {
		t.Fatal("unknown target")
	}
	token := h.w.LibraryToken()
	args := LibraryArgs{Target: "custom.action", Query: cmdexec.Text("code"), Kind: "action", Source: "builtin", ProjectionToken: token}
	if _, e := library(h, opLibraryOpen, args); e != nil {
		t.Fatal(e)
	}
	v := h.proposed
	before, after, kind, ok := v.Effect()
	if !ok || !v.Guarded() || kind != "panel.opened" || feature.PanelFact.In(before).Session != 1 || feature.PanelFact.In(after).Session != 2 {
		t.Fatal(before, after, kind)
	}
	mismatch := h.w
	mismatch.Storage = "other"
	if v.Check(mismatch, false) == nil {
		t.Fatal("replaced catalog")
	}
	mismatch = h.w
	mismatch.Library = mismatch.Library.WithQuery("other")
	if v.Check(mismatch, false) == nil {
		t.Fatal("replaced view")
	}
	h.install(t, "")
	l = h.w.Library
	if !l.Open() || l.Query() != "code" || l.Source() != "builtin" || l.Kind() != "action" || l.List().Y != 0 || l.Details().Y != 0 || l.ListVersion() != 2 || l.DetailsVersion() != 2 || l.Session() != 2 || l.RevealSerial() != 1 || l.Selected() != "custom.action" || l.Fact().Key != feature.PanelFact.In(after).Key {
		t.Fatal(l)
	}
	for _, bad := range []LibraryArgs{{}, {Query: cmdexec.Text(strings.Repeat("a", LibraryQueryLimit+1))}, {Source: "x"}, {Kind: "x"}, {Kind: "all", ProjectionToken: token}} {
		if _, e := library(h, opLibraryFilter, bad); e == nil {
			t.Fatal(bad)
		}
	}
	if _, e := library(h, opLibrarySelect, LibraryArgs{Target: "ui.state"}); e == nil {
		t.Fatal("selection outside projection")
	}
	if _, e := library(h, opLibraryFilter, LibraryArgs{Query: cmdexec.Text(""), Kind: "all", Source: "all"}); e != nil {
		t.Fatal(e)
	}
	h.install(t, "")
	if h.w.Library.Selected() != l.Selected() || h.w.Library.DetailsVersion() != 2 || h.w.Library.ListVersion() != 3 || h.w.Library.RevealSerial() != 1 {
		t.Fatal(h.w.Library)
	}
	closed := h.w.Library.Closed().Closed()
	if closed.Session() != 3 || closed.Open() || closed.Revision() != h.w.Library.Revision()+1 || h.w.Library.Close(6).Session() != 6 {
		t.Fatal(closed)
	}
}

func TestSuggestionsKeepAnExactMatchAfterTheLimit(t *testing.T) {
	s := NewSuggestions("z")
	for i := 0; i < 205; i++ {
		s.Add(fmt.Sprintf("x%03d", i))
	}
	if s.Needle() != "z" || len(s.Values()) != 0 {
		t.Fatal("unexpected candidate")
	}
	s.Add("z")
	if s.Needle() != "" {
		t.Fatal("late match")
	}
	values := s.Values()
	if len(values) != 200 || values[0] != "x000" || values[199] != "x199" {
		t.Fatal(len(values))
	}
	values[0] = "tampered"
	if s.Values()[0] != "x000" {
		t.Fatal("borrowed result")
	}
	small := NewSuggestions("other")
	small.Add("one", "two", "one", "")
	small.ShowAll()
	if !slices.Equal(small.Values(), []string{"one", "two"}) {
		t.Fatal(small.Values())
	}
}
