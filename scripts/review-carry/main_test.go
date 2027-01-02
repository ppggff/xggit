package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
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
				if fn.Name.Name == "unchecked" { // stands for one the gate does not select
					continue
				}
				digest, err := commandaudit.Digest(fset, fn)
				if err != nil {
					t.Fatal(err)
				}
				out = append(out, commandaudit.Function{Key: path + ":" + commandaudit.FunctionName(fset, fn), Digest: digest, Boundary: "interaction"})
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
	const useKernel = "import \"xggit/internal/kernel\"\n"
	to := func(pkg string, names map[string]string) Move {
		return Move{From: "xggit/internal/app", To: "xggit/internal/" + pkg, Names: names}
	}
	for _, test := range []struct {
		name     string
		was, now map[string]string
		open     string // must need a review; "" if the record is refused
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
		{"method joins an interface",
			map[string]string{app: "package app\nimport \"fmt\"\ntype rec struct{ n int }\nfunc (r rec) string() string { return \"x\" }\nfunc show(r rec) string { return fmt.Sprint(r) }\n"},
			map[string]string{app: "package app\nimport \"fmt\"\n" + useKernel + "func show(r kernel.Rec) string { return fmt.Sprint(r) }\n", kernel: "package kernel\ntype Rec struct{ n int }\nfunc (r Rec) String() string { return \"x\" }\n"},
			"method now called through interfaces xggit/internal/app.rec.string", []Move{to("kernel", map[string]string{"Rec": "rec", "Rec.String": "string", "Rec.n": "n"})}},
		{"second field name exported",
			map[string]string{app: "package app\nimport \"encoding/json\"\ntype rec struct{ a, b int }\nfunc save(r rec) ([]byte, error) { return json.Marshal(r) }\n"},
			map[string]string{app: "package app\nimport \"encoding/json\"\n" + useKernel + "func save(r kernel.Rec) ([]byte, error) { return json.Marshal(r) }\n", kernel: "package kernel\ntype Rec struct{ a, B int }\n"},
			app + ":save", []Move{to("kernel", map[string]string{"Rec": "rec", "Rec.a": "a", "Rec.B": "b"})}},
		{"encoded field renamed",
			map[string]string{app: "package app\nimport \"encoding/json\"\ntype rec struct{ RecPath string }\nfunc save(r rec) ([]byte, error) { return json.Marshal(r) }\n"},
			map[string]string{app: "package app\nimport \"encoding/json\"\n" + useKernel + "func save(r kernel.Rec) ([]byte, error) { return json.Marshal(r) }\n", kernel: "package kernel\ntype Rec struct{ Path string }\n"},
			app + ":save", []Move{to("kernel", map[string]string{"Rec": "rec", "Rec.Path": "RecPath"})}},
		{"embedded field now encoded",
			map[string]string{app: "package app\nimport \"encoding/json\"\ntype kind int\ntype rec struct{ kind }\nfunc helper() {}\nfunc save(r rec) ([]byte, error) { helper(); return json.Marshal(r) }\n"},
			map[string]string{app: "package app\nimport \"encoding/json\"\n" + useKernel + "type rec struct{ kernel.Kind }\nfunc save(r rec) ([]byte, error) { kernel.Helper(); return json.Marshal(r) }\n", kernel: "package kernel\ntype Kind int\nfunc Helper() {}\n"},
			"declaration xggit/internal/app.rec", []Move{to("kernel", map[string]string{"Kind": "kind", "Helper": "helper"})}},
		{"changed type in an embedded field",
			map[string]string{app: "package app\ntype exec struct{ n int }\ntype App struct{ *exec }\nfunc helper() {}\nfunc (a *App) dump() any { helper(); return a.exec }\n"},
			map[string]string{app: "package app\n" + useKernel + "type App struct{ *kernel.Exec }\nfunc (a *App) dump() any { kernel.Helper(); return a.Exec }\n", kernel: "package kernel\ntype Exec struct{ n int; Secret string }\nfunc Helper() {}\n"},
			app + ":*App.dump", []Move{to("kernel", map[string]string{"Exec": "exec", "Exec.n": "n", "Helper": "helper"})}},
		{"changed type in a field",
			map[string]string{app: "package app\ntype exec struct{ n int }\ntype App struct{ last *exec }\nfunc helper() {}\nfunc (a *App) dump() any { helper(); return a.last }\n"},
			map[string]string{app: "package app\n" + useKernel + "type App struct{ last *kernel.Exec }\nfunc (a *App) dump() any { kernel.Helper(); return a.last }\n", kernel: "package kernel\ntype Exec struct{ n int; Secret string }\nfunc Helper() {}\n"},
			app + ":*App.dump", []Move{to("kernel", map[string]string{"Exec": "exec", "Exec.n": "n", "Helper": "helper"})}},
		{"type of a repeated constant",
			map[string]string{app: "package app\nimport \"fmt\"\ntype kind int\ntype other int\nfunc (other) String() string { return \"other\" }\nconst (\n a kind = iota\n b\n)\nfunc label() string { return fmt.Sprint(b) }\n"},
			map[string]string{app: "package app\nimport \"fmt\"\n" + useKernel + "func label() string { return fmt.Sprint(kernel.B) }\n", kernel: "package kernel\ntype Kind int\ntype Other int\nfunc (Other) String() string { return \"other\" }\nconst (\n A Other = iota\n B\n)\n"},
			app + ":label", []Move{to("kernel", map[string]string{"Kind": "kind", "Other": "other", "Other.String": "String", "A": "a", "B": "b"})}},
		{"parameter becomes a field name",
			map[string]string{app: "package app\nimport \"fmt\"\ntype T = map[string]int\nfunc helper() {}\nfunc run(x string) string { helper(); return fmt.Sprint(T{x: 1}) }\n"},
			map[string]string{app: "package app\nimport \"fmt\"\n" + useKernel + "type T = struct{ x int }\nfunc run(x string) string { kernel.Helper(); return fmt.Sprint(T{x: 1}) }\n", kernel: "package kernel\nfunc Helper() {}\n"},
			app + ":run", []Move{to("kernel", map[string]string{"Helper": "helper"})}},
		{"moved helper changed",
			map[string]string{app: "package app\nfunc unchecked() bool { return false }\nfunc start() bool { return unchecked() }\n"},
			map[string]string{kernel: "package kernel\nfunc unchecked() bool { return true }\nfunc Start() bool { return unchecked() }\n", app: "package app\n"},
			kernel + ":Start", []Move{to("kernel", map[string]string{"unchecked": "unchecked", "Start": "start"})}},
		{"change deep inside another type",
			map[string]string{app: "package app\ntype a struct{ x b }\ntype b struct{ x c }\ntype c struct{ x d }\ntype d struct{ x e }\ntype e struct{ x f }\ntype f struct{ x g }\ntype g struct{ x int }\nfunc dump(v a) any { return v }\n"},
			map[string]string{app: "package app\n", kernel: "package kernel\ntype a struct{ x b }\ntype b struct{ x c }\ntype c struct{ x d }\ntype d struct{ x e }\ntype e struct{ x f }\ntype f struct{ x g }\ntype g struct{ x, y int }\nfunc Dump(v a) any { return v }\n"},
			kernel + ":Dump", []Move{to("kernel", map[string]string{"a": "a", "a.x": "x", "b": "b", "b.x": "x", "c": "c", "c.x": "x", "d": "d", "d.x": "x", "e": "e", "e.x": "x", "f": "f", "f.x": "x", "g": "g", "g.x": "x", "Dump": "dump"})}},
		{"variable left behind",
			map[string]string{app: "package app\nvar busy bool\nfunc begin() { busy = true }\nfunc helper() {}\nfunc idle() bool { helper(); return !busy }\n"},
			map[string]string{app: "package app\n" + useKernel + "var busy bool\nfunc idle() bool { kernel.Helper(); return !busy }\n", kernel: "package kernel\nvar Busy bool\nfunc Begin() { Busy = true }\nfunc Helper() {}\n"},
			"", []Move{to("kernel", map[string]string{"Busy": "busy", "Begin": "begin", "Helper": "helper"})}},
		{"type left behind",
			map[string]string{app: "package app\ntype note struct{}\nfunc make1() any { return note{} }\nfunc helper() {}\nfunc is(v any) bool { helper(); _, ok := v.(note); return ok }\n"},
			map[string]string{app: "package app\n" + useKernel + "type note struct{}\nfunc is(v any) bool { kernel.Helper(); _, ok := v.(note); return ok }\n", kernel: "package kernel\ntype Note struct{}\nfunc Make1() any { return Note{} }\nfunc Helper() {}\n"},
			"", []Move{to("kernel", map[string]string{"Note": "note", "Make1": "make1", "Helper": "helper"})}},
		{"variadic call",
			map[string]string{app: "package app\nfunc put(v ...any) int { return len(v) }\nfunc all(v []any) int { return put(v...) }\n"},
			map[string]string{app: "package app\nfunc put(v ...any) int { return len(v) }\nfunc all(v []any) int { return put(v) }\n"},
			app + ":all", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			carried, open, _, err := carryFrom(t, test.was, test.now, test.moves...)
			if test.open == "" {
				if err == nil {
					t.Errorf("open %q, carried %q", open, carried)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(open, test.open) {
				t.Errorf("open %q, carried %q, want %q reviewed", open, carried, test.open)
			}
		})
	}
}

