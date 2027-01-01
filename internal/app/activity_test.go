package app

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/tasks"

	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
	"xggit/internal/selfupdate"
	"xggit/internal/updatecontrol"
	"xggit/internal/updateexec"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestActivityPanelTakesThePlaceOfTheCommandPanel(t *testing.T) {
	a, _, _ := operationFixture(t)
	openTestPanel(t, a, "commands.open", formExample{Target: "layout.panel"})
	if r := a.ExecuteUICommand(a.pageCommandRequest("activity.panel", `{"visible":true}`)); r.Status != "completed" || !a.activity.State.Open() || a.commandPanel.Open() {
		t.Fatal(r, a.commandPanel.Open())
	}
}

func TestActivitySettingsAndPanelRestoreWithoutReplay(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.loadWorkspace()
	defer a.resume.store.Close()
	for _, bad := range []string{`{}`, `{"enabled":null}`, `{"enabled":"false"}`} {
		if r := a.ExecuteUICommand(a.pageCommandRequest("activity.configure", bad)); r.Status != "rejected" {
			t.Fatal(r)
		}
	}
	for _, cmd := range []UICommandRequest{commandRequest("activity.configure", `{"enabled":false}`), commandRequest("activity.panel", `{"visible":true}`)} {
		if r := a.ExecuteUICommand(cmd); r.Status != "completed" {
			t.Fatal(r)
		}
	}
	installSettingsViewFixture(a)
	enabled := true
	editForm(a, func(f *preferences.Form) { f.ActivityMotion = &enabled })
	v := a.UIState()
	if !v.Activity.Open || v.Activity.AnimationEnabled {
		t.Fatal("persisted preference followed the unsubmitted form")
	}
	*v.Drafts.Settings.ActivityMotion = false
	if !*settingsForm(a).ActivityMotion {
		t.Fatal("query aliases settings draft")
	}
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if !saved.Panels.Activity || !*saved.Panels.SettingsDraft.ActivityMotion {
		t.Fatal("missing panel/draft state")
	}
	b := &App{}
	b.load()
	b.resume = &workspaceRuntime{panels: &saved.Panels}
	b.restorePanels()
	if b.activity.State.Session() != 0 || a.activity.State.Session() == 0 || !b.UIState().Activity.Open || b.UIState().Activity.AnimationEnabled {
		t.Fatal("activity restore retained authority or changed settings")
	}
	if !b.activity.State.Open() || !b.prefs.ActivityMotionDisabled || !*settingsForm(b).ActivityMotion || b.commands.Len() != 0 || b.activityUI.Metrics().HasClock || b.updates.Task().Busy {
		t.Fatal("restore replayed an action or applied a draft")
	}
	if !b.prefs.Values().With(preferences.Form{}).ActivityMotionDisabled {
		t.Fatal("old draft overwrites new preference")
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("settings.apply", `{}`)); r.Status != "completed" || a.prefs.ActivityMotionDisabled {
		t.Fatal(r)
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("activity.panel", `{"visible":false}`)); r.Status != "completed" || a.activity.State.Open() {
		t.Fatal(r)
	}
	// A failed atomic save leaves the effective preference alone.
	t.Setenv("XGGIT_STATE_DIR", t.TempDir()+"/not-a-directory")
	if err = os.WriteFile(prefPathDir(), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("activity.configure", `{"enabled":false}`)); r.Status != "failed" || a.prefs.ActivityMotionDisabled {
		t.Fatal(r)
	}
}

// Kept local so tests never write to the user's settings path.
func prefPathDir() string { return strings.TrimSuffix(prefPath(), "/settings.json") }

