package app

// Native mount. Assemble native history rows, theme, input fields and frame identity.

import (
	"time"
	"xggit/internal/feature/tasks"
	"xggit/internal/graph"
	"xggit/internal/navigationview"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/historyrow"
	"xggit/internal/historyview"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
	"xggit/internal/tablecolumns"
	"xggit/internal/typeface"
	"xggit/internal/viewui"

	"github.com/egoist/mygo/ui"
)

// Only Core retains original writable owners and executable requests. The
// renderer receives the detached model plus opaque keys and finite intentions.
type historyFrame struct {
	editBlocked       bool
	ownerKey          string
	locale            string
	model             historyview.Snapshot
	owner             *session
	page              *page
	epoch, instance   uint64
	run, scene, token string
	plan              *navigationMenuPlan
	rows              *historyrow.Document
}

func (f *historyFrame) tr(key string) string { return english.Text([]string{f.locale})(key) }

type historyLanePalette [5]ui.Color

func (a *App) historyLaneColors(c *ui.Context) historyLanePalette {
	return a.colors.Graph(c.Theme().Dark)
}
func (colors historyLanePalette) color(key string) ui.Color {
	return (historyview.CommitStyle{Palette: colors}).Color(key)
}

func (a *App) historyScene(s *session, p *page) string {
	return a.pageMountScene("history", s, p)
}
func (a *App) historyFrameToken(s *session, p *page) string {
	return a.historyFrameTokenForMenu(s, p, a.navigationMenuToken(s))
}
func (a *App) historyFrameTokenForMenu(s *session, p *page, menuToken string) string {
	var locate historyLocateState
	if p.timeline.Find().Enabled && !p.hasComparisonTable() {
		locate = p.historyLocate()
	}
	return cmdkernel.Key([]any{a.historyScene(s, p), menuToken, historyProjectionToken(p), historySelectionToken(p), captureInputs(p), p.queries.Failed(), p.primaryJob.Seq, p.historyFilter().Editable, p.timeline.Draft().Term(), p.timeline.TermSelection().Token(), locate.Status, locate.Failure, p.findVersions.Revision(), locate.Generation, p.primaryJob.Busy, p.primaryJob.Err, a.exports.Slot().Seq, a.exports.Slot().Busy, a.prefs.HashLength, a.prefs.GraphLaneSpacing, a.prefs.Searches[p.repo.Identity()], p.searchPanel, p.OnlyFile(), p.timeline.Follow(), p.historyReadingVersion, p.historyGraphReadingVersion, p.historyConditionReadingVersion, a.tabLayouts[p.Kind()].Revision(), p.Comparison(), p.compare.Only(), p.comparison().Observe()})
}

