package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"xggit/internal/commandaudit"
)

const reviewedKernel = `package app
type execution struct { step int; done bool }
func (e *execution) finish(ok bool) bool { if !ok { return false }; e.done = true; return e.done }
func newExecution(step int) *execution { return &execution{step: step} }
`
const reviewedCaller = `package app
type App struct{ last *execution }
func (a *App) run(ok bool) bool { a.last = newExecution(3); return a.last.finish(ok) && a.last.step == 3 }
func (a *App) idle() int { return 1 }
`
const movedKernel = "package kernel\n" +
	"type Execution struct { Step int `json:\"-\"`; done bool }\n" +
	"func (e *Execution) Finish(ok bool) bool { if !ok { return false }; e.done = true; return e.done }\n" +
	"func New(step int) *Execution { return &Execution{Step: step} }\n"
const movedCaller = `package app
import "xggit/internal/kernel"
type App struct{ last *kernel.Execution }
func (a *App) run(ok bool) bool { a.last = kernel.New(3); return a.last.Finish(ok) && a.last.Step == 3 }
func (a *App) idle() int { return 1 }
`

var kernelMove = Move{From: "xggit/internal/app", To: "xggit/internal/kernel", Names: map[string]string{
	"Execution": "execution", "New": "newExecution", "Execution.Finish": "finish", "Execution.Step": "step", "Execution.done": "done",
}}

func functions(t *testing.T, sources map[string]string) []commandaudit.Function {
	t.Helper()
	var out []commandaudit.Function
	for path, source := range sources {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, source, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok {
				digest, err := commandaudit.Digest(fset, fn)
				if err != nil {
					t.Fatal(err)
				}
				out = append(out, commandaudit.Function{Key: path + ":" + commandaudit.FunctionName(fset, fn), Digest: digest})
			}
		}
	}
	return out
}

