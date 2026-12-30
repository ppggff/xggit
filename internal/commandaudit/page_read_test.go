package commandaudit

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xggit/internal/appsource"
)

func TestPageReadsShareOneStartCheckAndPublication(t *testing.T) {
	root, err := FindRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	const tag, blame, results, context, body, shared = "internal/app/tag_read_result.go", "internal/app/blame_read_result.go", "internal/app/search_read_result.go", "internal/app/search_context_result.go", "internal/app/filebody_result.go", pageReadFile
	for _, tc := range []struct{ file, old, new, want string }{
		{shared, "", "", ""},
		{shared, "a.repositoryTaskResources(r.execution, r.slot, r.repo)", "a.repositoryTaskResources(r.execution, nil, r.repo)", "guard missing bindCommand"},
		{shared, "guard: a.liveOpenPageGuard(s, p)", "guard: a.historyOwnerGuard(s, p)", "guard missing newPageRead"},
		{shared, "a.taskBinding == r.resources.binding", "true", "guard missing bound: a.taskBinding == r.resources.binding"},
		{shared, "r.slot.Seq == r.generation", "(r.slot.Seq == r.generation || r.execution == nil)", "guard missing ownsSlot: r.slot.Seq == r.generation"},
		{shared, "	return !a.closing &&", "	if a.commands.active == nil {\n		return true\n	}\n	return !a.closing &&", "guard missing ownsPage"},
		{shared, "	if r.slot.Seq == previous {\n		return false\n	}\n", "", "guard missing start"},
		{shared, "a.runTask(r.execution, parent, r.slot,", "a.runTask(nil, parent, r.slot,", "guard missing start"},
		{shared, "	e, guard := r.execution", "	v.install()\n	e, guard := r.execution", "installs outside its publication in publish"},
		{shared, "	e, guard := r.execution", "	install := v.install\n	install()\n	e, guard := r.execution", "installs outside its publication in publish"},
		{shared, "if !r.ownsSlot() {", "if r.generation == 0 {", "guard missing discard"},
		{shared, "r.generation != 0 && r.slot.Seq", "r.slot.Seq", "guard missing ownsSlot: r.generation != 0"},
		{shared, "return r.ownsPage(a) && r.bound(a)", "return r.ownsPage(a) || r.bound(a)", "guard missing current: r.ownsPage(a)"},
		{shared, "pages.ReadAuthority(r.guard, snapshot, r.execution != nil, parent != nil)", "true", "guard missing authorized"},
		{shared, "r.slot, r.generation, r.task = slot, 0, nil", "r.slot = slot", "guard missing nextPageRead"},
		{shared, "r.guard.Owner = a.historyOwner(r.owner, r.page)", "r.guard = a.historyOwnerGuard(r.owner, r.page)", "guard missing restoredWorktree"},
		{shared, "Before: cmdkernel.Target{Owner: guard.Owner", "Before: cmdkernel.Target{Owner: r.guard.Owner", "guard missing publish"},
		{tag, "", "", ""},
		{tag, "return plan.current(a) &&", "return plan.generation != 0 &&", "guard missing tagReadCurrent: plan.current(a)"},
		{tag, "p.Kind() == pagekind.Tag &&", "", "guard missing tagReadCurrent: p.Kind() == pagekind.Tag"},
		{tag, "		plan.discard()\n", "", "publication acts before its admission"},
		{tag, "	plan.record = ", "	p.tagContent = tag.Content{}\n	plan.record = ", "installs outside its publication in loadTag"},
		{tag, "	if !plan.publish(a, v) {", "	p.tagContent = content\n	if !plan.publish(a, v) {", "installs outside its publication in publishTagResult"},
		{tag, "pageRead: a.newPageRead(s, p, p.primaryReadSlot(), e)", "pageRead: pageRead{owner: s, page: p, execution: e}", "is assembled by hand"},
		{tag, "func (a *App) publishTagResult", "func (a *App) publishTag", "lost publishTagResult"},
		{tag, "opening.TaskGuard(p.primaryJob.Seq)", "cmdkernel.Guard{}", "replaces the receipt of a read in publishTagResult"},
		{blame, "", "", ""},
		{blame, "	if !plan.publish(a, v) {", "	v.commandGuard = cmdkernel.Guard{}\n	if !plan.publish(a, v) {", "replaces the receipt of a read in publishBlameResult"},
		{"internal/app/other.go", "", "package app\nfunc helper(){_=pageReadResult{commandEffects:nil}}", "replaces the receipt of a read in helper"},
		{blame, "|| p.blame.Reading(plan.generation)", "|| true", "publication acts before its admission"},
		{blame, "	if !plan.publish(a, v) {", "	p.showBlame(plan.next, result.content)\n	if !plan.publish(a, v) {", "installs outside its publication in publishBlameResult"},
		{blame, "	if !plan.start(a,", "	if plan.start(a,", "source or lifecycle guard missing beginBlameRead"},
		{blame, "p, restoring := plan.page, plan.next.Unverified", "p, restoring := plan.page, false", "publication acts before its admission"},
		{context, "", "", ""},
		{context, " && p.search.Asks(plan.wanted)", "", "guard missing nearbyCurrent: p.search.Asks(plan.wanted)"},
		{context, "	if !wanted.Known() {\n", "	p.search = p.search.WithNearby(wanted, nil)\n	if !wanted.Known() {\n", "installs outside its publication in readNearby"},
		{results, "", "", ""},
		{results, "p.search.Owns(plan.generation) && ", "", "guard missing searchReadCurrent: p.search.Owns(plan.generation)"},
		{results, "(plan.execution != nil || plan.Next.Saved) && ", "", "guard missing searchReadCurrent: (plan.execution != nil || plan.Next.Saved)"},
		{results, "		plan.discard()\n", "		plan.discard()\n		p := plan.page\n		p.search = search.New()\n", "publication acts before its admission in publishSearchResult"},
		{results, "	plan.ReadPlan = plan.WithRecording", "	p.showResults(next, search.Results{})\n	plan.ReadPlan = plan.WithRecording", "installs outside its publication in searchText"},
		{body, "", "", ""},
		{body, "&& !plan.input.Matches(plan.repo, plan.resources.binding, result)", "&& false", "source or result guard missing"},
		{"internal/app/other.go", "", "package app\nfunc helper(){a.newPageRead(s, p, slot, nil)}", "is prepared outside a listed read"},
		{"internal/app/other.go", "", "package app\nfunc(r *pageRead)install(){}", "gains a method outside its file"},
	} {
		text := tc.new
		if tc.file != "internal/app/other.go" {
			raw, err := os.ReadFile(filepath.Join(root, tc.file))
			if err != nil {
				t.Fatal(err)
			}
			if text = string(raw); tc.old != "" {
				if strings.Count(text, tc.old) != 1 {
					t.Fatal("the example no longer matches the source", tc.file, tc.old)
				}
				text = strings.Replace(text, tc.old, tc.new, 1)
			}
		}
		dir := t.TempDir()
		writeSource(t, dir, "base.go", fixture)
		path := filepath.Join(dir, tc.file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		const status = "internal/feature/pages/read_status.go"
		if tc.file == shared {
			raw, err := os.ReadFile(filepath.Join(root, status))
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(dir, status), string(raw))
		}
		r, err := Scan(dir)
		if err != nil {
			t.Fatal(err)
		}
		if tc.file == shared {
			required := map[string]bool{
				shared + ":*App.newPageRead": true, shared + ":*pageRead.start": true,
				shared + ":*pageRead.bindCommand": true, shared + ":*pageRead.authorized": true, shared + ":*pageRead.ownsSlot": true, shared + ":*pageRead.ownsPage": true, shared + ":*pageRead.bound": true,
				shared + ":pageRead.nextPageRead": true, shared + ":pageRead.restoredWorktree": true, shared + ":*pageRead.inlineDetail": true,
				shared + ":*pageRead.discard": true, shared + ":*pageRead.current": true, shared + ":*pageRead.publish": true,
				status + ":ReadStatus": true,
			}
			for _, f := range r.Functions {
				if f.Boundary == "execution" {
					delete(required, f.Key)
				}
			}
			if len(required) != 0 {
				t.Error("the shared read escapes function review", required)
			}
		}
		var found []string
		for _, v := range r.Violations {
			if strings.HasPrefix(v, "page read ") || strings.Contains(v, "guard missing") || strings.Contains(v, "admission") {
				found = append(found, v)
			}
		}
		if issues := strings.Join(found, "\n"); tc.want == "" && issues != "" || !strings.Contains(issues, tc.want) {
			t.Errorf("%s: %q -> %q\nwant %q\n%s", tc.file, tc.old, tc.new, tc.want, issues)
		}
	}
}

