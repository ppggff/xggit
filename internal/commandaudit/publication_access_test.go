package commandaudit

import (
	"fmt"
	"strings"
	"testing"
)

func TestRepositoryPublicationRequiresTheOwningOperation(t *testing.T) {
	judgeControllers(t, "internal/app/shortcut.go", `package app
 type App struct{}
 type session struct{}
 type page struct{}
 func (*session) installReferences(){}
 func (*session) acceptSource(){}
 func (*session) installDisplayName(){}
 func (*page) invalidateMembership(){}
 func (*page) installOpeningOptions(){}
 `, []string{
		"s:=new(session); x:=s; x.installReferences()",
		"s:=new(session); delayed:=s.acceptSource; delayed()",
		"(*session).installDisplayName(nil)",
		"p:=new(page); p.invalidateMembership()",
		"p:=new(page); p.installOpeningOptions()",
	}, nil)
}

func TestPageRepositoryAndStateHaveSpecificPublishers(t *testing.T) {
	judgeControllers(t, "internal/app/helper.go", `package app
 type App struct{}
 type page struct{}
 func(*page)bindPageRepository(int){}
 func(*page)installPageState(int){}
 `, []string{"p:=new(page); p.bindPageRepository(1)", "p:=new(page); f:=p.installPageState; f(1)", "p:=new(page); p.installPageState(1)"}, nil)
}

func TestPageControllerRejectsPromotedStateAndPointerWrites(t *testing.T) {
	pkgs := loadOwnedSamples(t, map[string]string{
		"internal/feature/pages/state.go": `package pages
 type State struct{kind int}
 func(s State) WithKind(k int)State{s.kind=k;return s}
 `,
		"internal/app/page_state.go": `package app
 import "xggit/internal/feature/pages"
 type pageState struct{pages.State;repo int}
 type page struct{pageState}
 func(p *page)installPageState(next pages.State){p.pageState=pageState{State:next,repo:p.repo}}
 func(p *page)bindPageRepository(repo int){p.pageState=pageState{State:p.State,repo:repo}}
 `,
		"internal/app/helper.go": `package app
 import "xggit/internal/feature/pages"
 type copyState=pages.State
 func direct(p,q *page){p.State=q.State}
 func promoted(p *page){p.State=p.WithKind(1)}
 func embedded(p *page){p.pageState.State=p.WithKind(1)}
 func shared(p *page){_= &p.State}
 func alias(s *copyState,p *page){*s=p.State}
 func overwrite(p *page,s pageState){x:=&p.pageState;*x=s}
 func clean(p *page)pageState{return pageState{State:p.WithKind(1),repo:p.repo}}
 `})
	var report Report
	checkFeatureControllers(&report, pkgs)
	got := strings.Join(report.Violations, "\n")
	for _, fn := range []string{"direct", "promoted", "embedded", "shared", "alias", "overwrite"} {
		if !strings.Contains(got, "app/helper.go:"+fn) {
			t.Errorf("accepted %s: %s", fn, got)
		}
	}
	if strings.Contains(got, "helper.go:clean") || strings.Contains(got, "page_state.go:") {
		t.Fatal(got)
	}
}

func TestActingForTheUserNeedsAListedCaller(t *testing.T) {
	source := &strings.Builder{}
	source.WriteString("package app\ntype App struct{}\n")
	refused := []string{`c := a; c.save()`, `defer a.save()`, `later := a.save; later()`, `(*App).save(a)`}
	for _, method := range actingMethods {
		fmt.Fprintf(source, "func (*App) %s() {}\n", method)
		refused = append(refused, "a."+method+"()")
	}
	judgeControllers(t, "internal/app/helper.go", source.String(), refused, nil)
}