func writeTree(t *testing.T, sources map[string]string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{"go.mod": "module xggit\n\ngo 1.27\n"}
	maps.Copy(files, sources)
	for path, source := range files {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func carryFrom(t *testing.T, was, now map[string]string, moves ...Move) ([]string, []string, []string, error) {
	t.Helper()
	policy := commandaudit.Policy{Functions: map[string]commandaudit.Review{}}
	for _, f := range functions(t, was) {
		policy.Functions[f.Key] = commandaudit.Review{Digest: f.Digest, Kind: "execution", Reason: "reviewed"}
	}
	carried, open, lost, err := Carry(writeTree(t, was), writeTree(t, now), commandaudit.Report{Functions: functions(t, now)}, policy, moves)
	keys := []string{}
	for _, c := range carried {
		keys = append(keys, c.OldKey+" "+c.NewKey)
	}
	return keys, open, lost, err
}

func carry(t *testing.T, sources map[string]string, move Move) ([]string, []string, []string, error) {
	t.Helper()
	return carryFrom(t, map[string]string{"internal/app/kernel.go": reviewedKernel, "internal/app/caller.go": reviewedCaller}, sources, move)
}

func TestCarryAcceptsRenamesOnly(t *testing.T) {
	run, finish, create := "internal/app/caller.go:*App.run", "internal/kernel/kernel.go:*Execution.Finish", "internal/kernel/kernel.go:New"
	for _, test := range []struct {
		name, kernel, caller string
		open                 []string
	}{
		{"renamed", movedKernel, movedCaller, nil},
		{"moved body changed", strings.Replace(movedKernel, "if !ok", "if ok", 1), movedCaller, []string{finish}},
		{"moved value changed", strings.Replace(movedKernel, "Step: step", "Step: step + 1", 1), movedCaller, []string{create}},
		{"caller changed", movedKernel, strings.Replace(movedCaller, "Step == 3", "Step != 3", 1), []string{run}},
		{"caller skips a call", movedKernel, strings.Replace(movedCaller, "a.last.Finish(ok) &&", "", 1), []string{run}},
		{"another declaration", movedKernel + "func Other(step int) *Execution { return nil }\n", strings.Replace(movedCaller, "kernel.New", "kernel.Other", 1),
			[]string{run, "internal/kernel/kernel.go:Other"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			carried, open, lost, err := carry(t, map[string]string{"internal/kernel/kernel.go": test.kernel, "internal/app/caller.go": test.caller}, kernelMove)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(open, test.open) {
				t.Errorf("open %q, want %q", open, test.open)
			}
			// Every review is carried, open under its key, or reported as gone.
			if gone := len(test.open) - strings.Count(strings.Join(test.open, " "), ":Other") - strings.Count(strings.Join(test.open, " "), ":*App.run"); len(lost) != gone {
				t.Errorf("gone %q, want %d", lost, gone)
			}
			want := []string{"internal/app/caller.go:*App.run " + run, "internal/app/kernel.go:*execution.finish " + finish, "internal/app/kernel.go:newExecution " + create}
			want = slices.DeleteFunc(want, func(s string) bool { _, now, _ := strings.Cut(s, " "); return slices.Contains(test.open, now) })
			if !slices.Equal(carried, want) {
				t.Errorf("carried %q, want %q", carried, want)
			}
		})
	}
}

// Each new version reads like the reviewed one after undoing the renames, but
// a name in it stands for something else.
func TestCarryComparesDeclarations(t *testing.T) {
	const app, kernel, feature, other = "internal/app/a.go", "internal/kernel/k.go", "internal/feature/f/f.go", "internal/other/o.go"
	to := func(pkg string, names map[string]string) Move {
		return Move{From: "xggit/internal/app", To: "xggit/internal/" + pkg, Names: names}
	}
	for _, test := range []struct {
		name     string
		was, now map[string]string
		open     string // must need a review
		moves    []Move
	}{
		{"unrecorded declaration of the new package",
			map[string]string{app: "package app\nconst limit = 3\nfunc start(n int) bool { return n < limit }\n"},
			map[string]string{app: "package app\nconst limit = 3\n", kernel: "package kernel\nconst limit = 300\nfunc Start(n int) bool { return n < limit }\n"},
			kernel + ":Start", []Move{to("kernel", map[string]string{"Start": "start"})}},
		{"constant changed on the way",
			map[string]string{app: "package app\nconst limit = 3\nfunc start(n int) bool { return n < limit }\n"},
			map[string]string{app: "package app\n", kernel: "package kernel\nconst limit = 300\nfunc Start(n int) bool { return n < limit }\n"},
			kernel + ":Start", []Move{to("kernel", map[string]string{"Start": "start", "limit": "limit"})}},
		{"constants recorded crosswise",
			map[string]string{app: "package app\nconst kindOpen, kindClose = 1, 2\nfunc isOpen(k int) bool { return k == kindOpen }\n"},
			map[string]string{app: "package app\nimport \"xggit/internal/kernel\"\nfunc isOpen(k int) bool { return k == kernel.KindClose }\n", kernel: "package kernel\nconst KindOpen, KindClose = 1, 2\n"},
			app + ":isOpen", []Move{to("kernel", map[string]string{"KindClose": "kindOpen", "KindOpen": "kindClose"})}},
		{"fields recorded crosswise",
			map[string]string{app: "package app\ntype rec struct{ from, to int }\nfunc source(r rec) int { return r.from }\n"},
			map[string]string{app: "package app\nimport \"xggit/internal/kernel\"\nfunc source(r kernel.Rec) int { return r.To }\n", kernel: "package kernel\ntype Rec struct{ From, To int `json:\"-\"` }\n"},
			app + ":source", []Move{to("kernel", map[string]string{"Rec": "rec", "Rec.To": "from", "Rec.From": "to"})}},
		{"moved variable starts differently",
			map[string]string{app: "package app\nvar allowed = func() bool { return false }\nfunc start() bool { return allowed() }\n"},
			map[string]string{app: "package app\nimport \"xggit/internal/kernel\"\nfunc start() bool { return kernel.Allowed() }\n", kernel: "package kernel\nvar Allowed = func() bool { return true }\n"},
			app + ":start", []Move{to("kernel", map[string]string{"Allowed": "allowed"})}},
		{"local replaced by a declaration",
			map[string]string{app: "package app\nfunc commit() bool { return true }\nfunc run(commit func() bool) bool { return commit() }\n"},
			map[string]string{app: "package app\nimport \"xggit/internal/kernel\"\nfunc run(commit func() bool) bool { return kernel.Commit() }\n", kernel: "package kernel\nfunc Commit() bool { return true }\n"},
			app + ":run", []Move{to("kernel", map[string]string{"Commit": "commit"})}},
		{"member of another type",
			map[string]string{app: "package app\ntype exec struct{}\nfunc (e *exec) finish() bool { return true }\nfunc helper() {}\ntype App struct{ last *exec }\nfunc (a *App) run() bool { helper(); return a.last.finish() }\n"},
			map[string]string{app: "package app\nimport \"xggit/internal/kernel\"\ntype fake struct{}\nfunc (e *fake) finish() bool { return false }\ntype App struct{ last *fake }\nfunc (a *App) run() bool { kernel.Helper(); return a.last.finish() }\n",
				kernel: "package kernel\ntype Exec struct{}\nfunc (e *Exec) Finish() bool { return true }\nfunc Helper() {}\n"},
			app + ":*App.run", []Move{to("kernel", map[string]string{"Exec": "exec", "Exec.Finish": "finish", "Helper": "helper"})}},
		{"import takes the old name",
			map[string]string{app: "package app\ntype st struct{}\nfunc (st) Load() int { return 1 }\nvar state st\nfunc helper() {}\nfunc run() int { helper(); return state.Load() }\n"},
			map[string]string{app: "package app\nimport \"xggit/internal/kernel\"\nimport state \"xggit/internal/other\"\nfunc run() int { kernel.Helper(); return state.Load() }\n",
				kernel: "package kernel\ntype st struct{}\nfunc (st) Load() int { return 1 }\nvar State st\nfunc Helper() {}\n", other: "package other\nfunc Load() int { return 2 }\n"},
			app + ":run", []Move{to("kernel", map[string]string{"State": "state", "Helper": "helper", "st": "st"})}},
		{"dot import",
			map[string]string{app: "package app\nfunc Check() bool { return true }\nfunc helper() {}\nfunc run() bool { helper(); return Check() }\n"},
			map[string]string{app: "package app\nimport \"xggit/internal/kernel\"\nimport . \"xggit/internal/other\"\nfunc run() bool { kernel.Helper(); return Check() }\n",
				kernel: "package kernel\nfunc Check() bool { return true }\nfunc Helper() {}\n", other: "package other\nfunc Check() bool { return false }\n"},
			app + ":run", []Move{to("kernel", map[string]string{"Check": "Check", "Helper": "helper"})}},
		{"local declaration under a name that moved elsewhere",
			map[string]string{app: "package app\nfunc commit() bool { return true }\nfunc search() bool { return commit() }\n"},
			map[string]string{app: "package app\n", kernel: "package kernel\nfunc Commit() bool { return true }\n",
				feature: "package f\nvar commit = func() bool { return false }\nfunc Search() bool { return commit() }\n"},
			feature + ":Search", []Move{to("kernel", map[string]string{"Commit": "commit"}), to("feature/f", map[string]string{"Search": "search"})}},
		{"import of another package",
			map[string]string{app: "package app\nimport \"crypto/rand\"\nfunc token(b []byte) { rand.Read(b) }\n"},
			map[string]string{app: "package app\n", kernel: "package kernel\nimport \"math/rand\"\nfunc Token(b []byte) { rand.Read(b) }\n"},
			kernel + ":Token", []Move{to("kernel", map[string]string{"Token": "token"})}},
		{"field now encoded",
			map[string]string{app: "package app\ntype rec struct{ from int }\nfunc source(r rec) int { return r.from }\n"},
			map[string]string{app: "package app\nimport \"xggit/internal/kernel\"\nfunc source(r kernel.Rec) int { return r.From }\n", kernel: "package kernel\ntype Rec struct{ From int }\n"},
			app + ":source", []Move{to("kernel", map[string]string{"Rec": "rec", "Rec.From": "from"})}},
		{"variadic call",
			map[string]string{app: "package app\nfunc put(v ...any) int { return len(v) }\nfunc all(v []any) int { return put(v...) }\n"},
			map[string]string{app: "package app\nfunc put(v ...any) int { return len(v) }\nfunc all(v []any) int { return put(v) }\n"},
			app + ":all", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			carried, open, _, err := carryFrom(t, test.was, test.now, test.moves...)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(open, test.open) {
				t.Errorf("open %q, carried %q, want %q reviewed", open, carried, test.open)
			}
		})
	}
}

func TestCarryRejectsAmbiguousRecords(t *testing.T) {
	partial := kernelMove
	partial.Names = map[string]string{"Execution": "execution", "New": "newExecution", "Make": "newExecution"}
	if _, _, _, err := carry(t, map[string]string{"internal/kernel/kernel.go": movedKernel, "internal/app/caller.go": movedCaller}, partial); err == nil {
		t.Error("accepted two new names for one old name")
	}
}

func TestRewriteTouchesOnlyCarriedEntries(t *testing.T) {
	text := "{\n  \"functions\": {\n    \"b:x\": {\n      \"digest\": \"1\",\n      \"reason\": \"第一条\"\n    },\n    \"a:y\": {\n      \"digest\": \"1\",\n      \"reason\": \"b:x\"\n    }\n  }\n}\n"
	got, err := rewrite(text, []Carried{{"b:x", "c:X", "1", "2"}})
	want := strings.Replace(strings.Replace(text, "    \"b:x\"", "    \"c:X\"", 1), "\"1\"", "\"2\"", 1)
	if err != nil || got != want {
		t.Fatalf("%v\n%s", err, got)
	}
	if _, err := rewrite(text, []Carried{{"a:y", "a:z", "9", "2"}}); err == nil {
		t.Error("accepted an unexpected digest")
	}
}