func TestActivityUsesRuntimeJobsAndManualUpdateOnly(t *testing.T) {
	a, s, p := operationFixture(t)
	logTask(a).Busy = true
	logFollow(a).Busy = true
	if v := a.activity.Summary(a.activityHost()); v.Mode != "idle" || len(v.Jobs) != 0 {
		t.Fatal(v)
	}
	p.fileJob.Busy = true
	p.fileJob.Seq = 4
	s.moduleJob.Busy = true
	q := newPage(s.repo, "Other page", "blame")
	s.pages.Append(q)
	q.primaryJob.Busy = true
	seedUpdateOffer(t, a, updateexec.Summary{Version: "99.1.0"})
	v := a.UIState()
	if v.Activity.Mode != "tasks" || !v.Activity.UpdateAvailable || len(v.Activity.Jobs) != 3 {
		t.Fatal(v.Activity)
	}
	for i := 0; i < 4; i++ {
		if a.UIState().Token != v.Token {
			t.Fatal("query advances animation")
		}
	}
	if done, _ := updateControl(a).Progress(); a.updates.Task().Busy || a.updates.State.Installing() || done != 0 {
		t.Fatal("query starts download")
	}
	a.updates.Task().Busy = true
	if next := a.activity.Summary(a.activityHost()); next.Mode != "tasks" || len(next.Jobs) != len(v.Activity.Jobs) {
		t.Fatal("update row duplicated as a generic task", next)
	}
	a.updates.Task().Busy = false
	setUpdateTransaction(a, selfupdate.Transaction{Phase: "installed", Version: buildinfo.Version})
	if a.updates.Offers() {
		t.Fatal("current version marked as available")
	}
}

func TestActivityDirectCancelTargetsBackgroundPageAndRejectsStale(t *testing.T) {
	a, s, p := operationFixture(t)
	q := newPage(s.repo, "Other", "history")
	s.pages.Append(q)
	s.pages.SelectAt(1)
	p.fileJob = cmdexec.Slot{Busy: true, Seq: 4}
	q.fileJob = cmdexec.Slot{Busy: true, Seq: 9}
	showActivity(a, true)
	jobs := a.activityJobs()
	if len(jobs) != 2 || jobs[0].Cancel == nil || jobs[1].Cancel == nil {
		t.Fatal(jobs)
	}
	var args jobCancelInput
	if err := json.Unmarshal(jobs[0].Cancel.Arguments, &args); err != nil || args.Page != p.ID() || args.Generation != "4" {
		t.Fatal("background cancel lacks exact owner", args, err)
	}
	for _, j := range a.UIState().Jobs {
		if j.Name == "file" && j.Owner == p.ID() && !reflect.DeepEqual(j.Cancel, offered(jobs[0].Cancel)) {
			t.Fatal("activity and public job cancellation diverged")
		}
	}
	// Render a captured row so the current page can change independently.
	tt := ui.NewTester(func(c *ui.Context) { a.activityPanel(c, jobs[:1]) }, 420, 360)
	if err := tt.Click("取消 · 读取文件"); err != nil {
		t.Fatal(err)
	}
	last, _ := a.UICommandResult(a.commands.LatestID())
	if p.fileJob.Busy || !q.fileJob.Busy || !a.activity.State.Open() || s.current() != q || last.CommandID != "task.cancel" || last.Status != "completed" || feature.TaskFact.In(last.Receipts[0].Effects[0].After).Owner != p.ID() {
		t.Fatal("row canceled foreground instead of captured background task", last)
	}
	p.fileJob = cmdexec.Slot{Busy: true, Seq: 5}
	count := a.commands.Len()
	a.cancelTaskFromUI(offered(jobs[0].Cancel))
	if a.commands.Len() != count || a.error != "任务已变化，请重新查询" || !p.fileJob.Busy || !q.fileJob.Busy {
		t.Fatal("stale row canceled replacement", a.error)
	}
	// Queries return detached DTOs and don't operate on the tasks.
	next := a.activityJobs()
	next[0].Cancel.Arguments[0] = ' '
	var valid jobCancelInput
	if err := json.Unmarshal(a.activityJobs()[0].Cancel.Arguments, &valid); err != nil || valid.Generation != "5" {
		t.Fatal("query aliases model", err)
	}
}

