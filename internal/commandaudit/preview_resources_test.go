package commandaudit

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestResourceClientAndLifecycleCannotHideExecutionInUI(t *testing.T) {
	for _, item := range []struct{ file, source, want string }{
		{"internal/previewresource/escape.go", `import "os";func helper(){os.Open("x")}`, "client imports execution"},
		{"internal/previewresource/escape.go", `import "context";type Client struct{requests chan<- Request;done <-chan struct{};owner context.Context}`, "carrier hides shared"},
		{"internal/previewresource/escape.go", `type Callback func();type Request struct{Run Callback}`, "unbounded carrier"},
		{"internal/previewresource/escape.go", `var hidden any`, "retains global authority"},
		{"internal/previewresource/escape.go", `type Response struct{Values map[string]any}`, "shares business container"},
		{"internal/previewresource/escape.go", `import "io/fs";func NewPipe(done <-chan struct{}, hidden fs.FS){}`, "authority-bearing API"},
		{"internal/viewui/nested/escape.go", `type Proxy struct{Run chan func()}`, "authority in channel"},
		{"internal/viewui/nested/escape.go", `type Callback func()`, "retains callback authority"},
		{"internal/viewui/nested/escape.go", `import p "xggit/internal/previewexec";func helper(){_ =p.New}`, "UI component imports execution"},
		{"internal/app/helper.go", `func helper(){_ =a.installMarkdownRead}`, "lifecycle escapes concrete owner"},
		{"internal/app/helper.go", `func helper(){_ =p.previewResources}`, "leaks through owner reference"},
		{"internal/app/ui_state.go", `func(a *App) UIState(){p.previewResources.Close()}`, "leaks through owner reference"},
		{"internal/app/ui_state.go", `func(a *App) observeUIState(){_ = p.previewResources.ID()}`, "leaks through owner reference"},
		{"internal/app/ui_state.go", `func(a *App) observeState(){p.previewResources.Close()}`, "leaks through owner reference"},
		{"internal/app/ui_state.go", `func(a *App) observeState(){_ = p.previewResources.ID}`, "leaks through owner reference"},
		{"internal/app/ui_state.go", `func(a *App) observeState(){_ = p.previewResources.ID(helper())}`, "leaks through owner reference"},
		{"internal/app/ui_summary_page.go", `func summarizePagePreview(){p.previewResources.Close()}`, "leaks through owner reference"},
		{"internal/app/ui_summary_page.go", `func summarizePagePreview(){_ = p.previewResources.ID}`, "leaks through owner reference"},
		{"internal/app/ui_summary_page.go", `func summarizePagePreview(){_ = p.previewResources.ID(helper())}`, "leaks through owner reference"},
		{"internal/app/ui_state.go", `func(a *App) UIState(){getter:=p.previewResources.ID;_ =getter}`, "leaks through owner reference"},
		{"internal/app/markdown_preview.go", `import p "xggit/internal/previewexec";func(a *App) installMarkdownRead(){go func(){p.New(repo,binding,rev,path,renderer)}()}`, "callback constructs resource executor"},
		{"internal/app/markdown_preview.go", `func(a *App) installMarkdownRead(){_ = Options{LoadImage:func(dst string){a.previewImage(ctx,dst,data)}}}`, "image loader captures execution"},
		{"internal/app/markdown_preview.go", `func(a *App) mermaidViewWithCopier(){owner:=a;go func(){owner.error="bad"}()}`, "worker captures unbounded owner"},
		{"internal/app/markdown_preview.go", `func(a *App) mermaidViewWithCopier(){go func(){client.RenderDiagram(source,dark);workerHelper()}()}`, "worker calls unbounded helper"},
		{"internal/app/markdown_preview.go", `func(a *App) markdownOptionsWithBinding(){}`, "retired command dispatch"},
		{"internal/app/ui_command_execution.go", `func(a *App) executeUICommand(){a.startPreviewResources()}`, "query or unadmitted root starts"},
		{"internal/app/ui_command_execution.go", `import "xggit/internal/cmdexec";func(a *App)executeUICommand(){if failure:=cmdexec.AdmitAction(execution,result.RequestID,req.ID);failure==nil{return reject(failure.Code,failure.Message)};a.startPreviewResources()}`, "query or unadmitted root starts"},
		{"internal/app/ui_command_execution.go", `import "xggit/internal/cmdexec";func(a *App)executeUICommand(){if failure:=cmdexec.AdmitAction(execution,result.RequestID,req.ID);failure!=nil{log(failure)};a.startPreviewResources()}`, "query or unadmitted root starts"},
		{"internal/cmdexec/invocation.go", `func AdmitAction(){return nil}`, "resource admission loses typed execution"},
		{"internal/app/markdown_preview.go", `func(a *App) startPreviewResources(){live.Keep(other.previewResources)}`, "resource lifecycle uses another page"},
		{"internal/app/markdown_preview.go", `func(a *App) startPreviewResources(){live.CloseRemoved(other.previewResources)}`, "resource lifecycle uses another page"},
		{"internal/app/markdown_preview.go", `func(a *App) startPreviewResources(){a.reload()}`, "lifecycle calls unbounded"},
		{"internal/app/markdown_preview.go", `func(a *App) stopAllPreviewResources(){a.settings=true}`, "lifecycle writes unrelated"},
	} {
		root := t.TempDir()
		writeSource(t, root, "base.go", fixture)
		path := filepath.Join(root, item.file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package fixture\n"+item.source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), item.want) {
			t.Fatal("matching review blessed resource escape", item.source, Check(r, reviewed(r)))
		}
	}
}

func TestUICompilerCanImportResourceClientButCannotImportExecutor(t *testing.T) {
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("source root unavailable")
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
	mod := strings.Replace(string(module), "module xggit\n", "module xggit/internal/viewui/boundaryprobe\n", 1)
	mod = strings.Replace(mod, "=> ../mygo", "=> "+strconv.Quote(filepath.Join(root, "..", "mygo")), 1)
	mod += "\nrequire xggit v0.0.0\nreplace xggit => " + strconv.Quote(root) + "\n"
	if err = os.WriteFile(filepath.Join(probe, "go.mod"), []byte(mod), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(probe, "go.sum"), sums, 0600); err != nil {
		t.Fatal(err)
	}
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(probe, "probe.go"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	list := func() ([]byte, error) {
		cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin/go"), "list", "-mod=mod", ".")
		cmd.Dir = probe
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOSUMDB=off")
		return cmd.CombinedOutput()
	}
	write("package probe\nimport client \"xggit/internal/previewresource\"\nvar _ client.Client\n")
	if out, err := list(); err != nil {
		t.Fatalf("UI cannot import value/channel client: %v: %s", err, out)
	}
	write("package probe\nimport executor \"xggit/internal/previewexec/internal/read\"\nvar _ *executor.Scope\n")
	if out, err := list(); err == nil || !strings.Contains(string(out), "use of internal package xggit/internal/previewexec/internal/read not allowed") {
		t.Fatalf("compiler did not enforce private execution package: %v: %s", err, out)
	}
}
