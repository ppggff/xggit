package palette

import (
	"slices"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
	"xggit/internal/commandview"
	"xggit/internal/feature"
)

func TestCommandBodyAndExecutionIdentities(t *testing.T) {
	text := func(s string) string { return "tr:" + s }
	d := ReaderDisplay{Scope: "command-output", Repository: "repo", Page: "page", Source: "user.cmd", Side: "left", FocusToken: "editor", FocusKind: "find", FocusSerial: 7, Family: "Example", Size: 16}
	out := d.Describe(commandview.Body{Identity: "output"}, text)
	want := "reader/" + cmdkernel.Key(struct{ Scope, Repository, Page, Source, Side, Kind string }{"command-output", "repo", "page", "user.cmd", "left", "find"})
	if !out.ReadOnly || out.FindKey != want || out.FindKey == out.GoToKey || out.Label != "tr:命令结果 JSON" || out.FontFamily != "monospace" || out.FontSize != 11 || out.FocusSerial != 0 {
		t.Fatal(out)
	}
	d.Scope = "definition"
	doc := d.Describe(commandview.Body{Identity: "editor"}, text)
	if doc.ReadOnly || doc.Label != "tr:命令定义 JSON" || doc.Source != d.Source || doc.FindKey == out.FindKey || doc.FocusKind != "find" || doc.FocusSerial != 7 || doc.FontFamily != d.Family || doc.FontSize != 16 {
		t.Fatal(doc)
	}
	if got := PanelToken("r", "f", "o", "s", "c", 3); got != cmdkernel.Key(struct {
		Run, Form, Result, Source, Context string
		Session                            uint64
	}{"r", "f", "o", "s", "c", 3}) {
		t.Fatal(got)
	}
	if Labels(text)["执行命令"] != "tr:执行命令" || !slices.Contains(IconNames(), "run") {
		t.Fatal("missing execute action")
	}
}

func TestPanelDescriptionAndVisibleParameters(t *testing.T) {
	w := sample().w
	display := PanelDisplay{Panel: commandview.Panel{Scene: "s", Token: "t"}, Caption: "result", Text: w.Text}
	if empty := display.Describe(State{}, CommandList{}, cmdexec.Result{}); empty.Caption != "" || empty.Scope != "应用" || empty.HasResult {
		t.Fatal(empty)
	}
	display.HasRepository, display.HasPage, display.Repository, display.Path, display.Title = true, true, "r", "p", "tab"
	choices := CommandList{Builtins: [][4]string{{"x", "X", "action", "blocked"}}, Users: []feature.CommandSpec{{ID: "y", Title: "Y"}}}
	state := State{id: "x", values: map[string]string{"choice": "one"}, open: true, resultJSON: "large", outputLimited: true}
	v := display.Describe(state, choices, cmdexec.Result{CommandID: "y", Status: "accepted", Error: &cmdkernel.Error{Message: "failure"}})
	if v.Scope != "r · p · tab" || v.Caption != "result" || !v.Running || v.Error != "failure" || !v.HasResult || v.OutputHint == "" || v.Commands[0].Label != "X · x · blocked" || v.Commands[1].Label != "Y · y" {
		t.Fatal(v)
	}
	calls := 0
	form := FormDisplay{
		Locale: "en", Translate: func(locale, text string) string { return locale + ":" + text }, Visible: When(FormField),
		Extra: func(field string) string { return "all" }, Disabled: func(feature.CommandSpec) string { return "blocked" },
		Lifetime:    func(key string) string { calls++; return key + "/1" },
		Suggestions: func(id, name string) Candidates { return Candidates{IDs: []string{id + "/" + name}} }, Label: func(id, s string) string { return id + ":" + s },
	}
	if form.Fill(&v, state, feature.CommandSpec{}, false) || v.CommandLabel != "x" || v.Disabled != "en:所选命令已不可用" || calls != 0 {
		t.Fatal(v)
	}
	spec := feature.CommandSpec{Title: "Demo", Parameters: []feature.Parameter{{Name: "projectionToken"}, {Name: "choice", Title: "Pick", Type: "string", Enum: []string{"one", "two"}, Required: true}}}
	if !form.Fill(&v, state, spec, true) || calls != 1 || len(v.Fields) != 1 || v.CommandLabel != "en:Demo · x" || v.Disabled != "blocked" {
		t.Fatal(v)
	}
	f := v.Fields[0]
	if f.Label != "en:Pick" || f.Title != "en:Pick *" || f.Lifetime != "commands/argument/choice/1" || f.Value != "one" || len(f.Choices) != 3 || f.Choices[0].Label != "en:all" || f.Choices[2].ID != "two" || f.Suggestions[0].Label != "x:x/choice" {
		t.Fatal(f)
	}
	form.Suggestions = func(string, string) Candidates {
		return Candidates{IDs: []string{"second", "first"}, Labels: map[string]string{"first": "#1", "second": "#2"}}
	}
	form.Label = func(string, string) string { t.Fatal("re-read a named object"); return "" }
	v = commandview.Panel{}
	if !form.Fill(&v, state, spec, true) || v.Fields[0].Suggestions[0].Label != "#2" || v.Fields[0].Suggestions[1].ID != "first" {
		t.Fatal("labels must stay with the submitted IDs", v.Fields)
	}
}

