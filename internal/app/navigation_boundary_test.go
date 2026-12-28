package app

import (
	"reflect"
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/workspace"
	"xggit/internal/navigationcommand"
	"xggit/internal/navigationui"
	"xggit/internal/navigationview"

	"github.com/egoist/mygo/ui"
)

func TestNavigationReportsRejectReplacedOriginalOwnersAndScenes(t *testing.T) {
	for _, kind := range []string{"navigator", "sidebar"} {
		for _, change := range []string{"page-instance", "same-id-page", "owner", "epoch", "run", "refs", "reopen"} {
			if kind == "sidebar" && change == "reopen" {
				continue
			}
			t.Run(kind+"/"+change, func(t *testing.T) {
				a := sidebarFixture(t)
				s := a.current()
				p := s.current()
				auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
				var frame navigationFrame
				var side sidebarFrame
				_ = ui.NewTester(func(c *ui.Context) {
					if kind == "navigator" {
						frame = a.navigatorProjection(c)
					} else {
						side = a.sidebarProjection(c, s)
					}
				}, 600, 500)
				report := navigationui.Report{Scene: frame.scene}
				if kind == "navigator" {
					report.Reading = frame.model.Values().Navigator.Reading
					report.Actions = []navigationui.Action{{Kind: navigationview.Select, Scene: frame.scene, Token: frame.token, Direction: "next", Source: "shortcut"}}
				} else {
					report.Scene, report.Reading = side.scene, side.model.Values().Sidebar.Reading
					report.Actions = []navigationui.Action{{Kind: navigationview.Preference, Scene: side.scene, Token: side.token, Name: "query", Value: "stale write", Source: "button"}}
				}
				switch change {
				case "page-instance":
					p.commandInstance++
				case "same-id-page":
					next := *p
					next.commandInstance++
					s.pages.Replace(0, &next)
				case "owner":
					next := *s
					next.commandEpoch++
					a.sessions.Replace(0, &next)
				case "epoch":
					s.commandEpoch++
				case "run":
					a.commands.run = "replacement-run"
				case "refs":
					s.refs[0].OID = "replacement-oid"
				case "reopen":
					auxiliaryRun(t, a, "panel.close", panelExample{Panel: "navigator"})
					auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
				}
				roots, selected, filter := a.commands.Len(), a.navigator.SelectedID(), s.current().sidebar.Filter()
				var err error
				if kind == "navigator" {
					err = a.consumeNavigatorReport(frame, report)
				} else {
					err = a.consumeSidebarReport(side, report)
				}
				if err == nil || a.commands.Len() != roots || a.navigator.SelectedID() != selected || s.current().sidebar.Filter() != filter {
					t.Fatal("stale UI report published business state", err)
				}
			})
		}
	}
}
func TestNavigationFrozenMenuCannotRetargetLaterReferenceOrPage(t *testing.T) {
	for _, change := range []string{"unchanged", "page-instance", "same-id-page", "owner", "refs", "favorites", "query", "executor"} {
		t.Run(change, func(t *testing.T) {
			a := sidebarFixture(t)
			s := a.current()
			p := s.current()
			s.current().timeline = s.current().timeline.WithHidden(map[string]bool{})
			row := sideRow{Kind: "branch", Target: s.refs[0].Name, Label: "branch"}
			frame := referenceMenuFixture(a, s, row)
			tt := ui.NewTester(func(c *ui.Context) {
				ui.MenuButton(c, "frozen menu", func(m *ui.Menu) { renderNavigationMenuFixture(a, m, frame) })
			}, 400, 300)
			if err := tt.Click("frozen menu"); err != nil {
				t.Fatal(err)
			}
			switch change {
			case "page-instance":
				p.commandInstance++
			case "same-id-page":
				next := *p
				next.commandInstance++
				s.pages.Replace(0, &next)
			case "owner":
				next := *s
				next.commandEpoch++
				a.sessions.Replace(0, &next)
			case "refs":
				s.refs[0].OID = "replacement-oid"
			case "favorites":
				a.prefs.Stars[s.repo.Identity()] = []bookmark.Bookmark{{Kind: "branch", Target: "different"}}
			case "query":
				{
					nextQuery := p.timeline.Query()
					nextQuery.Text = "new applied query"
					p.timeline = p.timeline.WithQuery(nextQuery)
				}
			case "executor":
				a.prefs.GitExecutable = "missing-new-executor"
			}
			roots := a.commands.Len()
			before := cmdkernel.Key(a.prefs.Stars)
			if err := tt.ChooseMenuItem("收藏 / 取消收藏"); err != nil {
				t.Fatal(err)
			}
			if change == "unchanged" {
				if a.commands.Len() != roots+1 || !a.isStarred(s, row) {
					t.Fatal("real menu did not publish favorite")
				}
			} else if a.navigationMenuValid(frame.plan) || a.commands.Len() != roots || cmdkernel.Key(a.prefs.Stars) != before {
				t.Fatal("old native menu retargeted current state")
			}
		})
	}
}

