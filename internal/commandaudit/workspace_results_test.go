package commandaudit

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceResultPortsCannotReturnGenericOrAmbientPublication(t *testing.T) {
	for _, tc := range []struct{ file, source string }{
		{"escape.go", `func helper(){a.publishPageBody(p,body,apply)}`},
		{"escape.go", `func helper(){a.loadFiles(p)}`},
		{"escape.go", `func helper(){a.selectionChanged(s,p)}`},
		{"escape.go", `func helper(){a.selectCommit(s,p,c)}`},
		{"escape.go", `func helper(){apply:=a.installSnapshotHistoryResult;_ = apply}`},
		{"escape.go", `func helper(){p.installHistoryRange(q,index,scope)}`},
		{"escape.go", `func helper(){s.installPageMetadata(p,metadata)}`},
		{"pages.go", `func (s *session) installPageMetadata(){p.repo = fresh.Repo}`},
		{"history_range.go", `func(r historyRange) resolve(){s.referenceTips(repo,r.mode,r.included,nil)}`},
		{"history_range.go", `func(p *page) historyRangeFor(){p.timeline.RangeFor(q,nil,false)}`},
		{"history_range.go", `func(p *page) appliedHistoryRange(){p.timeline.AppliedRange(false)}`},
		{"history_read_result.go", `func(plan *historyReadPlan) sourceCurrent() bool {return readtarget.SameRepository(plan.page.repo,plan.repo)}`},
		{"escape.go", `func helper(){apply:=a.publishCommandDetailResult;_ = apply}`},
		{"escape.go", `type View struct{Plan *detailReadPlan}`},
		{"escape.go", `func helper(origin *historyReadPlan){}`},
		{"history_read_result.go", `type historyReadPlan struct{Apply func()}`},
		{"detail_read_result.go", `type detailReadPlan struct{Old interface{Execute()}}`},
		{"history_read_result.go", `var later *historyReadPlan`},
		{"history_read_result.go", `func(a *App)publishCommandHistoryResult(p *page,apply func()){apply()}`},
		{"detail_read_result.go", `func(a *App)installSnapshotDetailResult(p *page,apply func()){apply()}`},
		{"history_read_result.go", `func(a *App)installSnapshotHistoryResult(plan *historyReadPlan,result historyReadResult){a.ExecuteUICommand(request)}`},
		{"history_read_result.go", `func(a *App)continueSnapshotHistoryResult(plan *historyReadPlan,follow historyFollowup){a.recent(s,b)}`},
		{"detail_read_result.go", `import "github.com/egoist/mygo/ui";type detailReadPlan struct{Native *ui.Context}`},
		{"escape.go", `import h "xggit/internal/historyread";func helper(){f:=h.ReadWindow;_ = f}`},
		{"escape.go", `import d "xggit/internal/detailread";func helper(){d.Files(ctx,repo,request)}`},
		{"escape.go", `import d "xggit/internal/detailread";func helper(){_ = d.Select}`},
		{"escape.go", `import d "xggit/internal/detailread";func helper(){d.ReadFile(ctx,repo,request)}`},
		{"escape.go", `func(a *App) helper(){a.publishReadingFile(p, f)}`},
		{"escape.go", `func(a *App) helper(){a.commitFileSelection(e, result)}`},
		{"file_selection_execution.go", `func(a *App) commitFileSelection(e *cmdexec.Execution, result *selectedFileResult){result.content.install(a, e.file.page)}`},
	} {
		root := t.TempDir()
		writeSource(t, root, tc.file, "package app;"+tc.source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "workspace result") {
			t.Fatal("matching review returned generic/ambient result authority", tc)
		}
	}
}