func TestRepositoryReadCancelBannerAndActivityRestore(t *testing.T) {
	for _, surface := range []string{"banner", "activity"} {
		t.Run(surface, func(t *testing.T) {
			a, _, p := operationFixture(t)
			a.loadWorkspace()
			defer a.resume.store.Close()
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted"))
			p.installPageState(p.WithPath("README.md"))
			a.openJob = cmdexec.Slot{Busy: true, Seq: 6}
			p.fileJob = cmdexec.Slot{Busy: true, Seq: 7}
			showActivity(a, surface == "activity")
			settings := cmdkernel.Key(a.prefs)
			tt := ui.NewTester(func(c *ui.Context) {
				if surface == "banner" {
					a.shellView(c)
				} else {
					a.activityPanel(c, a.activityJobs())
				}
			}, 420, 360)
			label := "取消"
			if surface == "activity" {
				label = "取消 · 读取仓库"
			}
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			last, _ := a.UICommandResult(a.commands.LatestID())
			if a.openJob.Busy || !p.fileJob.Busy || p.timeline.Draft().Text() != "unsubmitted" || p.CurrentPath() != "README.md" || cmdkernel.Key(a.prefs) != settings || last.CommandID != "task.cancel" || last.Status != "completed" {
				t.Fatal("cancel lost unrelated task, draft or setting", last)
			}
			if surface == "banner" && tt.HasText("正在读取仓库…") || surface == "activity" && tt.HasText(label) {
				t.Fatal("finished job kept a cancel control")
			}
			data, err := a.workspaceSnapshot()
			if err != nil {
				t.Fatal(err)
			}
			var saved workspaceState
			if err = json.Unmarshal(data, &saved); err != nil {
				t.Fatal(err)
			}
			b := &App{prefs: defaults(), resume: &workspaceRuntime{panels: &saved.Panels}}
			b.restorePanels()
			if b.activity.State.Open() != a.activity.State.Open() || len(b.activityJobs()) != 0 || b.commands.Len() != 0 || saved.Sessions[0].Text != "unsubmitted" || saved.Sessions[0].Pages[0].CurrentPath != "README.md" {
				t.Fatal("restoration replayed cancellation or lost reading")
			}
		})
	}
}

func TestDirectReadCancelControlsCompactAndLocalized(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		for _, width := range []int{240, 480} {
			a, _, _ := operationFixture(t)
			a.prefs.Language = locale
			a.openJob = cmdexec.Slot{Busy: true, Seq: 2}
			for _, surface := range []string{"banner", "activity"} {
				tt := ui.NewTester(func(c *ui.Context) {
					if surface == "banner" {
						a.shellView(c)
					} else {
						a.activityPanel(c, a.activityJobs())
					}
				}, width, 360)
				tt.SetLocale(locale)
				settleKeyboard(tt)
				label := a.tr("取消")
				if surface == "activity" {
					label = a.tr("取消") + " · " + a.tr("读取仓库")
				}
				r, ok := tt.Find(label)
				if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(width) || r.Y+r.H > 360 {
					t.Fatal("cancel control clipped", locale, width, surface, r)
				}
				if surface == "banner" {
					bell, found := tt.Find(a.tr("通知记录"))
					if !found || r.X+r.W > bell.X || r.Y < bell.Y || r.Y+r.H > bell.Y+bell.H {
						t.Fatal("progress control must be left of the bell on the same row", locale, width, r, bell)
					}
				} else if math.Abs(float64(r.W-26)) > .01 || math.Abs(float64(r.H-24)) > .01 {
					t.Fatal("activity cancel size changed", locale, width, r)
				}
			}
		}
	}
}