func (a *App) projectHistory(c *ui.Context, s *session, p *page) historyFrame {
	a.historyOwnerGuard(s, p)
	projection, selection := historyProjectionToken(p), historySelectionToken(p)
	f := historyFrame{ownerKey: a.repositoryCommandKey(s), locale: c.Locale(), owner: s, page: p, epoch: s.commandEpoch, instance: p.commandInstance, run: a.commandRun(), scene: a.historyScene(s, p), plan: a.newNavigationMenuPlan(s)}
	f.token = a.historyFrameTokenForMenu(s, p, f.plan.token)
	field := func(name, value, label, placeholder string) historyview.Field {
		key := pageFocusKey(p, name)
		return historyview.Field{Key: key, Lifetime: a.textLifetime(key), Value: value, Label: f.tr(label), Placeholder: f.tr(placeholder)}
	}
	v := historyview.Values{
		NoRowHover: a.prefs.NoListHover("history"), NoRecordHover: a.prefs.NoListHover("search-records"), HoverAllowed: viewui.HoverAllowed(c),
		ColumnsToken: a.historyColumnsState(p).Token, Scene: f.scene, Token: f.token, TargetKey: f.scene, Projection: projection, SelectionToken: selection,
		OnlyFile: p.OnlyFile(), FileHistory: p.Kind() == pagekind.File, RecordsOpen: p.searchPanel.Open(), Shallow: p.repo.Shallow, FocusSerial: p.historyFocusSerial,
	}
	display := p.displayedHistory()
	findState := p.activeHistoryFind()
	v.LocateMode, v.LocalSearch = findState.Enabled, display.Mode != ""
	filter := p.historyFilter()
	f.editBlocked = history.EditBlocked(v.LocalSearch, filter)
	controls := f.controls()
	controls.Toolbar(&v, p.timeline, history.ToolbarSource{
		RecordFilter: p.searchPanel.Filter(), Remote: p.repo.Endpoint.Host != "", Index: p.historyIndex,
		LaneSpacing: a.prefs.GraphLaneSpacing, HashLength: preferences.HashLength(a.prefs.HashLength),
	}, field, func() string { return codeSearchRevision(s, p) }, a.short)
	v.Selected, v.Cursor = display.Selected, display.Cursor
	// No native widget or mutable business reference leaves Core.
	v.Reading = historyview.Reading{Rows: p.timeline.ReadingRowsToken(p.commandInstance), Version: p.historyReadingVersion, ColumnsVersion: a.tabLayouts[p.Kind()].Revision(), GraphVersion: p.historyGraphReadingVersion, ConditionVersion: p.historyConditionReadingVersion, Position: p.timeline.Position(), Columns: tablecolumns.Of(tablecolumns.Columns(a.tabLayouts[p.Kind()].Primary)), GraphX: p.timeline.GraphX(), ConditionX: p.timeline.ConditionX(), ConditionY: p.timeline.ConditionY(), RevealSerial: p.historyRevealSerial, RevealIndex: p.historyRevealIndex, RevealAlign: uint8(p.historyRevealAlign)}
	controls.SearchCommands(&v, p.timeline, a.historyMenuStatus(p))
	if a.sidebarHidden() && s.current() == p {
		scope, explanation := historyScope(s, c.Locale())
		v.ScopeLabel, v.ScopeTip = scope, f.tr("历史：")+scope+"\n"+explanation
	}
	find := display.Find
	var locate historyLocateState
	if !v.LocalSearch {
		find = p.findInHistoryList(display.ListProjection, findState)
		if v.LocateMode {
			locate = p.historyLocate()
		}
	}
	count := controls.Navigation(&v, p.timeline, history.NavigationStatus{
		Find: find, Query: findState, Locate: locate.LocateView, Reveal: p.historyFindReveal,
		Indexed: p.historyIndex != nil, Busy: p.primaryJob.Busy,
	}, field, func(id string) (int, bool) { return historyProjection(p).Index().Lookup(id) })
	controls.Loading(&v, p.timeline, history.LoadStatus{Busy: p.primaryJob.Busy, Error: p.primaryJob.Err, Filter: filter},
		func() bool { return p.comparison().Explicit() }, func(message string) string { return tasks.ErrorLabel(message, f.tr) }, func() string { return jobErrorFor(c, p.primaryReadSlot()) })
	palette := a.historyLaneColors(c)
	a.historyDetails(&f, &v, controls)
	controls.SearchBar(p.timeline, &v, locate.LocateView, count, filter, func() history.MenuInput {
		job := a.cancelArguments(p.jobRefs(f.owner)[pageHistorySlot])
		return history.MenuInput{Job: job.Job, Generation: job.Generation, Repository: job.Repository, Page: job.Page}
	})
	if history.ShowProgress(&v, p.filterProgress, p.primaryJob.Busy, locate.Progress) {
		c.After(120 * time.Millisecond)
	}
	comparisonHistoryControls(&f, &v, display.ListProjection)
	comparing := history.DisplayTable(&v, display, find, f.tr)
	now := time.Now()
	rowKey := history.RowKey(p.timeline, history.RowVersion{
		Rows: v.Reading.Rows, Repository: s.repo.Location(), Page: p.repo.Location(), Head: s.repo.Head,
		References: s.referenceLookup().Token(), Branch: s.repo.Branch, HashLength: a.prefs.HashLength, Palette: a.colors.Key(),
		Dark: c.Theme().Dark, Locale: c.Locale(), Now: now,
	})
	source := history.RowSource{Owner: history.RowOwner{Epoch: f.epoch, Instance: f.instance, Comparison: comparing}, Key: rowKey, Cursor: v.Cursor, Generation: p.primaryJob.Seq, Busy: p.primaryJob.Busy, References: len(s.refs)}
	model, rows, hidden := a.historyRows.Frame(source, p.timeline, p.historyProjection, func() (historyview.Snapshot, *historyrow.Document) {
		doc := p.historyMatchers.Rows(p.timeline, display.Layout, comparing, func() *graph.CommitIndex { return historyProjection(p).Index() })
		groups := visibleCommitBadges(s, doc)
		badges := make(map[string][]historyview.Badge, len(groups))
		for id, refs := range groups {
			badges[id] = history.BadgeValues(refs, f.tr, func(kind string) historyview.Badge {
				background, color := a.colors.Badge(kind, c.Theme().Dark)
				return historyview.Badge{Background: background, Color: color}
			})
		}
		var sides []string
		if display.Fixed && v.ComparisonOpen && p.comparison().Observe().Status == "ready" {
			sides = history.SideLabels(doc, p.compare.Timeline().Sides(), f.tr)
		}
		style := historyview.CommitStyle{Sides: sides, Projection: projection, Head: s.repo.Head, Short: preferences.HashLength(a.prefs.HashLength), Palette: palette, Text: english.History(c.Locale()), Now: now, Shared: display.Shared}
		return historyview.NewCommitRows(doc, style, badges), &doc
	})
	f.rows = rows
	controls.Folding(&v, hidden)
	background, highlight := a.colors.Match(c.Theme().Dark)
	paint := a.paint(c)
	style := historyview.Style{Avatars: a.avatarProjection(c, p), GraphFocus: paint.Icon("branch"), GraphFocusText: c.Theme().AccentText, GraphFocusBackground: c.Theme().Accent, HighlightBackground: background, GraphBackground: c.Theme().Background, Highlight: highlight, InputDecorated: paint.Decorated("input.border"), InputBorder: paint.Widget("input.border"), MenuDecorated: paint.Decorated("action.border"), MenuBorder: paint.Widget("action.border")}
	style.Font, style.FontSize = typeface.Of(a.prefs.Typefaces, "history", "", 0)
	icons := make([]historyview.Icon, 0, len(appIcons))
	for name, image := range appIcons {
		icons = append(icons, historyview.Icon{Name: name, Image: image, Color: paint.Icon(name)})
	}
	labels := history.Labels(f.tr)
	if !comparing {
		if doc, hint, ok := p.historyMatchers.Decorate(p.timeline, locate.LocateView, v.LocateMode, p.enrich.state, p.historyIndex, f.rows, f.tr); ok {
			if hint != "" {
				v.LocateHint = hint
			}
			model = model.WithSearchDocument(doc)
			find = historyFindCache{}
		}
	}
	f.model = model.Reframe(v, style, icons, labels).WithFind(find.Matcher())
	return f
}

