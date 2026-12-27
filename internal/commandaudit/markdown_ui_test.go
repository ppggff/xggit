package commandaudit

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestMarkdownBoundaryRejectsHelperClosuresSharedReferencesAndExecutors(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/markdownui/nested/helper.go", `import a "xggit/internal/app";var owner *a.App`, "imports authority"},
		{"internal/markdownui/nested/helper.go", `import x "xggit/internal/previewexec";func helper(){_=x.New}`, "imports authority"},
		{"internal/markdownui/helper.go", `func New(hidden func()){}`, "receives callback"},
		{"internal/markdownui/helper.go", `func New(hidden map[string]string){}`, "accepts shared container"},
		{"internal/markdownui/helper.go", `type Hidden map[string]string;func New(name string,client Client,hidden Hidden){}`, "API contract permits hidden"},
		{"internal/markdownui/helper.go", `func New(name string,client Client,hidden error){}`, "receives behavioral error"},
		{"internal/markdownui/helper.go", `type Box struct{Hidden chan func()}`, "hides authority carrier"},
		{"internal/markdownui/helper.go", `type Callback func()`, "aliases callback"},
		{"internal/markdownui/helper.go", `import u "github.com/egoist/mygo/ui";func helper(){_=u.ReadBitmapFile}`, "unreviewed SDK entry"},
		{"internal/markdownui/helper.go", `func helper(c *Context){c.WriteClipboard("x")}`, "executes outside semantic port"},
		{"internal/markdownui/view.go", `func(r *Runtime)mermaid(){owner:=r;go func(){owner.helper()}()}`, "worker captures owner"},
		{"internal/markdownui/view.go", `func(r *Runtime)mermaid(){go func(){client.RenderDiagram(source,dark);helper()}()}`, "worker calls authority helper"},
		{"internal/markdownui/view.go", `func(r *Runtime)diagramImage(){go func(){owner.helper()}()}`, "worker captures owner"},
		{"internal/markdownview/model.go", `type Values struct{Hidden []string}`, "field leaks writable container"},
		{"internal/markdownview/model.go", `func(s Snapshot)Heading()[]Heading{return s.headings}`, "returns shared container"},
		{"internal/markdownview/model.go", `func New(values Values,headings []Heading,blocks []CodeBlock)Snapshot{return Snapshot{values:values,headings:headings,blocks:blocks}}`, "retains constructor container"},
		{"internal/app/markdown_host.go", `func(a *App)markdownPreview(c *Context,p *page){helper(a)}`, "assembly constructs UI or executes helper"},
		{"internal/app/markdown_host.go", `func(a *App)markdownTOCButton(c *Context,p *page){p.toc.open=true}`, "assembly writes business state"},
		{"internal/app/markdown_host.go", `func(a *App)markdownPreview(c *Context,p *page){ui.Button(c,"x").OnClick(func(){a.ExecuteUICommand(req)})}`, "assembly captures business closure"},
	} {
		root := t.TempDir()
		writeSource(t, root, "base.go", fixture)
		path := filepath.Join(root, tc.file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package fixture\n"+tc.source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), tc.want) {
			t.Fatal("review hid Markdown authority", tc.source, Check(r, reviewed(r)))
		}
	}
}
func TestMarkdownCompilerRejectsMutableProjectionAndBusinessAPIArguments(t *testing.T) {
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("source unavailable")
	}
	root := filepath.Dir(filepath.Dir(filepath.Dir(source)))
	module, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	sums, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	probe := t.TempDir()
	const prefix = "xggit/internal/markdownui/compilerprobe"
	mod := strings.Replace(string(module), "module xggit\n", "module "+prefix+"\n", 1)
	mod = strings.Replace(mod, "=> ../mygo", "=> "+strconv.Quote(filepath.Join(root, "..", "mygo")), 1)
	mod += "\nrequire xggit v0.0.0\nreplace xggit => " + strconv.Quote(root) + "\n"
	for name, data := range map[string][]byte{"go.mod": []byte(mod), "go.sum": sums} {
		if err := os.WriteFile(filepath.Join(probe, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct{ source, want string }{
		{`import r "xggit/internal/readingcontrol";var _=r.NewText("x").buffer`, "unexported field buffer"},
		{`import r "xggit/internal/readingcontrol";var _=r.NewText("x").RequestFocus`, "has no field or method RequestFocus"},
		{`import r "xggit/internal/readingcontrol";var _=r.NewText("x").Reading`, "has no field or method Reading"},
		{`import k "xggit/internal/keyboardui";import v "xggit/internal/keyboardview";import c "xggit/internal/keyboardcommand";func probe(){k.RegisterShortcuts(nil,v.Shortcuts{},c.Client{});k.New().Components(k.Components{})}`, ""},
		{`import v "xggit/internal/keyboardview";var _=v.InputInstall{positions:nil}`, "unexported field positions"},
		{`import v "xggit/internal/keyboardview";var _=v.Shortcuts{entries:nil}`, "unexported field entries"},
		{`import k "xggit/internal/keyboardui";var _=k.New().inputs`, "unexported field inputs"},
		{`import k "xggit/internal/keyboardui";var business struct{Writable string};var _=k.Components{History:&business}`, "cannot use &business"},
		{`import c "xggit/internal/keyboardcommand";var _=c.Client{press:func(string)bool{return true}}`, "unexported field press"},
		{`import c "xggit/internal/keyboardcommand";var _=c.Client{}.Execute`, "has no field or method Execute"},
		{`import k "xggit/internal/keyboardui";var _=k.Components{Callback:func(){}}`, "unknown field Callback"},

		{`import v "xggit/internal/shellview";import u "xggit/internal/shellui";func probe(){u.New().RenderHeader(nil,v.Header{});u.New().RenderLayout(nil,v.Layout{})}`, ""},
		{`import v "xggit/internal/shellview";var _=v.Header{repositories:nil}`, "unexported field repositories"},
		{`import u "xggit/internal/shellui";var _=u.New().order`, "unexported field order"},
		{`import u "xggit/internal/shellui";var business struct{Writable string};func probe(){u.New().RenderHeader(nil,&business)}`, "cannot use &business"},
		{`import u "xggit/internal/shellui";var _=u.Slots{Callback:func(){}}`, "unknown field Callback"},

		{`import v "xggit/internal/detailview";import u "xggit/internal/detailui";func probe(){u.New().RenderDetail(nil,v.Snapshot{});u.RenderWorkspace(nil,v.Workspace{})}`, ""},
		{`import v "xggit/internal/detailview";var _=v.Snapshot{choices:nil}`, "unexported field choices"},
		{`import u "xggit/internal/detailui";var _=u.New().info`, "unexported field info"},
		{`import u "xggit/internal/detailui";var _=u.Source{runtime:nil}`, "unexported field runtime"},
		{`import u "xggit/internal/detailui";var business struct{Writable string};func probe(){u.New().RenderDetail(nil,&business)}`, "cannot use &business"},
		{`import u "xggit/internal/detailui";var _=u.Source{}.Install`, "has no field or method Install"},
		{`import u "xggit/internal/detailui";var _=u.Slots{Callback:func(){}}`, "unknown field Callback"},

		{`import v "xggit/internal/pageview";import u "xggit/internal/pageui";var _=u.New().RenderHeader(nil,v.Header{});var _=u.New().RenderMessage(nil,v.Message{});var _=u.New().RenderTag(nil,v.Tag{})`, ""},
		{`import v "xggit/internal/pageview";var _=v.Header{tabs:nil}`, "unexported field tabs"},
		{`import v "xggit/internal/pageview";var _=v.Message{values:v.MessageValues{}}`, "unexported field values"},
		{`import v "xggit/internal/pageview";var _=v.Tag{labels:nil}`, "unexported field labels"},
		{`import u "xggit/internal/pageui";var _=u.New().tags`, "unexported field tags"},
		{`import u "xggit/internal/pageui";var _=u.Source{runtime:nil}`, "unexported field runtime"},
		{`import u "xggit/internal/pageui";var business struct{Writable string};var _=u.New().RenderMessage(nil,&business)`, "cannot use &business"},
		{`import u "xggit/internal/pageui";var _=u.Report{Owner:nil}`, "unknown field Owner"},
		{`import u "xggit/internal/pageui";var _=u.Source{}.Install`, "has no field or method Install"},

		{`import v "xggit/internal/searchview";import u "xggit/internal/searchui";import c "xggit/internal/searchcommand";var _=u.New().Render(nil,v.Snapshot{},c.Client{})`, ""},
		{`import v "xggit/internal/searchview";var _=v.Document{rows:nil}`, "unexported field rows"},
		{`import v "xggit/internal/searchview";var _=v.Snapshot{selected:nil}`, "unexported field selected"},
		{`import v "xggit/internal/searchview";var _=v.MenuSnapshot{scope:"fake"}`, "unexported field scope"},
		{`import u "xggit/internal/searchui";var _=u.New().panes`, "unexported field panes"},
		{`import u "xggit/internal/searchui";var _=u.Source{runtime:nil}`, "unexported field runtime"},
		{`import u "xggit/internal/searchui";import c "xggit/internal/searchcommand";var business struct{Writable string};var _=u.New().Render(nil,&business,c.Client{})`, "cannot use &business"},
		{`import c "xggit/internal/searchcommand";var _=c.Client{selectIntent:nil}`, "unexported field selectIntent"},
		{`import c "xggit/internal/searchcommand";var _=c.Client{}.Execute`, "has no field or method Execute"},

		{`import v "xggit/internal/blameview";import u "xggit/internal/blameui";var _=u.New().Render(nil,v.Snapshot{})`, ""},
		{`import v "xggit/internal/blameview";var _=v.Document{rows:nil}`, "unexported field rows"},
		{`import v "xggit/internal/blameview";var _=v.Snapshot{document:v.Document{}}`, "unexported field document"},
		{`import u "xggit/internal/blameui";var business struct{Writable string};var _=u.New().Render(nil,&business)`, "cannot use &business"},
		{`import u "xggit/internal/blameui";var _=u.New().panes`, "unexported field panes"},
		{`import u "xggit/internal/blameui";var _=u.Source{runtime:nil}`, "unexported field runtime"},
		{`import u "xggit/internal/blameui";var _=u.Report{Callback:func(){}}`, "unknown field Callback"},

		{`import v "xggit/internal/filebodyview";import u "xggit/internal/filebodyui";var _=u.New().RenderText(nil,v.Snapshot{})`, ""},
		{`import v "xggit/internal/filebodyview";var _=v.Document{patch:nil}`, "unexported field patch"},
		{`import v "xggit/internal/filebodyview";var _=v.Snapshot{document:v.Document{}}`, "unexported field document"},
		{`import u "xggit/internal/filebodyui";var business struct{Writable string};var _=u.New().RenderText(nil,&business)`, "cannot use &business"},
		{`import u "xggit/internal/filebodyui";var _=u.New().readers`, "unexported field readers"},
		{`import u "xggit/internal/filebodyui";var _=u.Report{Owner:nil}`, "unknown field Owner"},
		{`import m "xggit/internal/filereading";var _=m.Model{source:nil}`, "unexported field source"},
		{`import m "xggit/internal/filereading";var _=new(m.Model).Buffer`, "has no field or method Buffer"},
		{`import m "xggit/internal/filereading";import u "xggit/internal/filebodyui";var _=u.New().Render(nil,new(m.Model))`, "cannot use new(m.Model)"},
		{`import u "xggit/internal/filebodyui";var _=u.Source{}.Install`, "has no field or method Install"},

		{`import v "xggit/internal/filetreeview";import u "xggit/internal/filetreeui";import c "xggit/internal/filetreecommand";var _=u.New().Render(nil,v.Snapshot{},c.Client{})`, ""},
		{`import v "xggit/internal/filetreeview";var _=v.Snapshot{nodes:nil}`, "unexported field nodes"},
		{`import u "xggit/internal/filetreeui";import c "xggit/internal/filetreecommand";var business struct{Writable string};var _=u.New().Render(nil,&business,c.Client{})`, "cannot use &business"},
		{`import u "xggit/internal/filetreeui";var _=u.New().panes`, "unexported field panes"},
		{`import u "xggit/internal/filetreeui";var _=u.ReadingSource{runtime:nil}`, "unexported field runtime"},
		{`import u "xggit/internal/filetreeui";var _=u.Action{Callback:func(){}}`, "unknown field Callback"},
		{`import c "xggit/internal/filetreecommand";var _=c.Client{describe:nil}`, "unexported field describe"},
		{`import c "xggit/internal/filetreecommand";var _=c.Action{Page:"foreign"}`, "unknown field Page"},
		{`import c "xggit/internal/filetreecommand";func f(p c.Actions){p.SelectFile("foreign-page","README.md")}`, "too many arguments"},
		{`import c "xggit/internal/filetreecommand";func f(p c.Actions){p.ExecuteUICommand()}`, "has no field or method ExecuteUICommand"},
		{`import c "xggit/internal/filetreecommand";var _=c.Client{}.Execute`, "has no field or method Execute"},

		{`import v "xggit/internal/historyview";import u "xggit/internal/historyui";import c "xggit/internal/historycommand";var _=u.New().Render(nil,v.Snapshot{},c.Client{})`, ""},
		{`import v "xggit/internal/historyview";var _=v.Snapshot{values:v.Values{}}`, "unexported field values"},
		{`import v "xggit/internal/historyview";import u "xggit/internal/historyui";var business struct{Writable string};var _=u.New().Render(nil,v.Snapshot{},&business)`, "cannot use &business"},
		{`import u "xggit/internal/historyui";var _=u.ReadingSource{runtime:nil}`, "unexported field runtime"},
		{`import u "xggit/internal/historyui";var _=u.New().panes`, "unexported field panes"},
		{`import c "xggit/internal/historycommand";var _=c.Client{selectIntent:nil}`, "unexported field selectIntent"},
		{`import c "xggit/internal/historycommand";var _=c.Client{}.Execute`, "has no field or method Execute"},
		{`import v "xggit/internal/navigationview";import u "xggit/internal/navigationui";var _=u.New().FilePicker(nil,v.Snapshot{})`, ""},
		{`import u "xggit/internal/navigationui";var business struct{Writable string};var _=u.New().FilePicker(nil,&business)`, "cannot use &business"},
		{`import u "xggit/internal/navigationui";var _=u.New().filePicker`, "has no field or method filePicker"},

		{`import v "xggit/internal/navigationview";import u "xggit/internal/navigationui";import c "xggit/internal/navigationcommand";var _=v.New(v.Values{},nil,nil).Values();var _=u.New().Sidebar(nil,v.Snapshot{},c.Sidebar{});var _=u.New().Navigator(nil,v.Snapshot{})`, ""},
		{`import v "xggit/internal/navigationview";var _=v.Snapshot{values:v.Values{}}`, "unexported field values"},
		{`import u "xggit/internal/navigationui";import c "xggit/internal/navigationcommand";var business struct{Writable string};var _=u.New().Sidebar(nil,&business,c.Sidebar{})`, "cannot use &business"},
		{`import u "xggit/internal/navigationui";var _=u.New(func(){})`, "too many arguments"},
		{`import u "xggit/internal/navigationui";var _=u.New().sidebar`, "has no field or method sidebar"},
		{`import u "xggit/internal/navigationui";var _=u.Action{Callback:func(){}}`, "unknown field Callback"},
		{`import v "xggit/internal/navigationview";import u "xggit/internal/navigationui";var _=u.Menu(nil,[]v.MenuItem{},func(){})`, "cannot use func()"},

		{`import v "xggit/internal/markdownview";import u "xggit/internal/markdownui";import r "xggit/internal/previewresource";var _=v.Snapshot{}.Values();var _=u.New("body",r.Client{},&u.DiagramBudget{})`, ""},
		{`import v "xggit/internal/markdownview";var _=v.Snapshot{}.headings`, "unexported field headings"},
		{`import u "xggit/internal/markdownui";var business struct{Writable string};var _=u.New("body",&business,&u.DiagramBudget{})`, "cannot use &business"},
		{`import u "xggit/internal/markdownui";var _=u.New("body",func(){},&u.DiagramBudget{})`, "cannot use func()"},
		{`import v "xggit/internal/activityview";import u "xggit/internal/activityui";var _=u.New();var _=v.New(v.Values{},nil,nil,nil,nil).Jobs()`, ""},
		{`import v "xggit/internal/activityview";var _=v.Snapshot{jobs:nil}`, "unexported field jobs"},
		{`import u "xggit/internal/activityui";var business struct{Writable string};var _=u.New(&business)`, "too many arguments"},
		{`import u "xggit/internal/activityui";var business struct{Writable string};var _=u.New().Panel(nil,&business)`, "cannot use &business"},
		{`import v "xggit/internal/settingsview";import u "xggit/internal/settingsui";var _=v.New(v.Values{},nil,nil).Fields();var _=u.New()`, ""},
		{`import v "xggit/internal/settingsview";var _=v.Snapshot{fields:nil}`, "unexported field fields"},
		{`import u "xggit/internal/settingsui";var business struct{Writable string};var _=u.New().Render(nil,&business)`, "cannot use &business"},
		{`import u "xggit/internal/settingsui";var _=u.New(func(){})`, "too many arguments"},
		{`import v "xggit/internal/connectionview";import u "xggit/internal/connectionui";var _=v.New(v.Values{},nil,nil,nil,nil,nil,nil).Rows();var _=u.New()`, ""},
		{`import v "xggit/internal/connectionview";var _=v.Snapshot{rows:nil}`, "unexported field rows"},
		{`import u "xggit/internal/connectionui";var business struct{Writable string};var _=u.New().Catalog(nil,&business)`, "cannot use &business"},
		{`import u "xggit/internal/connectionui";var _=u.New(func(){})`, "too many arguments"},
		{`import v "xggit/internal/logview";import u "xggit/internal/logui";var _=v.New(v.Values{},v.Detail{},v.Body{},nil,nil,nil,nil).Rows();var _=u.New()`, ""},
		{`import v "xggit/internal/logview";var _=v.Snapshot{body:v.Body{}}`, "unexported field body"},
		{`import u "xggit/internal/logui";var business struct{Writable string};var _=u.New().Console(nil,&business)`, "cannot use &business"},
		{`import u "xggit/internal/logui";var _=u.New(func(){})`, "too many arguments"},
		{`import v "xggit/internal/themeview";import u "xggit/internal/themeui";var _=v.New(v.Values{},nil,nil,nil,nil).Rows();var _=u.New()`, ""},
		{`import v "xggit/internal/themeview";var _=v.Snapshot{rows:nil}`, "unexported field rows"},
		{`import u "xggit/internal/themeui";var business struct{Writable string};var _=u.New().Render(nil,&business)`, "cannot use &business"},
		{`import u "xggit/internal/themeui";var _=u.New(func(){})`, "too many arguments"},
		{`import v "xggit/internal/operationsview";import u "xggit/internal/operationsui";var _=v.New(v.Values{},nil,nil,nil).Rows();var _=u.New()`, ""},
		{`import v "xggit/internal/operationsview";var _=v.Snapshot{rows:nil}`, "unexported field rows"},
		{`import u "xggit/internal/operationsui";var business struct{Writable string};var _=u.New().Render(nil,&business)`, "cannot use &business"},
		{`import u "xggit/internal/operationsui";var _=u.New(func(){})`, "too many arguments"},
		{`import u "xggit/internal/viewui";var _=u.FocusGroup{value:"selected"}`, "unexported field value"},
		{`import u "xggit/internal/viewui";var business struct{Writable string};func f(){var g u.FocusGroup;g.Begin(nil,&business)}`, "cannot use &business"},
		{`import v "xggit/internal/updatesview";import u "xggit/internal/updatesui";var _=v.New(v.Values{},nil,nil).Lines();var _=u.New()`, ""},
		{`import v "xggit/internal/updatesview";var _=v.Snapshot{lines:nil}`, "unexported field lines"},
		{`import u "xggit/internal/updatesui";var business struct{Writable string};var _=u.New().Render(nil,&business)`, "cannot use &business"},
		{`import u "xggit/internal/updatesui";var _=u.New(func(){})`, "too many arguments"},
		{`import v "xggit/internal/commandview";import u "xggit/internal/commandui";var _=v.New(v.Values{},nil,nil).Values();var _=u.New().Panel(nil,v.Snapshot{})`, ""},
		{`import v "xggit/internal/commandview";var _=v.Snapshot{values:v.Values{}}`, "unexported field values"},
		{`import u "xggit/internal/commandui";var business struct{Writable string};var _=u.New().Library(nil,&business)`, "cannot use &business"},
		{`import u "xggit/internal/commandui";var _=u.New(func(){})`, "too many arguments"},
		{`import u "xggit/internal/commandui";import e "github.com/egoist/mygo/ui/editor";var _=u.New().SourceOutcome(&e.State{})`, "cannot use &e.State"},
		{`import u "xggit/internal/commandui";var _=u.New().library`, "has no field or method library"},
	}
	// Build once, with a separate package for every snippet. Match both the
	// outcome and the diagnostic to that package, even for identical errors.
	for i, tc := range cases {
		writeFile(t, filepath.Join(probe, strconv.Itoa(i), "probe.go"), "package probe\n"+tc.source)
	}
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin/go"), "test", "-mod=mod", "-run", "^$", "-json", "./...")
	cmd.Dir = probe
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOSUMDB=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
		t.Fatalf("expected compiler rejections, got %v: %s", err, stderr.String())
	}
	results, diagnostics := map[string]string{}, map[string]string{}
	for line := range bytes.Lines(out) {
		var event struct{ Action, Package, ImportPath, Output string }
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("invalid go test event: %v: %s", err, line)
		}
		switch event.Action {
		case "build-output":
			diagnostics[event.ImportPath] += event.Output
		case "pass", "skip", "fail":
			results[event.Package] = event.Action
		}
	}
	for i, tc := range cases {
		pkg := prefix + "/" + strconv.Itoa(i)
		// A successful package with no test files reports "skip".
		got := results[pkg]
		matches := got == "skip" || got == "pass"
		if tc.want != "" {
			matches = got == "fail" && strings.Contains(diagnostics[pkg], tc.want)
		}
		if !matches {
			t.Errorf("compiler boundary mismatch %s: %s, want %q: %s%s", tc.source, got, tc.want, diagnostics[pkg], stderr.String())
		}
	}
}
