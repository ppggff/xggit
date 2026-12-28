package app

// Cross-feature coordination. Bind file list commands to page state, directory reads, column
// layout and keyboard focus.

import (
	"context"
	"errors"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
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
		return files.Page{Refused: h.refused()}
	}
	v := h.a.filesPage(p)
	v.State, v.Refused = p.listedFiles(), h.refused()
	v.Unavailable = h.owner == nil || h.owner.unavailable.Present()
	return v
}

// filesPage describes the list of a page for the feature.
func (a *App) filesPage(p *page) files.Page {
	v := files.Page{
		State: p.files, Mode: p.Mode(), Comparison: p.Comparison(), HighlightedPath: p.CurrentPath(), Counting: p.statsJob.Busy, Reads: p.treeJob.Busy,
		Side: p.Side(), Scope: p.Scope(), Selection: p.timeline.Selected().Revision(), Lists: readingPage(p),
		Waiting:   p.loadingSnapshot || p.detailJob.Busy || p.detail.Next().Selected || p.detail.Next().Mode != nil,
		Restoring: p.restoreUnfinished(),
		Window:    a.win != nil || a.uiPost != nil,
	}
	if c := p.treeJob.Command; c != nil && c.Execution != nil {
		v.Request = c.Execution.Result.RequestID
	}
	return v
}

func (h filesHost) refused() error {
	switch p := h.page; {
	case !readingPage(p) && h.named:
		return errors.New("目标页面已关闭或不支持此阅读操作")
	case !readingPage(p):
		return errors.New("当前页面不支持此阅读操作")
	case h.owner.unavailable.Present():
		return errors.New("仓库暂不可用，请重试")
	case p.loadingSnapshot || p.detailJob.Busy || p.detail.Next().Selected || p.detail.Next().Mode != nil || p.restoreUnfinished():
		return errors.New("请等待读取完成")
	}
	return nil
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
	repo, revision := h.page.repo, h.page.Comparison().New
	return files.Entries{
		Location: repo.Location(),
		All:      func(ctx context.Context) ([]gitread.File, error) { return repo.Tree(ctx, revision) },
		Folder: func(ctx context.Context, folder string) ([]gitread.File, error) {
			return repo.TreeDirectory(ctx, revision, folder)
		},
	}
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

// resolveFileFolders opens or closes folders of the page that a command names.
func (a *App) resolveFileFolders(args files.Expansion) (*session, files.Host, feature.Intent[files.Host], error) {
	owner, p, err := a.commandOwnerPage(cmdexec.Address{Repository: args.Repository, Page: args.Page}, readingPage)
	if err != nil {
		return nil, nil, nil, err
	}
	if a.closing {
		return nil, nil, nil, errors.New("应用正在关闭")
	}
	h := availabilityContext{App: a, owner: owner, page: p, args: commandInput{Page: args.Page, Repository: args.Repository}}.filesHost()
	intent, err := files.Expand(h, args)
	return owner, h, intent, err
}