func TestLibrarySelectionMetadataAndEditorDiagnostics(t *testing.T) {
	w := sample().w
	commands := CommandList{Builtins: [][4]string{{"ui.state", "State", "query", ""}}}
	display := LibraryDisplay{Text: w.Text, Scene: "scene", QueryLifetime: "q", NoRowHover: true,
		Disabled: func(string) string { return "blocked" },
		Builtin: func(id string) feature.CommandSpec {
			spec := feature.CommandSpec{ID: id, Title: "State", Disabled: "wait"}
			spec.Definition.Version = 2
			spec.Definition.Context.Page = true
			spec.Definition.Undo.Mode = "state"
			spec.Definition.Undo.Condition = "when allowed"
			return spec
		},
		Document: func(d *Draft) commandview.Body {
			return commandview.Body{Text: strings.ReplaceAll(*d.Source, "\r\n", "\n")}
		},
	}
	view := func(id string) (commandview.Values, *Draft) {
		w.Library = w.Library.Restore(SavedLibrary{Open: true, Selected: id, ListY: 9, DetailsY: 5})
		v := commandview.Values{}
		d := w.ProjectLibrary(&v, commands, display)
		if !v.Library.Open || v.Library.Scene != "scene" || v.Library.QueryLifetime != "q" || !v.Library.NoRowHover || v.Library.List.Y != 9 || v.Library.Details.Y != 5 || v.Library.Token == "" {
			t.Fatal(v.Library)
		}
		return v, d
	}
	v, _ := view("missing")
	if !v.Library.Missing || v.Library.CanOpen || v.Library.Rows[0].Label != "State · ui.state" {
		t.Fatal(v.Library)
	}
	text := "{\r\n  \"x\": @\r\n}"
	w.Book = Book{editing: "user.a", drafts: map[string]*Draft{"user.a": {ID: "user.a", Kind: "preset", Source: &text}}}
	v, d := view("ui.state")
	if !v.Library.CanOpen || !v.Library.CanInsert || v.Library.InsertTarget != "当前草稿" || !strings.Contains(v.Library.Metadata, "v2") || len(v.Library.Information) != 5 || v.Library.Information[1].Text != "需要活动页面" || d == nil || v.Definition.Visible || v.Definition.Token == "" {
		t.Fatal(v.Library, d)
	}
	v, d = view("user.a")
	if !v.Definition.Visible || v.Definition.CanSave || v.Definition.IssueLine != 2 || len(v.Source.Notes) == 0 || v.Source.Notes[0].Start != strings.Index(v.Source.Text, "@") || v.Source.Notes[0].End != v.Source.Notes[0].Start+1 || v.Definition.RunDisabled == "" {
		t.Fatal(v.Definition, v.Source.Notes)
	}
	*d.Source = "tamper"
	if *w.Book.Draft("user.a").Source != text || text == "tamper" {
		t.Fatal("draft alias")
	}
	w.Book.editing = ""
	v, _ = view("user.a")
	if !v.Library.User || !v.Library.CanEdit || v.Library.CanArchive || v.Library.CanOpen {
		t.Fatal(v.Library)
	}
	w.Book = Book{status: "offline", entries: []Entry{
		{ID: "user.a", Name: "A", Record: &commandschema.Definition{Revision: 4, Steps: []commandschema.Step{{Command: "ui.state"}}}},
		{ID: "user.b", Name: "B", Record: &commandschema.Definition{Revision: 5, Steps: []commandschema.Step{{Command: "user.a"}}}},
		{ID: "user.c", Record: &commandschema.Definition{Revision: 6, Archived: true}},
		{ID: "user.d", Issues: []commandschema.Issue{{Message: "unavailable"}}},
	}}
	v, _ = view("user.a")
	if l := v.Library; !l.CanEdit || !l.CanCopy || l.CanRestore || !l.CanArchive || !l.ArchiveDisabled || l.Revision != "4" || l.Title != "A" || l.Disabled != "blocked" || len(l.Information) != 6 || l.Information[3].Text != "B" || l.Information[5].Text != "offline" {
		t.Fatal(l)
	}
	v, _ = view("user.c")
	if !v.Library.CanRestore || v.Library.CanArchive {
		t.Fatal(v.Library)
	}
	v, _ = view("user.d")
	if v.Library.CanCopy || v.Library.CanEdit || v.Library.Information[0].Text != "unavailable" || !v.Library.Information[0].Warning {
		t.Fatal(v.Library)
	}
}

func TestEnumLabelsKeepTheRegisteredSpellingAndLocale(t *testing.T) {
	tr := func(locale, text string) string { return locale + "/" + text }
	for value, want := range map[string]string{
		"commit": "提交", "message": "提交信息", "author": "作者", "committer": "提交者", "pickaxe": "代码变更", "ref": "提交 ID / 引用", "code": "版本代码",
		"hash": "提交 ID", "branch": "分支或标签", "path": "文件路径", "date": "日期范围",
		"sidebar": "侧栏", "details": "详情", "files": "文件栏", "replace": "替换选集", "toggle": "切换选中", "range": "区间选择", "ranges": "区间组合", "add": "加入选集", "remove": "移出选集",
		"": "保持当前值", "extension": "extension",
	} {
		if got := EnumLabel(value, "en", tr); got != "en/"+want {
			t.Fatalf("%q: %q", value, got)
		}
	}
}