type historyMenuInput = history.MenuInput

// Bind commands to the live frame only while projecting controls. The
// history module sees values and never stores a frame or its registrations.
func (f *historyFrame) controls() history.Controls {
	return history.Controls{Text: f.tr, Register: f.registerHistoryItem, EditBlocked: f.editBlocked}
}
func (f *historyFrame) registerHistoryItem(label, id string, args history.MenuInput, disabled, checked bool) navigationview.MenuItem {
	if args.Repository == "" {
		args.Repository = f.ownerKey
	}
	if args.Page == "" {
		if definition, ok := findCommand(id); ok {
			_, declared := feature.AddressFields(definition.Parameters)
			if definition.page || declared {
				args.Page = f.page.ID()
			}
		}
	}
	if f.plan.menuPage().Needs(id, args.Page, args.Kind, args.Panel) {
		args.Page = f.plan.page.ID()
	}
	return recordMenuItem(f.plan, label, id, args, disabled, checked)
}
func (a *App) historyMenuStatus(p *page) history.MenuStatus {
	return history.MenuStatus{HasHistory: hasHistory(p), Empty: p.timeline.Len() == 0, Selected: p.selectedProjection().HasSelectedCommit(), Busy: p.primaryJob.Busy, Exporting: a.exports.Slot().Busy}
}