func TestCarryAcceptsRenamesInPlace(t *testing.T) {
	const file, run = "internal/app/page.go", "internal/app/page.go:*page.run"
	const before = "package app\ntype page struct { first, second, third int }\nfunc (p *page) run() int { return p.first }\n"
	names := map[string]string{"page.main": "first"}
	for _, test := range []struct{ name, after string }{
		{"renamed", "package app\ntype page struct { main, second, third int }\nfunc (p *page) run() int { return p.main }\n"},
		{"renamed beside a new field", "package app\ntype page struct { main, second, third, fourth int }\nfunc (p *page) run() int { return p.main }\n"},
	} {
		carried, open, _, err := carryFrom(t, map[string]string{file: before}, map[string]string{file: test.after}, Move{"xggit/internal/app", "xggit/internal/app", names})
		if err != nil || !slices.Equal(carried, []string{run + " " + run}) || slices.Contains(open, run) {
			t.Errorf("%s: carried %q, open %q, %v", test.name, carried, open, err)
		}
	}
	after := "package app\ntype page struct { main, second, third int }\nfunc (p *page) run() int { return p.second }\n"
	carried, open, _, err := carryFrom(t, map[string]string{file: before}, map[string]string{file: after}, Move{"xggit/internal/app", "xggit/internal/app", names})
	if err != nil || len(carried) != 0 || !slices.Contains(open, run) {
		t.Errorf("another field: carried %q, open %q, %v", carried, open, err)
	}
}

