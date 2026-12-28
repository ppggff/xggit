package app

// Cross-feature coordination. Bind shared table layouts and their saved changes to a guarded
// page command.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

// pageHost serves the features that change how one page is read. It is bound to
// the page that a command names.
type pageHost struct {
	featureHost
	owner *session
	page  *page
}

func (t availabilityContext) pageHost() pageHost {
	return pageHost{featureHost: featureHost{t.App}, owner: t.owner, page: t.page}
}

func (h pageHost) Place() (string, cmdkernel.Guard) {
	if h.owner == nil || h.page == nil {
		return "", cmdkernel.Guard{}
	}
	return h.page.repo.Location(), h.a.liveOpenPageGuard(h.owner, h.page)
}

func (h pageHost) Columns() tablecolumns.Columns {
	return tablecolumns.Columns(h.a.tabLayouts[h.page.Kind()].Primary)
}

func (h pageHost) SetColumns(v tablecolumns.Columns) {
	layout := h.a.tabLayouts[h.page.Kind()]
	layout.Primary = ui.TableLayout(v)
	h.a.setTabLayout(h.page.Kind(), layout)
}

func (h pageHost) SaveColumns(e *cmdexec.Execution) (bool, error) { return h.a.saveColumns(e) }

func (h pageHost) Commit(e *cmdexec.Execution, effects []cmdkernel.Effect, apply func()) error {
	_, guard := h.Place()
	err := e.Kernel.Commit(guard, effects, func() cmdkernel.StateToken {
		apply()
		return h.a.uiStateToken()
	})
	if err != nil {
		e.Fail("publication_failed", err.Error())
	}
	return err
}