func TestRepositoryReadCancelDuringStartupKeepsPendingReading(t *testing.T) {
	a, _, p := operationFixture(t)
	a.loadWorkspace()
	defer a.resume.store.Close()
	p.State, p.timeline = p.WithPath("README.md"), p.timeline.WithDraft(p.timeline.Draft().WithText("pending draft"))
	a.captureSessions()
	first := a.prefs.OpenSessions[0]
	second := first
	second.Path = "/other-pending-repo"
	a.sessions = workspacenav.Tabs[*session]{}
	a.startup = a.startup.WithSessions([]savedSession{first, second})
	a.startup = a.startup.WithPending(first.Path, second.Path)
	a.openQueue = []string{second.Path}
	a.prefs.ActiveRepo = first.Path
	a.openJob = cmdexec.Slot{Busy: true, Seq: 3}
	tt := ui.NewTester(a.shellView, 420, 260)
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if a.openJob.Busy || len(a.openQueue) != 0 || !reflect.DeepEqual(saved.Sessions, a.startup.Sessions()) || saved.ActiveRepo != first.Path {
		t.Fatal("startup cancellation lost unread saved pages or continued queue")
	}
}

func TestActivityPaintOnlyAnimationAndReducedMotion(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.refreshTheme()
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) { builds++; c.SetTheme(a.colors.Theme()); a.titleBarView(c, 1000) }, 1000, 300)
	tt.SetTitleBar(ui.TitleBar{Left: 69, Height: 32})
	settleKeyboard(tt)
	phase := a.activityUI.Metrics().Phase
	count := builds
	tt.Advance(400 * time.Millisecond)
	if a.activityUI.Metrics().Phase != phase || builds != count {
		t.Fatal("settled idle title bar scheduled work")
	}
	a.updates.Task().Busy = true
	tt.Frame()
	before := a.UIState().Token
	count = builds
	phase = a.activityUI.Metrics().Phase
	tt.Advance(400 * time.Millisecond)
	if a.activityUI.Metrics().Phase <= phase || builds != count || a.UIState().Token != before {
		t.Fatal("animation rebuilt UI or changed semantic state", builds, count, a.activityUI.Metrics().Phase, phase)
	}
	a.updates.Task().Busy = false
	tt.Frame()
	for range 20 {
		tt.Advance(80 * time.Millisecond)
	}
	phase = a.activityUI.Metrics().Phase
	tt.Advance(400 * time.Millisecond)
	if a.activityUI.Metrics().Phase != phase {
		t.Fatal("activity motion did not settle")
	}
	a.updates.Task().Busy = true
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settleKeyboard(tt)
	phase = a.activityUI.Metrics().Phase
	tt.Advance(400 * time.Millisecond)
	if a.activityUI.Metrics().Phase != phase {
		t.Fatal("reduced motion still animates")
	}
	tt.SetPreferences(ui.Preferences{})
	a.prefs.ActivityMotionDisabled = true
	tt.Frame()
	phase = a.activityUI.Metrics().Phase
	tt.Advance(time.Second)
	if a.activityUI.Metrics().Phase != phase {
		t.Fatal("saved motion setting ignored")
	}
}

func TestActivityRecentsUseStableCommandsAndSourceIsolation(t *testing.T) {
	a, s, p := operationFixture(t)
	s.refs = []gitread.Ref{{Name: "refs/heads/main", Kind: "branch"}}
	a.prefs.NavigatorRecent = navigator.Records([]navVisit{
		{Common: s.repo.Identity(), Worktree: s.repo.Path, Kind: "branch", Target: "refs/heads/main", Label: "main"},
		{Common: s.repo.Identity(), Worktree: s.repo.Path, Kind: "commit", Target: "refs/heads/main", Label: "commit"},
		{Common: s.repo.Identity(), Worktree: s.repo.Path, SourceID: "other-source", Kind: "commit", Target: strings.Repeat("a", 40)},
		{Common: "other", Worktree: s.repo.Path, Kind: "commit", Target: "other"},
	})
	recent := a.activityRecents()
	if len(recent) != 3 || recent[0].ID == recent[1].ID || recent[0].Command != "history.locate" || recent[2].Disabled == "" {
		t.Fatal(recent)
	}
	p.installPageState(p.WithKind("revision"))
	p.timeline = p.timeline.WithQuery(gitread.Query{Tips: []string{strings.Repeat("a", 40)}, Kind: "提交"})
	// A reused empty result is loaded, rather than an unstarted placeholder.
	p.primaryJob.Completed = true
	rememberRecentPage(t, a, p)
	items := a.activityRecents()
	if items[0].Command != "navigation.recent.open" || items[0].Disabled != "" {
		t.Fatal(items)
	}
	// UI click uses the same validated recent command and existing page, no Git.
	a.uiPost = func(fn func()) { fn() }
	tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 1000) }, 1000, 600)
	if err := tt.Click("活动与最近浏览"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(items[0].Title); err != nil {
		t.Fatal(err)
	}
	if a.activity.State.Open() || s.current() != p || s.pages.Len() != 1 {
		t.Fatal("recent activation did not reuse page")
	}
}