func TestSidebarGroupLayoutMenuUsesOriginalProjection(t *testing.T) {
	for _, stale := range []bool{false, true} {
		a := sidebarFixture(t)
		s := a.current()
		var frame sidebarFrame
		_ = ui.NewTester(func(c *ui.Context) { frame = a.sidebarProjection(c, s) }, 600, 500)
		sidebar := frame.model.Values().Sidebar
		key, scope := "", ""
		var target navigationcommand.Target
		for i, row := range sidebar.Rows {
			if row.Header {
				target = navigationcommand.Target{Area: "row", Index: i, Row: row.Key}
				menu := a.bindSidebarCommands(frame).Menu(target)
				scope = menu.Scope
				for _, item := range menu.Items {
					if item.Label == a.tr("展开全部分组和目录") {
						key = item.Key
					}
				}
				break
			}
		}
		if key == "" || a.commands.Len() != 0 {
			t.Fatal("missing group expansion menu, or rendering executed a command")
		}
		if stale {
			s.refs[0].OID = "replacement-oid"
		}
		err := a.consumeSidebarReport(frame, navigationui.Report{Scene: frame.scene, Reading: sidebar.Reading, Actions: []navigationui.Action{
			{Kind: navigationview.SidebarMenu, Scene: frame.scene, Token: frame.token, Target: key, Source: "menu", Scope: scope, SidebarTarget: target},
		}})
		_, view := a.sidebarRowsSnapshot(s)
		if stale {
			if err == nil || a.commands.Len() != 0 || !view.closed("BRANCHES") {
				t.Fatal("stale menu changed branch expansion", err)
			}
		} else if err != nil || a.commands.Len() != 1 || view.closed("BRANCHES") {
			t.Fatal("group menu did not expand original branch group", err)
		}
	}
}

func TestNavigationMissingSelectionQueriesMatchDerivedUIWithoutInstalling(t *testing.T) {
	a := sidebarFixture(t)
	s := a.current()
	s.current().sidebar = s.current().sidebar.WithCursor("missing-saved-row")
	auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	a.navigator = a.navigator.WithSelection("missing-saved-candidate")
	a.prepareNavigatorPresentation()
	var nav navigationFrame
	var side sidebarFrame
	runtime := navigationui.New()
	tt := ui.NewTester(func(c *ui.Context) {
		nav = a.navigatorProjection(c)
		side = a.sidebarProjection(c, s)
		runtime.Sidebar(c, side.model, a.bindSidebarCommands(side))
	}, 600, 500)
	roots := a.commands.Len()
	state := a.UIState()
	nv, sv := nav.model.Values().Navigator, side.model.Values().Sidebar
	if nv.Selected < 0 || sv.Cursor < 0 || !sv.CursorIsFallback {
		t.Fatal("fixture missing derived fallback")
	}
	if state.Navigator.Selected != nv.Rows[nv.Selected].ID || state.Navigator.RequestedSelection != "missing-saved-candidate" || state.Repositories[0].SidebarCursorKey != sv.Rows[sv.Cursor].Key || state.Repositories[0].SidebarRequestedCursorKey != "missing-saved-row" {
		t.Fatal("query does not describe visible selection")
	}
	if a.navigator.SelectedID() != "missing-saved-candidate" || s.current().sidebar.Cursor() != "missing-saved-row" || a.commands.Len() != roots || !reflect.DeepEqual(a.UIState(), state) {
		t.Fatal("query installed selection or changed token")
	}
	row := sv.Rows[sv.Cursor]
	bounds, ok := tt.Find(row.Label)
	if !ok {
		t.Fatal("missing fallback row")
	}
	y := int(bounds.Y + bounds.H/2)
	plain := tt.Image().At(4, y)
	s.current().sidebar = s.current().sidebar.WithCursor(row.Key)
	tt.Frame()
	if side.model.Values().Sidebar.CursorIsFallback || tt.Image().At(4, y) == plain {
		t.Fatal("fallback row should gain an outline only when actually selected")
	}
}

