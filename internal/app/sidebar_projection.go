package app

// Native mount. Build a detached sidebar frame for the current repository.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/sidebar"
	"xggit/internal/navigationview"
	"xggit/internal/typeface"

	"github.com/egoist/mygo/ui"
)

type sidebarFrame struct {
	model               navigationview.Snapshot
	owner               *session
	page                *page
	epoch, pageInstance uint64
	run, scene, token   string
	sidebarRows         sidebar.RowList
}

func (a *App) sidebarScene(owner *session) string {
	p := owner.current()
	if p == nil {
		return ""
	}
	return a.pageMountScene("sidebar", owner, p)
}

func (a *App) sidebarProjection(c *ui.Context, owner *session) sidebarFrame {
	snapshot := a.cachedSidebarRows(owner, nil)
	rows := snapshot.List()
	f := sidebarFrame{owner: owner, page: owner.current(), epoch: owner.commandEpoch, run: a.commandRun(), scene: a.sidebarScene(owner), token: snapshot.Token(a.sidebarBinding(owner, owner.current())), sidebarRows: rows}
	if f.page != nil {
		f.pageInstance = f.page.commandInstance
	}
	scope, explanation := historyScope(owner, c.Locale())
	key := pageFocusKey(f.page, "sidebar")
	v := navigationview.Sidebar{NoRowHover: a.prefs.NoListHover("sidebar"), Scene: f.scene, Token: f.token,
		FilterKey: key, FilterLifetime: a.textLifetime(key)}
	v.Font, v.FontSize = typeface.Of(a.prefs.Typefaces, "sidebar", "", 0)
	for _, j := range []*cmdexec.Slot{owner.worktreeReadSlot(), owner.moduleReadSlot(), f.page.referenceReadSlot()} {
		if j.Err != "" {
			v.Errors = append(v.Errors, jobErrorFor(c, j))
		}
	}
	page := f.page
	f.model = a.navigationSidebarRows.Model(snapshot, v, sidebar.Appearance{
		Owner: owner.repo, Page: f.page.repo, State: f.page.sidebar, Reading: f.page.sideReading,
		Locale: c.Locale(), Scope: scope, Explanation: explanation, Dynamic: f.page.dynamicReferences(),
		Stars: a.prefs.Stars[owner.repo.Identity()],
	}, sidebar.Decoration{Text: english.Text([]string{c.Locale()}), Includes: func(name string) bool { return page.timeline.Includes(name) },
		Excludes: func(name string) bool { return page.timeline.Excludes(name) },
	}, func(v navigationview.Sidebar) navigationview.Snapshot {
		return a.navigationModel(c, navigationview.Values{Sidebar: v})
	})
	return f
}