func TestWorkspaceReadDomainCannotImportOrReceiveAuthority(t *testing.T) {
	for _, source := range []string{
		`import "xggit/internal/app";type Result struct{Owner *app.App}`,
		`import "os";func Read(){os.WriteFile(path,data,0600)}`,
		`import "time";func Read(){time.AfterFunc(time.Second,apply)}`,
		`import "time";func Read(){time.Now()}`,
		`import u "github.com/egoist/mygo/ui";type Result struct{Context *u.Context}`,
		`type Result struct{Apply func()}`,
		`func Read(apply func()){apply()}`,
		`type Result interface{Apply()}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "placeholder.go", fixture)
		file := filepath.Join(root, "internal/detailread/nested/read.go")
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("package detailread;"+source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "workspace result") {
			t.Fatal("read domain acquired hidden write authority", source)
		}
	}
}

func TestWorkspaceNavigationDependenciesStayInHost(t *testing.T) {
	for _, tc := range []struct{ pkg, dependency string }{
		{"gitread", "xggit/internal/workspacenav"},
		{"collaborationui", "xggit/internal/workspacenav"},
		{"workspacenav", "xggit/internal/gitread"},
	} {
		root := t.TempDir()
		writeSource(t, root, "placeholder.go", fixture)
		dir := filepath.Join(root, "internal", tc.pkg)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "invalid.go"), []byte("package "+tc.pkg+"\nimport _ \""+tc.dependency+"\""), 0600); err != nil {
			t.Fatal(err)
		}
		issues, err := applicationProcessDependencies(root)
		if err != nil || !strings.Contains(strings.Join(issues, "\n"), "workspace navigation") {
			t.Fatal(tc, issues, err)
		}
	}
}

func TestHistoryAdmissionRetainsSourceAndWindowGuards(t *testing.T) {
	for _, source := range []string{
		`func(s State)AcceptsSource()bool{return true}`,
		`func(s State)PrepareWindow(){ q=s.Query() }`,
	} {
		root := t.TempDir()
		writeSource(t, root, "host.go", "package app")
		path := filepath.Join(root, "internal", "feature", "history", "admission.go")
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package history;"+source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "history read guard missing admission.go") {
			t.Fatal(source)
		}
	}
}

func TestHistoryExpansionGuardsStayWithThePreparedWindow(t *testing.T) {
	for _, source := range []string{"func(w PreparedWindow)SourceCheck(){}", "func(w PreparedWindow)Expanded(){w.Request=ExpansionRequest(w.Request,shared,remote)}", "func(w PreparedWindow)Passive(){w.Record=false}"} {
		root := t.TempDir()
		writeSource(t, root, "host.go", "package app")
		path := filepath.Join(root, "internal", "feature", "history", "window_dispatch.go")
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package history;"+source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), "history read guard missing window_dispatch.go") {
			t.Fatal(source)
		}
	}
}

func TestMetadataGuardCannotBeRelaxedToRepositoryIdentity(t *testing.T) {
	for _, v := range []struct{ file, code string }{
		{"internal/historyread/discover.go", "func(fresh Repository)SameWorktree(current *Repo)bool{return current.Common==fresh.Repo.Common}"},
		{"internal/app/repository_session.go", "func(s *session)receivePageMetadata(fresh historyread.Repository){s.repo=fresh.Repo;s.installReferences(fresh)}"},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), v.file, "package sample\n"+v.code, 0)
		if err != nil {
			t.Fatal(err)
		}
		var report Report
		workspaceResultSource(&report, v.file, file)
		if len(report.Violations) == 0 {
			t.Fatal(v)
		}
	}
}

func TestWorkspaceResultRequiresBothOriginAndSuccessfulPriorDelivery(t *testing.T) {
	for _, sample := range []struct{ file, source string }{
		{"pages/admission", "func ReadAuthority()bool{return true}"},
		{"history/window_dispatch", "func ContinueWindow()bool{return next!=nil}"},
		{"detail/delivery", "func ContinueMerge()bool{return published}"},
		{"detail/prepare", "func CanBegin()bool{return true}"},
		{"detail/prepare", "func RetryHead()bool{return external}"},
	} {
		path := "internal/feature/" + sample.file + ".go"
		file, err := parser.ParseFile(token.NewFileSet(), path, "package sample\n"+sample.source, 0)
		if err != nil {
			t.Fatal(err)
		}
		var report Report
		workspaceResultSource(&report, path, file)
		if !strings.Contains(strings.Join(report.Violations, "\n"), "loses read ownership or continuation guard") {
			t.Fatal(sample)
		}
	}
}