func TestNavigatorStaleActionIsDiscardedWithoutExecuting(t *testing.T) {
	a := navFixture()
	auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
	var frame navigationFrame
	_ = ui.NewTester(func(c *ui.Context) { frame = a.navigatorProjection(c) }, 650, 550)
	roots := a.commands.Len()
	v := frame.model.Values().Navigator
	report := navigationui.Report{Scene: frame.scene, Reading: v.Reading, Actions: []navigationui.Action{{
		Kind: navigationview.Activate, Scene: frame.scene, Token: "old-candidates", Target: v.Rows[0].ID, Source: "palette",
	}}}
	if err := a.consumeNavigatorReport(frame, report); err != errStaleNavigatorEvent || a.commands.Len() != roots || !a.navigator.Open() || a.navigator.Err() != "" {
		t.Fatal("stale action escaped the discard path", err)
	}
	report.Actions[0].Token, report.Actions[0].Source = frame.token, "invalid"
	if err := a.consumeNavigatorReport(frame, report); err == nil || err == errStaleNavigatorEvent {
		t.Fatal("malformed event was classified as stale", err)
	}
}

func TestNavigationSameReportSelectionPrefixStillActivatesOriginalTarget(t *testing.T) {
	for _, kind := range []navigationview.ActionKind{navigationview.Submit, navigationview.Activate} {
		t.Run(map[navigationview.ActionKind]string{navigationview.Submit: "submit", navigationview.Activate: "activate"}[kind], func(t *testing.T) {
			a := sidebarFixture(t)
			s := a.current()
			first := s.current()
			second := newPage(s.repo, "second page", "history")
			s.pages.Append(second)
			auxiliaryRun(t, a, "navigation.open", cmdexec.Empty{})
			auxiliaryRun(t, a, "navigation.input", navigatorInput{Category: "pages"})
			var frame navigationFrame
			_ = ui.NewTester(func(c *ui.Context) { frame = a.navigatorProjection(c) }, 700, 600)
			target := ""
			for id, candidate := range frame.candidates {
				if candidate.Page == second {
					target = id
				}
			}
			if target == "" || s.current() != first {
				t.Fatal("page fixture missing")
			}
			// Force a distinct starting selection through the actual formal path.
			for id, candidate := range frame.candidates {
				if candidate.Page == first {
					auxiliaryRun(t, a, "navigation.select", navigatorInput{Target: id})
				}
			}
			_ = ui.NewTester(func(c *ui.Context) { frame = a.navigatorProjection(c) }, 700, 600)
			roots := a.commands.Len()
			report := navigationui.Report{Scene: frame.scene, Reading: frame.model.Values().Navigator.Reading, Actions: []navigationui.Action{
				{Kind: navigationview.Select, Scene: frame.scene, Token: frame.token, Target: target, Source: "internal"},
				{Kind: kind, Scene: frame.scene, Token: frame.token, Target: target, Source: "palette"},
			}}
			if err := a.consumeNavigatorReport(frame, report); err != nil {
				t.Fatal(err)
			}
			if s.current() != second || a.navigator.Open() || a.commands.Len() != roots+2 {
				t.Fatal("successful same-report selection prefix swallowed activation")
			}
			result := mustUICommandResult(t, a, a.commands.LatestID())
			if result.CommandID != "page.activate" || result.Status != "completed" {
				t.Fatal("actual activation missing", result.Status)
			}
		})
	}
}
func TestNavigationSnapshotInstallDoesNotRequestFocusOrReplay(t *testing.T) {
	a := sidebarFixture(t)
	a.resume = &workspaceRuntime{panels: &savedPanels{savedNavigator: savedNavigator{Palette: true, NavigatorQuery: "draft", NavigatorSelection: "missing", NavigatorCategory: ""}}, input: workspace.NewInputs(nil, "", nil, "repo/retained/input")}
	roots := a.commands.Len()
	a.restorePanels()
	if !a.navigator.Open() || a.navigator.Query() != "draft" || a.navigator.SelectedID() != "missing" || a.navigator.Category() != "全部" || a.navigator.Focus() || a.resume.input.Restoring() != "repo/retained/input" || a.commands.Len() != roots {
		t.Fatal("snapshot replayed command or requested fresh focus")
	}
	_ = ui.NewTester(a.paletteView, 700, 600)
	if a.navigator.Focus() || a.navigator.SelectedID() != "missing" || a.commands.Len() != roots {
		t.Fatal("rendering restored navigator replayed selection/focus")
	}
}