func TestActivityCompactGeometryAndPopover(t *testing.T) {
	for _, width := range []int{480, 640, 757, 1100} {
		for _, hidden := range []bool{false, true} {
			for _, locale := range []string{"zh-Hans", "en"} {
				a := navFixture()
				a.refreshTheme()
				a.prefs.SidebarHidden = hidden
				tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.titleBarView(c, float32(width)) }, width, 360)
				tt.SetLocale(locale)
				tt.SetTitleBar(ui.TitleBar{Left: 69, Right: 0, Height: 32})
				settleKeyboard(tt)
				if hidden {
					name := "显示侧栏"
					if locale == "en" {
						name = "Show sidebar"
					}
					if _, ok := tt.Find(name); !ok {
						t.Fatal("hidden sidebar cannot be reopened", width, locale)
					}
				}
				label := "活动与最近浏览"
				close := "关闭活动面板"
				if locale == "en" {
					label = "Activity and recents"
					close = "Close activity"
				}
				r, ok := tt.Find(label)
				if !ok || r.X < 83 || r.X+r.W > float32(width) || r.H > 32 {
					t.Fatal(width, hidden, locale, r)
				}
				name, named := tt.Find("xggit")
				if !named {
					t.Fatal("adaptive name visibility", width, hidden, name, r)
				}
				if named {
					if name.W < 24 || name.H > 24 || name.X < r.X || name.X+name.W > r.X+r.W {
						t.Fatal("name clipped", name, r)
					}
					if math.Abs(float64(name.X-r.X-4)) > .5 || a.activityUI.Metrics().Canvas.X != r.X || a.activityUI.Metrics().Canvas.W != r.W {
						t.Fatal("name inset or full particle field changed", name, r, a.activityUI.Metrics().Canvas)
					}
					if err := tt.Click("xggit"); err != nil {
						t.Fatal(err)
					}
					if !a.activity.State.Open() {
						t.Fatal("name no longer shares hotspot")
					}
				} else {
					if err := tt.Click(label); err != nil {
						t.Fatal(err)
					}
				}
				r, ok = tt.Find(close)
				if !ok || r.X < 0 || r.X+r.W > float32(width) || r.Y+r.H > 360 {
					t.Fatal("popover outside window", width, r)
				}
				if err := tt.Click(close); err != nil {
					t.Fatal(err)
				}
				if a.activity.State.Open() {
					t.Fatal("panel did not close")
				}
			}
		}
	}
}

