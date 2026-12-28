package commandaudit

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestNavigationFeatureRejectsForeignInstallAndAlias(t *testing.T) {
	files := map[string]string{
		"internal/feature/sidebar/values.go": `package sidebar
 type State struct{}
 type Reading struct{}
 type Membership struct{}
 type RefOrder struct{}
 func(State)WithCursor(){}
 func(Reading)At(){}
 func(Membership)Delivered(){}
 func(Reading)Position(){}`,
		"internal/feature/navigator/values.go": `package navigator
 type Model struct{}
 type Trail struct{}
 type Recents struct{}
 type Pending struct{}
 type CommitSource[O, P comparable] struct{}
 func(Model)Closed(){}
 func(Model)Presentation(){}
 func(Trail)Push(){}
 func(Trail)Describe(){}
 func(Recents)Remember(){}
 func(Model)Count(){}`,
		"internal/app/wrong.go": `package app
 import n "xggit/internal/feature/navigator"
 import s "xggit/internal/feature/sidebar"
 type testPage struct{sidebar s.State;reading s.Reading; membership s.Membership}
 type testApp struct{nav n.Model;trail n.Trail;recents n.Recents;pending n.Pending}
 func replace(a *testApp){a.nav=n.Model{}}
 func inject(a *testApp,b *testApp){a.trail=b.trail}
 func alias(p *s.State){*p=s.State{}}
 func retain(p *testPage)*s.Membership{return &p.membership}
 func swap(p *testPage){p.reading=s.Reading{}}
 func learn(a *testApp){a.recents.Remember()}
 func bypass(a *testApp){a.nav.Closed()}
 func project(a *testApp){a.nav.Presentation()}
 func exposeTrail(a *testApp){a.trail.Describe()}
 func jump(a *testApp){a.trail.Push()}
 func move(p *testPage){p.sidebar.WithCursor()}
 func scroll(p *testPage){p.reading.At()}
 func finish(p *testPage){p.membership.Delivered()}
 type orderAlias = s.RefOrder
 func overwriteOrder(p *orderAlias){*p=orderAlias{}}
 func overwriteCommits(v *n.CommitSource[int, int]){*v=n.CommitSource[int, int]{}}
 func replaceOrder(p *struct{cached orderAlias}){p.cached=orderAlias{}}
 func leakOrder(p *struct{cached orderAlias})*orderAlias{return &p.cached}
 func clearPending(a *testApp){a.pending=n.Pending{}}
 func view(p *testPage,a *testApp){p.reading.Position();a.nav.Count()}`,
	}
	// A real type-check of a separate module catches aliases, including
	// replacements through a pointer rather than a syntactic page selector.
	r := scanned(t, files)
	issues := strings.Join(r.Violations, "\n") + "\n"
	for _, name := range []string{"replace", "inject", "alias", "retain", "swap", "learn", "bypass", "project", "exposeTrail", "jump", "move", "scroll", "finish", "clearPending", "overwriteOrder", "overwriteCommits", "replaceOrder", "leakOrder"} {
		if !strings.Contains(issues, "app/wrong.go:"+name+"\n") {
			t.Errorf("unreviewed navigation writer %s", name)
		}
	}
	if strings.Contains(issues, "app/wrong.go:view\n") {
		t.Fatal("read-only projection rejected", issues)
	}
}

func TestNavigationProjectionCannotReplaceAUserSelection(t *testing.T) {
	for _, tc := range []struct{ file, src string }{
		{"internal/app/navigation_host.go", `func(a *App)prepareNavigatorPresentation(){a.navigator=another}`},
		{"internal/app/sidebar_list.go", `func(a *App)prepareSidebarPresentation(){owner.current().sideReading=other}`},
		{"internal/app/sidebar_list.go", `func(a *App)captureSidebarComponentReading(){owner.current().sideReading=other}`},
		{"internal/feature/navigator/state.go", `func(n Model)Presentation(){n.selectedID="another"}`},
		{"internal/feature/navigator/state.go", `func(n Model)Capture(){n.results[0].Item.Title="bad"}`},
		{"internal/feature/navigator/state.go", `func(n Model)Refresh(){n.source[0].Target="bad"}`},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), tc.file, "package sample\n"+tc.src, 0)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		navigationUISource(&r, tc.file, file)
		if !strings.Contains(strings.Join(r.Violations, "\n"), "navigation derived projection") {
			t.Errorf("unprotected %s", tc.src)
		}
	}
}
