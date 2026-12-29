package app

// Cross-feature coordination. Bind file list commands to page state, directory reads, column
// layout and keyboard focus.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/files"
	"xggit/internal/gitread"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

// filesHost serves the commands of a file list. It is bound to the page that a
// command names.
type filesHost struct {
	pageHost
	named bool // by the command, instead of the page in front
}

func (t availabilityContext) filesHost() *filesHost {
	return &filesHost{t.pageHost(), t.args.Page != ""}
}

func (h filesHost) Place() (string, cmdkernel.Guard) {
	if h.owner == nil || h.page == nil {
		return "", cmdkernel.Guard{}
	}
	return h.page.repo.Location(), h.a.liveHistoryGuard(h.owner, h.page)
}

func (h filesHost) Page() files.Page {
	p := h.page
	if p == nil {
		return files.Page{Refused: files.Page{}.Denial(h.named)}
	}
	v := h.a.filesPage(p)
	v.State = p.listedFiles()
	v.Unavailable = h.owner == nil || h.owner.unavailable.Present()
	v.Refused = v.Denial(h.named)
	return v
}

// filesPage describes the list of a page for the feature.
func (a *App) filesPage(p *page) files.Page {
	v := files.Page{
		State: p.files, Mode: p.Mode(), Comparison: p.Comparison(), HighlightedPath: p.CurrentPath(), Counting: p.statsJob.Busy, Reads: p.treeJob.Busy,
		Side: p.Side(), Scope: p.Scope(), Selection: p.timeline.Selected().Revision(), Lists: readingPage(p),
		Restoring: p.restoreUnfinished(),
		Window:    a.win != nil || a.uiPost != nil,
	}
	next := p.detail.Next()
	pending := files.DetailWork{Loading: p.loadingSnapshot, Detail: p.detailJob.Busy, Selection: next.Selected, Mode: next.Mode != nil}
	if c := p.treeJob.Command; c != nil && c.Execution != nil {
		v.Request = c.Execution.Result.RequestID
	}
	return v.WithPending(pending)
}

func (h filesHost) Token() string { return fileTreeToken(h.page) }

func fileTreeToken(p *page) string {
	p.commandIdentity()
	return p.files.Token(p.commandInstance)
}

func (h *filesHost) List() files.ListHost { return h }

func (h filesHost) Binding() (*gitread.Binding, error) {
	return h.a.bindingForTask(h.a.executionForLocation(h.page.repo.Location()))
}

func (h filesHost) Entries() files.Entries {
	return files.EntriesAt(h.page.repo, h.page.Comparison().New)
}

func (h filesHost) Slot() *cmdexec.Slot { return &h.page.treeJob }

func (h filesHost) InstallFileList(v files.State) {
	h.page.files = v
	rememberDetail(h.page)
}

func (h filesHost) SetFolderRead(v files.Reading) { h.page.files = h.page.files.WithReading(v) }

func (h filesHost) ReleaseFileFocus() { h.a.cancelKeyboardTransfer() }

func (h filesHost) Columns() tablecolumns.Columns {
	return tablecolumns.Columns(h.a.tabLayouts[h.page.Kind()].Files)
}

func (h filesHost) SetColumns(v tablecolumns.Columns) {
	layout := h.a.tabLayouts[h.page.Kind()]
	layout.Files = ui.TableLayout(v)
	h.a.setTabLayout(h.page.Kind(), layout)
}

func (a *App) fileFolderOwner(addr cmdexec.Address) (*session, files.Host, error) {
	owner, p, err := a.commandOwnerPage(addr, readingPage)
	if err != nil {
		return nil, nil, err
	}
	return owner, availabilityContext{App: a, owner: owner, page: p, args: commandInput{Page: addr.Page, Repository: addr.Repository}}.filesHost(), nil
}
