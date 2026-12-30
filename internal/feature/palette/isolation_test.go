package palette

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/commandschema"
	"xggit/internal/feature"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
)

func TestDraftInputAndCatalogValuesCannotAlias(t *testing.T) {
	var b Book
	if b.Drafts() != nil || b.Entry("absent") != nil || b.Ready("absent") != nil || b.SameDraft("missing", &Draft{}) {
		t.Fatal("empty book")
	}
	if b.Unavailable("blocked").Status() != "blocked" || b.Status() != "" {
		t.Fatal("unavailable status")
	}
	id := "user.slot"
	items := []Entry{{ID: id, Raw: json.RawMessage("{}"), Record: &commandschema.Definition{ID: id}, Issues: []commandschema.Issue{{Location: "first"}}}}
	b = b.WithEntries(items)
	items[0].Issues[0].Location = "outside"
	other := Book{}.WithCatalog(b)
	if other.Entry(id).Issues[0].Location != "first" || other.Ready(id) != nil {
		t.Fatal("invalid record escaped")
	}
	other.Entry(id).Issues[0].Location = "elsewhere"
	if b.Entry(id).Issues[0].Location != "first" || other.Entry(id).Issues[0].Location != "first" {
		t.Fatal("issue was shared")
	}
	b = b.WithDrafts(map[string]*Draft{id: {ID: id}, "bad": nil})
	input := stdreader.ReadingState{Folds: [][2]int{{0, 2}}, Y: 22}
	read := b.WithReading(id, input)
	input.Folds[0][1] = 4
	if b.Draft(id).Reading != nil || read.Draft(id).Reading.Folds[0][1] != 2 || read.Draft(id).Reading.Y != 22 || read.Draft("bad") != nil {
		t.Fatal("captured reading escaped")
	}
	applied := read.WithReaderAction(id, input, false, false)
	if applied.Draft(id).FocusSerial() != 0 || applied.Draft(id).ReaderEpoch() != 1 || read.Draft(id).ReaderEpoch() != 0 || applied.Draft(id).Reading.Folds[0][1] != 4 {
		t.Fatal(applied)
	}
}
func TestPanelValuesPreserveIndependentVersions(t *testing.T) {
	p := State{}.WithField("name", "value").WithVisibility(false, 12)
	if p.InputSession() != 0 || p.Fact().Session != 12 || p.Value("name") != "value" {
		t.Fatal(p)
	}
	p = p.WithVisibility(true, 13).WithVisibility(true, 13)
	p = p.WithField("key", "another")
	if p.InputSession() != 1 || p.Values()["name"] != "value" || p.Save().Values["key"] != "another" {
		t.Fatal(p)
	}
	p = p.WithReaderAction(stdreader.ReadingState{Y: 2}, true, true)
	p = p.WithReaderAction(stdreader.ReadingState{Y: 4}, true, false)
	if p.Reading().Y != 4 || p.FocusSerial() != 1 || !p.Reveal() {
		t.Fatal(p)
	}
	restored := p.Restore(p.Save(), p.Values())
	if restored.FocusSerial() != 0 || restored.Reveal() || restored.ReadingVersion() != 3 {
		t.Fatal(restored)
	}
	restored.outputLimited = true
	if r := restored.RestoreReading(SavedPanel{}); r.Reading() == nil || r.Expanded() {
		t.Fatal(r)
	}
	if p.OutputToken("run", "v", false) != "" {
		t.Fatal("missing output")
	}
	l := Library{}.WithFilter("user", "query", "one").WithSelected("item").WithVisibility(true, 5)
	copy := l.WithSource("archived")
	if l.Source() != "user" || l.Kind() != "query" || l.Query() != "one" || l.Selected() != "item" || copy.Source() != "archived" || l.Fact().Session != 5 {
		t.Fatal(l)
	}
	if closed := l.Close(7); closed.Open() || closed.Revision() != l.Revision()+1 || closed.Session() != 7 || !l.Open() {
		t.Fatal(closed)
	}
	v := &Change{edit: func(*Book, *Library, string) { t.Fatal("applied unchanged edit") }}
	if v.Guarded() {
		t.Fatal(v)
	}
	v.Apply(Book{}, l, p, "")
	if k, e := v.Persist(nil); k != "" || e != nil {
		t.Fatal(k, e)
	}
}
func TestOpeningRequiresARealTargetAndSelectsOnlyWhenNeeded(t *testing.T) {
	h := sample()
	if _, err := open(h, OpenArgs{}); err != nil {
		t.Fatal(err)
	}
	if open := h.proposed.Opening(true); open.Panel != "commands" || open.Operation || !h.proposed.changed || h.proposed.Guarded() {
		t.Fatal(h.proposed)
	}
	h.install(t, "")
	if h.w.Panel.ID() != "ui.state" || h.w.Panel.Value("state") != "false" || h.w.Book.Revision() != 0 {
		t.Fatal(h.w.Panel)
	}
	if _, e := open(h, OpenArgs{Target: "custom.action", Fields: []cmdexec.FormField{{Name: "state", Value: "true"}, {Name: "extra", Value: ""}, {Name: "choice", Value: ""}}}); e != nil {
		t.Fatal(e)
	}
	h.install(t, "")
	prior := h.w.Panel
	if prior.ID() != "custom.action" || prior.Value("state") != "true" || prior.InputSession() != 2 || h.w.Book.Revision() != 0 {
		t.Fatal(prior)
	}
	if _, e := open(h, OpenArgs{}); e != nil || h.proposed.changed {
		t.Fatal(e, h.proposed)
	}
	h.install(t, "")
	if !reflect.DeepEqual(prior, h.w.Panel) {
		t.Fatal("reopened panel changed inputs")
	}
	if _, e := open(h, OpenArgs{Target: prior.ID()}); e != nil || !h.proposed.changed {
		t.Fatal(e)
	}
	h.install(t, "")
	if h.w.Panel.Value("state") != "false" {
		t.Fatal("explicit selection retained an old draft")
	}
	h.w.Panel = State{}.WithForm("custom.action", nil)
	if _, e := open(h, OpenArgs{}); e != nil || !h.proposed.changed {
		t.Fatal(e)
	}
	h.install(t, "")
	if h.w.Panel.ID() != "custom.action" {
		t.Fatal(h.w.Panel)
	}
	h.w.Panel = h.w.Panel.WithVisibility(true, 1)
	if _, err := form(h, FormArgs{Mode: "edit", Target: "custom.action", Fields: []cmdexec.FormField{{Name: "state", Value: "false"}}}); err != nil || h.proposed.changed {
		t.Fatal(err, h.proposed)
	}
	h.install(t, "")
	if _, err := form(h, FormArgs{Mode: "select", Target: "custom.action"}); err != nil || !h.proposed.changed {
		t.Fatal(err)
	}
	h.install(t, "")
	if _, err := form(h, FormArgs{Mode: "edit", Fields: make([]cmdexec.FormField, 129)}); err == nil || err.Error() != "参数草稿过多" {
		t.Fatal(err)
	}
	if _, err := open(h, OpenArgs{Fields: []cmdexec.FormField{{Name: "choice", Value: "one"}}}); err == nil || err.Error() != "预填参数需要命令 ID" {
		t.Fatal(err)
	}
	if _, err := open(h, OpenArgs{Target: "unknown"}); err == nil || err.Error() != "未知表单命令" {
		t.Fatal(err)
	}
}
func TestUserFormConsultsOnlyThePublishedSchema(t *testing.T) {
	h := sample()
	d := &commandschema.Definition{ID: "user.valid", Parameters: []commandschema.Input{{Name: "repository", Type: "string"}}}
	h.w.Book = h.w.Book.WithEntries([]Entry{{ID: d.ID, Record: d}, {ID: "opaque"}})
	h.defaults = nil
	if _, err := form(h, FormArgs{Mode: "select", Target: "opaque"}); err == nil {
		t.Fatal("opaque")
	}
	if _, err := form(h, FormArgs{Mode: "select", Target: d.ID, Fields: []cmdexec.FormField{{Name: "repository", Value: "a"}}}); err != nil {
		t.Fatal(err)
	}
	h.install(t, "")
	if h.w.Panel.Value("repository") != "a" {
		t.Fatal(h.w.Panel)
	}
	h.w.Panel = h.w.Panel.WithVisibility(true, 1)
	if _, err := form(h, FormArgs{Mode: "edit", Fields: []cmdexec.FormField{{Name: "repository", Value: "b"}}}); err != nil || !h.proposed.Native().bind {
		t.Fatal(err)
	}
	h.install(t, "")
	h.w.Book = Book{}
	if _, err := form(h, FormArgs{Mode: "edit", Fields: []cmdexec.FormField{{Name: "repository", Value: "b"}}}); err == nil || err.Error() != "请选择表单命令" {
		t.Fatal(err)
	}
	h.Closes = true
	calls := []func() (feature.Intent[Host], error){
		func() (feature.Intent[Host], error) { return prepareNew(h, Edit{}) },
		func() (feature.Intent[Host], error) { return prepareLibraryOpen(h, LibraryArgs{}) },
		func() (feature.Intent[Host], error) { return output(h, OutputArgs{}) },
		func() (feature.Intent[Host], error) { return form(h, FormArgs{}) },
		func() (feature.Intent[Host], error) { return open(h, OpenArgs{}) },
	}
	for _, call := range calls {
		if _, e := call(); e == nil || e.Error() != "应用正在关闭" || h.proposed != nil {
			t.Fatal(e)
		}
	}
}
func TestOutputGuardInputs(t *testing.T) {
	yes := cmdexec.Bool(true)
	h := sample()
	p := State{resultJSON: "{}", resultKey: "saved", outputLimited: true, outputExpanded: true}
	h.w.Panel = p
	if h.w.OutputToken() != "" || p.OutputToken("a", "b", false) != "" {
		t.Fatal("unguarded output")
	}
	h.w.Output = readingcontrol.NewCodeText("state.json", "{}")
	if _, e := output(h, OutputArgs{}); e == nil {
		t.Fatal("missing expanded")
	}
	for _, alter := range []func(*State){
		func(s *State) { s.resultKey = "" }, func(s *State) { s.resultJSON = "" }, func(s *State) { s.outputLimited = false }, func(s *State) { s.resultJSON = "bad" },
	} {
		copied := p
		alter(&copied)
		h.w.Panel = copied
		if _, e := output(h, OutputArgs{Expanded: yes}); e == nil || h.proposed != nil {
			t.Fatal(copied)
		}
	}
	h.w.Panel = p
	if _, e := output(h, OutputArgs{Expanded: yes}); e != nil || h.proposed.changed || h.proposed.output != nil {
		t.Fatal(e)
	}
	h.w.Output = nil
	if _, e := output(h, OutputArgs{Expanded: yes}); e == nil {
		t.Fatal("missing live document")
	}
	padded := []byte(strings.Repeat(" ", PreviewBytes+1) + "{}")
	if v, ok := p.WithResult(padded); !ok || !v.Limited() || v.Expanded() || v.JSON() != string(padded) {
		t.Fatal("changed full output")
	}
	small, _ := p.WithResult([]byte(`{"b":3}`))
	if path, text := small.Document(); path != "state.json" || text != small.JSON() || small.Limited() || small.Expanded() {
		t.Fatal(path, small)
	}
}
func TestAdditionalSubmissionTypes(t *testing.T) {
	v := State{}.WithForm("typed", map[string]string{"x": "a", "strings": `["two"]`})
	data := v.Arguments([]feature.Parameter{{Name: "x", Type: "string"}, {Name: "strings", Type: "string[]"}, {Name: "executable", Type: "string"}}, nil, nil)
	if string(data) != `{"executable":"","strings":["two"],"x":"a"}` {
		t.Fatal(string(data))
	}
	if d := UserDefaults([]feature.Parameter{{Name: "a", Type: "string", Required: true}}); len(d) != 0 {
		t.Fatal(d)
	}
}
func TestOperandsFollowOnlyInstalledCatalog(t *testing.T) {
	id := "user.action"
	row := Entry{ID: id, Record: &commandschema.Definition{ID: id, Steps: []commandschema.Step{{Command: "clipboard.copy", Arguments: []byte(`{"kind":"hash"}`)}}}}
	original := Book{}.WithEntries([]Entry{row})
	row.Record.Steps[0].Arguments = []byte(`{"kind":"cli-usage"}`)
	next := original.WithCatalog(Book{}.WithEntries([]Entry{row}))
	check := func(b Book, want string) {
		t.Helper()
		got := ""
		b.Operands(id, func(op commandschema.Operand) { got = op.Value("kind", nil) })
		if got != want {
			t.Fatal(got, want)
		}
	}
	check(original, "hash")
	check(next, "cli-usage")
	row.Record.Archived = true
	check(original.WithEntries([]Entry{row}), "")
	check(Book{}, "")
}