func TestCarryReportsRenamedMethodsFoundByName(t *testing.T) {
	const file = "internal/app/page.go"
	source := func(name string) map[string]string {
		return map[string]string{file: "package app\ntype page struct { first int }\nfunc (p page) " + name + "() string { return \"\" }\n"}
	}
	for _, test := range []struct{ was, now, want string }{
		{"Label", "String", "method now called through interfaces xggit/internal/app.page.Label"},
		{"String", "Label", "method no longer called through interfaces xggit/internal/app.page.String"},
		{"Label", "Text", ""},
	} {
		_, open, _, err := carryFrom(t, source(test.was), source(test.now), Move{"xggit/internal/app", "xggit/internal/app", map[string]string{"page." + test.now: test.was}})
		if err != nil || test.want != "" && !slices.Contains(open, test.want) || test.want == "" && len(open) != 0 {
			t.Errorf("%s to %s: open %q, %v", test.was, test.now, open, err)
		}
	}
}

func TestCarryRejectsAmbiguousRecords(t *testing.T) {
	const file = "internal/app/page.go"
	was := map[string]string{file: "package app\ntype page struct { old, other int }\nfunc (p *page) run() bool { n := p.old; return p.old == n }\n"}
	now := map[string]string{file: "package app\ntype page struct { main, old, other int }\nfunc (p *page) run() bool { n := p.main; return p.old == n }\n"}
	if _, _, _, err := carryFrom(t, was, now, Move{"xggit/internal/app", "xggit/internal/app", map[string]string{"page.main": "old"}}); err == nil {
		t.Error("accepted a new field that takes the old name of a renamed one")
	}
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

func TestEmbeddedFieldKeysFollowJSONVisibility(t *testing.T) {
	// A declaration mismatch may stop a package comparison before it reaches
	// the embedded fields. Exercise those keys independently of traversal order.
	src := "package p\ntype Detail struct{ Note string }\ntype Label string\ntype private int\ntype item struct { *Detail; Label; private }"
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "item.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: make(map[ast.Expr]types.TypeAndValue)}
	if _, err := new(types.Config).Check("p", fs, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	s := sources{infos: []*types.Info{info}}
	fields := file.Decls[3].(*ast.GenDecl).Specs[0].(*ast.TypeSpec).Type.(*ast.StructType).Fields.List
	for i, want := range []string{"embedded ", "Label,", ""} {
		if keys := s.jsonKeys(fields[i]); !slices.Equal(keys, []string{want}) {
			t.Fatalf("field %d: got %q, want %q", i, keys, want)
		}
	}
}

func TestCarryAsksOnlyForFunctionsTheManifestCovers(t *testing.T) {
	was := map[string]string{"internal/app/caller.go": "package app\nfunc event() int { return 1 }\nfunc step() int { return 1 }\n"}
	now := map[string]string{"internal/app/caller.go": "package app\nfunc event() int { return 2 }\nfunc step() int { return 2 }\n"}
	report := commandaudit.Report{Functions: functions(t, now)}
	policy := commandaudit.Policy{Functions: map[string]commandaudit.Review{}}
	for i, f := range report.Functions {
		if strings.HasSuffix(f.Key, ":step") {
			report.Functions[i].Boundary = "execution"
		} else {
			policy.Functions[f.Key] = commandaudit.Review{Digest: "before", Kind: "component", Reason: "reviewed"}
		}
	}
	carried, open, lost, err := Carry(writeTree(t, was), writeTree(t, now), report, policy, nil)
	if err != nil || len(carried) != 0 || len(lost) != 0 || !slices.Equal(open, []string{"internal/app/caller.go:event"}) {
		t.Error(carried, open, lost, err)
	}
}

func TestCarryListsChangedMethodsOfMovedTypes(t *testing.T) {
	was := map[string]string{"internal/app/kernel.go": "package app\ntype execution struct{}\nfunc (execution) Finish(ok bool) bool { return ok }\nfunc (execution) Same() int { return 1 }\n"}
	for body, want := range map[string][]string{"return ok": nil, "return !ok": {"declaration xggit/internal/app.execution.Finish"}} {
		now := map[string]string{
			"internal/app/kernel.go":    "package app\n",
			"internal/kernel/kernel.go": "package kernel\ntype Execution struct{}\nfunc (Execution) Finish(ok bool) bool { " + body + " }\nfunc (Execution) Same() int { return 1 }\n",
		}
		move := Move{From: "xggit/internal/app", To: "xggit/internal/kernel", Names: map[string]string{"Execution": "execution"}}
		_, open, _, err := Carry(writeTree(t, was), writeTree(t, now), commandaudit.Report{}, commandaudit.Policy{}, []Move{move})
		if err != nil || !slices.Equal(open, want) {
			t.Errorf("%s: open %q, want %q, %v", body, open, want, err)
		}
	}
}
