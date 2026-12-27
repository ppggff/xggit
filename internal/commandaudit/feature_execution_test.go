package commandaudit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xggit/internal/appsource"
)

func TestFeaturesUseExecutionsOnlyThroughTheirMethods(t *testing.T) {
	root := t.TempDir()
	refused := []string{
		"e.Result.Status = \"completed\"",
		"e.ApplicationControl = true",
		"p := &e.Kernel; _ = p",
		"k := e.Kernel; k.Pending = 0",
		"e.Kernel.Pending++",
		"e.Kernel.Result.Receipts[0] = 1",
		"for e.Admission = range 3 {}",
		"*e = cmdexec.Execution{}",
		"old := *e; _ = old",
		"_ = cmdexec.New(nil)",
		"_ = cmdexec.ValueOf[int](e)",
		"e.Attach(nil)",
		"e.Kernel.Cancel()",
		"(e.Kernel).Cancel()",
		"holder{e}.Pending = 1",
		"h := struct{ *cmdexec.Execution }{e}; h.Admission = 1",
		"var other alias = e; _ = other",
		"var f failer = e; f.Fail()",
		"failer(e).Fail()",
		"settle(e)",
		"generic(e)",
		"many(e)",
		"list := []*cmdexec.Execution{e}; _ = list",
		"var f failer; f = e; f.Fail()",
		"_ = map[string]any{\"e\": e}",
		"go settle(e)",
	}
	allowed := []string{
		"e.Kernel.CheckContext()",
		"_ = e.Kernel.CommitGuard(cmdkernel.Guard{})",
		"helper(e)",
		"other := e; other.Kernel.CheckContext()",
		"if e != nil { helper((e)) }",
		"g := cmdkernel.Guard{}; g.Owner = 1; _ = g",
	}
	source := &strings.Builder{}
	source.WriteString(`package sample
import ("xggit/internal/cmdexec"; "xggit/internal/cmdkernel")
type alias = *cmdexec.Execution
type holder struct{ *cmdkernel.Execution }
type failer interface{ Fail() }
func settle(f failer) {}
func generic[T failer](f T) {}
func many(f ...any) {}
func helper(e *cmdexec.Execution) {}
func leaks(e *cmdexec.Execution) any { return e }
func kernelOf(e *cmdexec.Execution) *cmdkernel.Execution { return nil }
`)
	for i, body := range append(append([]string{}, refused...), allowed...) {
		body = strings.Replace(body, "holder{e}", "holder{kernelOf(e)}", 1)
		fmt.Fprintf(source, "func case%d(e *cmdexec.Execution) { %s }\n", i, body)
	}
	for file, text := range map[string]string{
		"go.mod": "module xggit\n\ngo 1.27\n",
		"internal/app/command_routes.go": `package app
type preparedCommand struct { *preparedAction }
type preparedAction struct { begin, run func(); started bool }
func(p *preparedCommand) start(){p.begin();p.started=true}
func(p *preparedCommand) apply(){if p.started {p.run()}}
`,
		"internal/app/ui_command_execution.go": `package app
type alias = preparedCommand
type holder struct { *alias }
func through(p *alias){p.start();p.apply()}
func begin(p *alias){p.begin()}
func borrowed(h holder){_=h.run}
func forged(p *alias){p.started=true}
func steal(p *alias){_=p.preparedAction}
func replay(v *preparedAction){copy:=*v;_ = copy}
func duplicate(p *alias){v:=*p;v.start();v.apply()}
func overwrite(p,q *alias){*p=*q}
func takeValue(p alias){p.apply()}
type alternate alias
func convert(p *alias){v:=*(*alternate)(p);_ = v}
func unrelated(v struct{run func()}){v.run()}
`,
		"internal/cmdkernel/kernel.go":      "package cmdkernel\ntype Guard struct{ Owner int }\ntype Execution struct { Pending int; Result struct{ Receipts []int } }\nfunc (e *Execution) CheckContext() bool { return true }\nfunc (e *Execution) CommitGuard(Guard) error { return nil }\nfunc (e *Execution) Cancel() {}\n",
		"internal/cmdexec/exec.go":          "package cmdexec\nimport \"xggit/internal/cmdkernel\"\ntype Execution struct { Result struct{ Status string }; Kernel *cmdkernel.Execution; Admission int; ApplicationControl bool }\nfunc New(k *cmdkernel.Execution) *Execution { return nil }\nfunc ValueOf[T any](e *Execution) *T { return nil }\nfunc (e *Execution) Attach(v any) {}\nfunc (e *Execution) Fail() {}\n",
		"internal/feature/sample/sample.go": source.String(),
		"internal/feature/shared.go":        "package feature\nimport \"xggit/internal/cmdexec\"\nfunc Settle(e *cmdexec.Execution) { e.Result.Status = \"completed\" }\n",
	} {
		path := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	packages, err := appsource.LoadOwned(root)
	if err != nil {
		t.Fatal(err)
	}
	var r Report
	checkFeatureExecutions(&r, packages)
	issues := strings.Join(r.Violations, "\n") + "\n"
	for i, body := range refused {
		if !strings.Contains(issues, fmt.Sprintf(":case%d\n", i)) {
			t.Error("accepted", body)
		}
	}
	for i, body := range allowed {
		if strings.Contains(issues, fmt.Sprintf(":case%d\n", len(refused)+i)) {
			t.Error("refused", body)
		}
	}
	for _, name := range []string{"leaks", "Settle", "kernelOf"} {
		if !strings.Contains(issues, ":"+name+"\n") {
			t.Error("accepted", name)
		}
	}
	for _, name := range []string{"begin", "borrowed", "forged", "duplicate", "overwrite", "takeValue", "convert", "steal", "replay"} {
		if !strings.Contains(issues, "ui_command_execution.go:"+name+"\n") {
			t.Error("accepted unguarded preparation", name)
		}
	}
	for _, name := range []string{"start", "apply", "through", "unrelated"} {
		if strings.Contains(issues, ":"+name+"\n") {
			t.Error("refused a valid preparation or unrelated field", name)
		}
	}
	if strings.Contains(issues, ":helper\n") {
		t.Error("refused a function that takes an execution")
	}
}
