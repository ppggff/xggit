package commandaudit

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A compilable module exercises the same compiler import, file discovery and
// Scan -> Check path as the real repository, including newly introduced files.
func TestTypedWorkspaceNavigation(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module xggit\n\ngo 1.27\n"), 0600); err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("../workspacenav/tabs.go")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "internal", "workspacenav")
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "tabs.go"), source, 0600); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "internal/cmdkernel/execution.go"), `package cmdkernel
type Execution struct{}
func(*Execution) Commit(x,y int, apply func()){apply()}
`)
	writeSource(t, root, "owners.go", `package app
import nav "xggit/internal/workspacenav"
type page struct{}
type pageList = nav.Tabs[*page]
type session struct{ pages pageList }
type App struct{ sessions nav.Tabs[*session] }
func(a *App) selectRepository(s *session){a.sessions.Select(s)}
func(a *App) installRepositoryOrder(){}
type workspaceTabs struct{}
func(workspaceTabs) install(*App){}
type pageOpenPlan struct{owner *session; destination *page}
func(p pageOpenPlan) install(){p.owner.pages.Select(p.destination)}
func(a *App) publishReadLifecycle(_ int,_ string,_ int,_ int,apply func()){apply()}
func attach(func()){}
func readGeneric[T any](x *T)T{return *x}
func setNumber[T any](dst *T, v T){*dst=v}
func readCopy[T any](v T) T {
 var result T
 result = v
 return result
}
func chooseLater(func(*page)bool){}
type otherTabs struct{}
func(otherTabs) Select(*page) bool {return false}
type other struct{ pages otherTabs }
func(other) selectRepository(*session){}
`)
	writeSource(t, root, "new_reader.go", `package app
func read(a *App,s *session,p *page,v other){
 _ = a.sessions.Current()
 _ = readGeneric(s)
 var snapshot session
 snapshot = readCopy(*s)
 _ = snapshot.pages.Index()
 n:=0; setNumber(&n,1)
 copied:=s.pages
 copied=a.sessions.At(0).pages
 _=copied.Index()
 _=s.pages.Lifetime()
 reordered:=s.pages.Snapshot()
 if len(reordered)>0{reordered[0]=p}
 for _,page:=range s.pages.All(){_ = page}
 chooseLater(v.pages.Select)
 v.selectRepository(s)
}
func(a *App) addPage(p pageOpenPlan) {a.publishReadLifecycle(1,"",0,0,p.install)}
func(a *App) openConfigured(s *session){a.selectRepository(s)}
`)
	assertClean := func() {
		t.Helper()
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		// The other audits expect full production implementations for these
		// named publication functions. This module supplies only their signatures.
		// Moved samples also break the rule that only the host holds navigation.
		for _, issue := range Check(r, reviewed(r)) {
			if strings.Contains(issue, "workspace navigation") && !strings.Contains(issue, "used outside the application host") {
				t.Fatal(issue)
			}
		}
	}
	const originalSwap = `package app
type closedPageInverse struct{}
func(a *App) commitInverse(e,v,after int,swap func()){}
func(r closedPageInverse) applyInverse(a *App,plan workspaceTabs) {
 a.commitInverse(0,0,0,func(){plan.install(a)})
}
`
	writeSource(t, root, "original_swap.go", originalSwap)
	const catalogSwap = `package app
import "xggit/internal/cmdkernel"
func(a *App) installCatalogSource(effects int,k *cmdkernel.Execution) {
 apply := func() { a.installRepositoryOrder() }
 if effects > 0 { k.Commit(0,effects,apply) } else { apply() }
}
`
	writeSource(t, root, "catalog_swap.go", catalogSwap)
	assertClean()

	tests := []struct{ name, body, want string }{
		{"newPageSwitch", "s.pages.Select(p)", "Tabs.Select"},
		{"changeRepository", "a.sessions.SelectAt(0)", "Tabs.SelectAt"},
		{"appendPage", "s.pages.Append(p)", "Tabs.Append"},
		{"replacePage", "s.pages.Replace(0,p)", "Tabs.Replace"},
		{"reopenPage", "s.pages.Reopen(0,p)", "Tabs.Reopen"},
		{"borrowAndClose", "borrow:=&s.pages; borrow.CloseAt(0,nav.SelectPrevious)", "borrow writable Tabs"},
		{"borrowForHelper", "pass(&a.sessions)", "borrow writable Tabs"},
		{"passSelection", "chooseLater((s.pages.Select))", "Tabs.Select"},
		{"holdMethodExpression", "_ = (*pageList).CloseAt", "Tabs.CloseAt"},
		{"callback", "attach(func(){ s.pages.Install([]*page{p},0) })", "Tabs.Install"},
		{"indirectField", "parent:=struct{*session}{s}; parent.pages.Select(p)", "Tabs.Select"},
		{"replaceOrder", "s.pages=nav.Of(p)", "replace Tabs"},
		{"writeThroughAlias", "var ref *pageList; *ref=s.pages", "replace Tabs"},
		{"rangeAssignment", "for _,s.pages=range []pageList{nav.Of(p)}{}", "replace Tabs"},
		{"replaceOwner", "*s=session{}", "replace workspace owner"},
		{"overwriteBorrowedLocal", "var live session; keep(&live); live=*s", "replace workspace owner"},
		{"replaceConvertedOwner", "type view session; *(*view)(s)=view{}", "replace workspace owner"},
		{"callInstaller", "a.selectRepository(s)", "App.selectRepository"},
		{"captureInstaller", "attach((pageOpenPlan{s,p}).install)", "pageOpenPlan.install"},
	}
	writeSource(t, root, "original_swap.go", strings.Replace(originalSwap, "a.commitInverse(0,0,0,", "attach(", 1))
	writeSource(t, root, "catalog_swap.go", strings.Replace(catalogSwap, "else { apply()", "else { go apply()", 1))
	var contents strings.Builder
	contents.WriteString("package app\nimport nav \"xggit/internal/workspacenav\"\nfunc pass(*nav.Tabs[*session]){}\n")
	for _, tc := range tests {
		fmt.Fprintf(&contents, "func %s(a *App,s *session,p *page){%s}\n", tc.name, tc.body)
	}
	contents.WriteString(`var savedChoice = (*pageList).Select
func keep(*session) {}
func overwrite[T any](dst *T, v T) { *dst = v }
func forward[T any](dst *T, v T) { overwrite(dst, v) }
type copier[T any] struct{}
func (copier[T]) put(dst *T, v T) { *dst = v }
func clearSession(s *session) {
 forward(s, session{})
 copier[session]{}.put(s, session{})
}
func taggedChoice(s *buildChoice,p *page) { s.Select(p) }
`)
	writeSource(t, root, "unregistered_page.go", contents.String())
	feature := filepath.Join(root, "internal/feature/acting")
	writeFile(t, filepath.Join(feature, "acting.go"), "package acting\ntype Port interface { Act() }\n")
	writeFile(t, filepath.Join(feature, "port.go"), "//go:build !xggit_log_soak\n\npackage acting\nfunc usual(p Port) { p.Act() }\n")
	writeFile(t, filepath.Join(feature, "soak.go"), "//go:build xggit_log_soak\n\npackage acting\nfunc special(p Port) { p.Act() }\n")
	writeSource(t, root, "new_soak.go", "//go:build xggit_log_soak\n\npackage app\nfunc soakSwitch(s *session,p *page){s.pages.Select(p)}")
	writeSource(t, root, "default_choice.go", "//go:build !xggit_log_soak\n\npackage app\ntype buildChoice = otherTabs")
	writeSource(t, root, "soak_choice.go", "//go:build xggit_log_soak\n\npackage app\ntype buildChoice = pageList")
	writeSource(t, root, "future_choice.go", "//go:build xggit_uncovered_fixture\n\npackage app\nfunc otherBuild(s *session,p *page){s.pages.Select(p)}")
	// Even the writer's own file grants no authority to another receiver, and
	// an approved caller must install in its receipt or by direct call.
	writeSource(t, root, "trusted_filename.go", `package app
func(other) install(s *session,p *page){s.pages.Select(p)}
func(a *App) addUnavailable(s *session){
 go a.selectRepository(s)
 defer a.selectRepository(s)
 attach(func(){a.selectRepository(s)})
}
func(a *App) activateLifecyclePage(p pageOpenPlan){attach(p.install)}
`)
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	// Refreshing ordinary review digests must not bless these structural issues.
	issues := Check(r, reviewed(r))
	wantIssue := func(file, name, operation string) {
		t.Helper()
		if !slices.ContainsFunc(issues, func(v string) bool {
			return strings.HasPrefix(v, "unreviewed workspace navigation: "+samplePath(t, file)+":") && strings.HasSuffix(v, ": "+name+": "+operation)
		}) {
			t.Errorf("missing diagnostic for %s / %s in %s", name, operation, file)
		}
	}
	for _, tc := range tests {
		wantIssue("unregistered_page.go", tc.name, tc.want)
	}
	for _, caller := range []string{"port.go:usual", "soak.go:special"} {
		if !slices.Contains(issues, "feature has its host act outside a listed step: internal/feature/acting/"+caller+":acting.Port.Act") {
			t.Error("accepted", caller)
		}
	}
	wantIssue("unregistered_page.go", "borrowAndClose", "Tabs.CloseAt")
	wantIssue("unregistered_page.go", "<package>", "Tabs.Select")
	wantIssue("unregistered_page.go", "overwrite", "replace workspace owner")
	wantIssue("unregistered_page.go", "copier.put", "replace workspace owner")
	wantIssue("unregistered_page.go", "taggedChoice", "Tabs.Select")
	detached := 0
	for _, issue := range issues {
		if strings.HasSuffix(issue, ": App.addUnavailable: App.selectRepository") {
			detached++
		}
	}
	if detached != 3 || !slices.Contains(issues, "workspace navigation build coverage missing: "+samplePath(t, "future_choice.go")) {
		t.Fatal("detached calls or unchecked build escaped", issues)
	}
	wantIssue("original_swap.go", "closedPageInverse.applyInverse", "workspaceTabs.install")
	wantIssue("catalog_swap.go", "App.installCatalogSource", "App.installRepositoryOrder")
	wantIssue("new_soak.go", "soakSwitch", "Tabs.Select")
	wantIssue("trusted_filename.go", "other.install", "Tabs.Select")
	wantIssue("trusted_filename.go", "App.activateLifecyclePage", "pageOpenPlan.install")
}