func TestActivityUpdateBadgeLeavesTitleBarGeometryAndParticlesInPlace(t *testing.T) {
	for _, width := range []int{360, 480, 1100} {
		a := navFixture()
		a.refreshTheme()
		tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.titleBarView(c, float32(width)) }, width, 240)
		tt.SetTitleBar(ui.TitleBar{Left: 69, Height: 32})
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		settleKeyboard(tt)
		label := "活动与最近浏览"
		button, shown := tt.Find(label)
		if !shown {
			t.Fatal("activity button missing", width)
		}
		name, named := tt.Find("xggit")
		toggle, hasToggle := tt.Find("收起侧栏")
		before := a.activityUI.Metrics()
		base := tt.Image()
		checkGeometry := func() {
			t.Helper()
			gotButton, gotShown := tt.Find(label)
			gotName, gotNamed := tt.Find("xggit")
			gotToggle, gotHasToggle := tt.Find("收起侧栏")
			if !gotShown || gotButton != button || gotName != name || gotNamed != named ||
				gotToggle != toggle || gotHasToggle != hasToggle || a.activityUI.Metrics() != before {
				t.Fatal("update state moved the title bar geometry", width, before, a.activityUI.Metrics())
			}
		}

		seedUpdateOffer(t, a, updateexec.Summary{Version: "9.1.0"})
		tt.Frame()
		checkGeometry()
		available := tt.Image()
		if bytes.Equal(base.Pix, available.Pix) {
			t.Fatal("available update did not draw", width)
		}

		setUpdateTransaction(a, selfupdate.Transaction{Phase: "installed", Version: "9.1.0"})
		tt.Frame()
		checkGeometry()
		restart := tt.Image()
		if width == 1100 && bytes.Equal(available.Pix, restart.Pix) {
			t.Fatal("ready-to-restart did not change the badge glyph")
		}
		for y := range base.Bounds().Dy() {
			for x := range base.Bounds().Dx() {
				if float32(x) >= button.X && float32(x) < button.X+button.W &&
					float32(y) >= button.Y && float32(y) < button.Y+button.H {
					continue
				}
				if base.RGBAAt(x, y) != available.RGBAAt(x, y) || base.RGBAAt(x, y) != restart.RGBAAt(x, y) {
					t.Fatal("update badge or particles painted outside their original button", width, x, y)
				}
			}
		}

		*updateControl(a) = updatecontrol.Controller{}
		setUpdateTransaction(a, selfupdate.Transaction{})
		tt.Frame()
		checkGeometry()
		if !bytes.Equal(base.Pix, tt.Image().Pix) {
			t.Fatal("the update badge remained after the offer cleared", width)
		}
	}
}

func TestActivityPanelHasSemanticIconsAndRecentDetails(t *testing.T) {
	a, s, p := operationFixture(t)
	p.installPageState(p.WithKind("blame"))
	{
		nextQuery := p.timeline.Query()
		nextQuery.Path = "src/file.go"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Tips = []string{strings.Repeat("a", 40)}
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.installPageState(p.WithRevision(p.timeline.Query().Tips[0]))
	rememberRecentPage(t, a, p)
	p.fileJob.Busy = true
	v := a.activity.Summary(a.activityHost())
	if len(v.Jobs) != 1 || appIcons[v.Jobs[0].Icon] == nil {
		t.Fatal(v.Jobs)
	}
	if len(v.Recent) != 1 || v.Recent[0].PageKind != "blame" || v.Recent[0].Icon != "blame" || !strings.Contains(v.Recent[0].Summary, a.short(p.timeline.Query().Tips[0])) {
		t.Fatal(v.Recent)
	}
	s.workJob.Busy = true
	showActivity(a, true)
	tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 900) }, 900, 500)
	settleKeyboard(tt)
	for _, label := range []string{"应用更新", "任务图标 · 读取文件", "浏览类型图标 · blame"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatal("missing panel icon", label)
		}
	}
	for _, kind := range []string{"blame", "compare", "tag", "search", "working"} {
		if icon := navigator.RecentIcon("page", pagekind.Kind(kind)); appIcons[icon] == nil || icon == "worktree" {
			t.Fatal(kind, icon)
		}
	}
}

func TestActivityRecentSnapshotDetachedAndBounded(t *testing.T) {
	a, s, _ := operationFixture(t)
	for i := 0; i < 30; i++ {
		a.prefs.NavigatorRecent = navigator.Records(append(a.prefs.NavigatorRecent.Save(), navVisit{Common: s.repo.Identity(), Worktree: s.repo.Path, Kind: "commit", Target: strings.Repeat("a", 40), Label: "A"}))
	}
	v := a.UIState()
	if len(v.Activity.Recent) != 8 {
		t.Fatal(len(v.Activity.Recent))
	}
	v.Activity.Recent[0].Title = "changed"
	if reflect.DeepEqual(v.Activity.Recent, a.activity.Summary(a.activityHost()).Recent) {
		t.Fatal("snapshot mutation affected runtime")
	}
}

type jobCancelInput = tasks.Input