// The rules hold whatever a variable is called.
func TestPageReadsCannotGoAroundTheSharedStartAndIdentity(t *testing.T) {
	const identity, bypass = "changes its identity", "bypasses the shared start or publication"
	refused := []struct{ body, want string }{
		{"t := plan.task; t.Kernel.Commit()", bypass},
		{"e.Kernel.CommitGuard()", bypass},
		{"commit := e.Kernel.Commit; commit()", bypass},
		{"a.runTask(nil)", bypass},
		{"a.taskRepo(plan.slot, nil)", bypass},
		{"start := a.taskRepo; start(plan.slot, nil)", bypass},
		{"r := &plan.pageRead; r.guard = guard{}", identity},
		{"other := plan; other.generation = 1", identity},
		{"plan.execution = e", identity},
		{"plan.generation++", identity},
		{"(plan).generation += 1", identity},
		{"plan.guard.owner = 1", identity},
		{"plan.guard.retarget()", identity},
		{"write:=plan.guard.retarget;write()", identity},
		{"n := &plan.generation; *n = 1", identity},
		{"plan.pageRead = pageRead{}", identity},
		{"*plan = tagRead{}", identity},
		{"for plan.generation = range 3 {}", identity},
		{"plan.page, plan.name = nil, \"\"", identity},
		{"*plan.page = page{}", "replaces a whole page"},
	}
	allowed := []string{
		"plan.start(nil)",
		"plan.name = \"\"",
		"plan.slot.err = \"\"",
		"plan.page.count++",
		"plan.resources = 1",
		"copied := plan.guard; copied.owner = 1",
		"_ = plan.guard.observed()",
		"copied:=plan.guard;copied.retarget()",
		"_ = &plan.name",
		"next := *plan.page; plan.page.count = next.count",
	}
	source := &strings.Builder{}
	source.WriteString("package app\ntype tagRead struct { pageRead; name string }\n")
	bodies := append([]string{}, allowed...)
	for _, tc := range refused {
		bodies = append(bodies, tc.body)
	}
	for i, body := range bodies {
		fmt.Fprintf(source, "func (a *App) case%d_(plan *tagRead, e *execution) { %s }\n", i, body)
	}
	root := t.TempDir()
	for file, text := range map[string]string{
		"go.mod":                       "module xggit\n\ngo 1.27\n",
		"internal/cmdkernel/kernel.go": "package cmdkernel\ntype Execution struct{}\nfunc (e *Execution) Commit() {}\nfunc (e *Execution) CommitGuard() {}\n",
		pageReadFile: `package app
import "xggit/internal/cmdkernel"
type App struct{}
type execution struct{ Kernel *cmdkernel.Execution }
type guard struct{ owner int }
func(g *guard)retarget(){g.owner++}
func(g guard)observed()int{return g.owner}
type slot struct{ err string }
type page struct{ count int }
type pageRead struct { page *page; slot *slot; guard guard; execution *execution; task *execution; generation int; resources int }
func (r *pageRead) start(work func() (func(), error)) { r.generation = 1 }
func (a *App) runTask(work func() (func(), error)) {}
func (a *App) taskRepo(s *slot, work func() (func(), error)) {}
`,
		"internal/app/tag_read_result.go": source.String(),
		"internal/app/history_read_result.go": `package app
type historyReadPlan struct {pageRead}
func publishCommandHistoryResult(plan *historyReadPlan) { plan.task.Kernel.Commit() }
func installSnapshotHistoryResult(plan *historyReadPlan) { plan.task.Kernel.Commit() }
func beginHistoryRead(a *App){ a.runTask(nil) }
`,
		"internal/app/detail_read_result.go": `package app
type detailReadPlan struct {pageRead}
func publishCommandDetailResult(plan *detailReadPlan) {
	send:=plan.task.Kernel.Commit
	send()
}
func beginDetailRead(plan *detailReadPlan) { plan.execution = nil }
`,
		"internal/app/elsewhere.go": "package app\nfunc rewind(plan *tagRead) { plan.generation-- }\nfunc other(a *App, e *execution) { a.runTask(nil); e.Kernel.Commit() }\n",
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
	checkPageReads(&r, packages)
	issues := strings.Join(r.Violations, "\n")
	for i, body := range bodies {
		found := strings.Contains(issues, fmt.Sprintf("in case%d_:", i))
		if i < len(allowed) {
			if found {
				t.Error("refused", body)
			}
		} else if want := refused[i-len(allowed)].want; !strings.Contains(issues, fmt.Sprintf("%s in case%d_:", want, i)) {
			t.Error("accepted", body)
		}
	}
	for _, caseName := range []string{"installSnapshotHistoryResult", "beginHistoryRead", "publishCommandDetailResult"} {
		if !strings.Contains(issues, bypass+" in "+caseName+":") {
			t.Error("missing bypass", caseName)
		}
	}
	if strings.Contains(issues, "in publishCommandHistoryResult:") || !strings.Contains(issues, identity+" in beginDetailRead:") {
		t.Error("typed publication or frozen execution was judged wrongly", issues)
	}
	if !strings.Contains(issues, identity+" in rewind:") || strings.Contains(issues, "in other:") {
		t.Error("other files are judged wrongly", issues)
	}
}

// Exercise the source gate on a few statements instead of rescanning the
// application for every mistake. Keep all names except the broken edge.
func TestPageReadHandoffsCannotBorrowAnUnrelatedOwner(t *testing.T) {
	for _, tc := range []struct{ file, fn, body, issue string }{
		{"history_read_result", "beginHistoryRead", "child := plan.nextPageRead(p.primaryReadSlot())", "handoff outside"},
		{"history_read_result", "beginHistoryRead", "next := plan.nextPageRead; next(p.primaryReadSlot())", "handoff outside"},
		{"search_read_result", "publishSearchResult", "if delivery.Context {plan.nextPageRead(&p.searchJob)}", "handoff outside"},
		{"detail_read_result", "beginDetailRead", "if plan.Read.Immediate(selected) {} else { plan.inlineDetail(parent) }", "handoff outside"},
		{"detail_read_result", "beginDetailRead", "plan.nextPageRead(&p.statsJob)", "handoff outside"},
		{"detail_read_result", "installDetailResult", "plan.inlineDetail(parent)", "handoff outside"},
		{"page_restore_read", "other", "plan.restoredWorktree(a)", "handoff outside"},
		{"other", "other", "plan.nextPageRead(slot)", "handoff outside"},
		{"page_restore_read", "beginPageRestore", "plan.bindCommand(a)", "rebinds a read"},
		{"other", "other", "a.repositoryTaskResources(e,slot,repo)", "second task environment"},
		{"history_requests", "historyMode", "plan.bindCommand(a);plan.bindCommand(a)", "rebinds a read"},
		{"history_requests", "historyMode", "read.bindCommand(a)", "rebinds a read"},
		{"history_requests", "historyMode", "use:=plan.bindCommand;use(a)", "rebinds a read"},
		{"history_requests", "historyMode", "return", "does not bind"},
	} {
		path := "internal/app/" + tc.file + ".go"
		src := "package app; func " + tc.fn + "(){" + tc.body + "}"
		f, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		var report Report
		pageReadSource(&report, path, f)
		if !strings.Contains(strings.Join(report.Violations, " "), tc.issue) {
			t.Error("accepted", tc, report.Violations)
		}
	}
}
