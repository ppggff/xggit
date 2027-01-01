package files

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
	"xggit/internal/tablecolumns"
)

const Available feature.AvailabilityID = "files"

// Target is the part every request about the list shares. The application has
// used Repository and Page to find the page.
type Target struct {
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

type FilterRequest struct {
	Target
	Query *string `json:"query,omitempty"`
}

type ScopeRequest struct {
	Scope string `json:"scope,omitempty"`
	Target
	Query *string `json:"query,omitempty"`
}

type SortRequest struct {
	Sort         string `json:"sort,omitempty"`
	FoldersFirst *bool  `json:"foldersFirst,omitempty"`
	Target
}

type LayoutRequest struct {
	Mode string `json:"mode,omitempty"`
	Target
}

func parameters(own ...feature.Parameter) []feature.Parameter {
	return append(own,
		feature.Parameter{Name: "repository", Title: "仓库 ID", Type: "string"},
		feature.Parameter{Name: "page", Title: "页面 ID", Type: "string"},
		feature.Parameter{Name: "projectionToken", Title: "目录视图版本", Type: "string"})
}

// Feature is the list of files. The application chooses between it and the
// sidebar for tree.expand, which Expand prepares.
func Feature() feature.Feature[Host] {
	return feature.Feature[Host]{
		Name: "files",
		Rules: []feature.Rule[Host]{{ID: Available, Unavailable: func(h Host, q feature.Question) string {
			p := h.Page()
			if !p.Lists {
				return errNoList.Error()
			}
			if q.Command == "files.scope" && p.State.directory == nil {
				return errNoTree.Error()
			}
			return ""
		}}},
		Parts: []feature.Part{feature.NewPart("AppSavedPage", restoreKept), feature.NewPart("AppPageInputs", RestoreInput)},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "files.filter", Outcomes: feature.Publishes("files.filter.applied"), Title: "过滤文件路径", Action: "filter-files",
				Parameters: parameters(feature.Parameter{Name: "query", Title: "文件路径过滤", Type: "string"}),
				Needs:      feature.NeedsPage, Admission: feature.AdmitResolved, Availability: Available, State: feature.StateFileReading, Result: feature.ResultReading,
			}, filter),
			feature.NewCommand(feature.Definition{
				ID: "files.scope", Outcomes: feature.Publishes("files.filter.applied", "files.view.applied").Reads(), Title: "切换文件路径范围", Action: "search-files",
				Parameters: parameters(
					feature.Parameter{Name: "scope", Title: "文件路径范围", Type: "string", Required: true, Enum: []string{"loaded", "all"}},
					feature.Parameter{Name: "query", Title: "文件路径过滤", Type: "string"}),
				Needs: feature.NeedsPage, Admission: feature.AdmitResolved, Availability: Available, State: feature.StateFileReading, Result: feature.ResultReading, Async: true,
			}, rescope),
			feature.NewCommand(feature.Definition{
				ID: "files.sort", Outcomes: feature.Publishes("files.view.applied"), Title: "设置文件排序", Action: "layout",
				Parameters: parameters(
					feature.Parameter{Name: "sort", Title: "排序方式", Type: "string", Enum: filelist.SortValues()},
					feature.Parameter{Name: "foldersFirst", Title: "文件夹优先", Type: "boolean"}),
				Needs: feature.NeedsPage, Admission: feature.AdmitResolved, Availability: Available, State: feature.StateFileReading, Result: feature.ResultReading,
			}, reorder),
			feature.NewCommand(feature.Definition{
				ID: "files.layout", Outcomes: feature.Publishes("files.view.applied").Reads(), Title: "切换文件列表形态", Action: "layout",
				Parameters: parameters(feature.Parameter{Name: "mode", Title: "文件列表形态", Type: "string", Required: true, Enum: []string{"tree", "list"}}),
				Needs:      feature.NeedsPage, Admission: feature.AdmitResolved, Availability: Available, State: feature.StateFileReading, Result: feature.ResultReading, Async: true,
			}, reshape),
			feature.NewCommand(feature.Definition{
				ID: "files.columns", Target: feature.TargetPolicy{Interrupt: feature.WithinPage}, Outcomes: feature.Publishes("files.columns.saved", "reading.presentation.applied"), Title: "设置文件列布局", Action: "layout", Parameters: feature.ColumnParameters("文件"),
				Needs: feature.NeedsPage, Uncovered: true, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailableBase, State: feature.StateTabLayout, Result: feature.ResultReading,
			}, arrangeColumns),
			feature.NewCommand(feature.Definition{
				ID: "tree.retry", Outcomes: feature.Publishes("directory.metadata.loaded", "directory.metadata.failed", "directory.retry.requested").Reads(), Exports: feature.FileExports(), Title: "重试目录", Action: "retry-directory",
				Parameters: []feature.Parameter{
					{From: feature.FromPath, Name: "target", Title: "目录路径（省略则重试全部失败目录）", Type: "string"},
					{Name: "repository", Title: "仓库 ID", Type: "string"}, {Name: "page", Title: "页面 ID", Type: "string"},
					{Name: "projectionToken", Title: "目录视图版本", Type: "string"}},
				Needs: feature.NeedsPage, Admission: feature.AdmitResolved, Availability: Available, State: feature.StateWorkspace, Result: feature.ResultReading, Async: true,
			}, retry),
		},
	}
}

// Columns is the table of the files.
var Columns = tablecolumns.Table{
	IDs:    []string{"name", "status", "stats"},
	Titles: map[string]string{"": "name", "状态": "status", "Status": "status", "行数": "stats", "Lines": "stats"},
}

func arrangeColumns(h Host, r feature.ColumnsRequest) (feature.Intent[Host], error) {
	p := h.Page()
	if p.Unavailable {
		return nil, errors.New("仓库暂不可用，请重试")
	}
	if p.Restoring {
		return nil, errors.New("请等待页面恢复完成")
	}
	if !p.Lists {
		return nil, errors.New("当前页面不支持文件列布局")
	}
	return feature.Arrange(h, feature.Table{Command: "files.columns", Name: "文件", Kind: "files-columns", Columns: Columns}, r)
}

// Defaults fills the form of a command from the page, which may be absent.
func Defaults(command string, p *Page) map[string]string {
	var o filelist.Options
	if p != nil {
		o = p.State.options
	}
	switch command {
	case "files.scope":
		return map[string]string{"query": o.Filter(), "scope": "all"}
	case "files.layout":
		return map[string]string{"mode": o.Summary(false).Layout}
	}
	if p == nil {
		return nil
	}
	if command == "files.filter" {
		return map[string]string{"query": o.Filter()}
	}
	order := o.Order()
	return map[string]string{"sort": order.Sort, "foldersFirst": strconv.FormatBool(order.FoldersFirst)}
}

// listing is one command that chooses what is listed and how.
type listing struct {
	subject
	change filelist.Change
	asked  filelist.View
	apply  func(*listing, *cmdexec.Execution, Page) error
	read   bool // every path first
	choice uint64
}

func prepareListing(h Host, target Target) (*listing, Page, error) {
	p := h.Page()
	if p.Refused != nil {
		return nil, p, p.Refused
	}
	if target.ProjectionToken != "" && target.ProjectionToken != h.Token() {
		return nil, p, errRows
	}
	return &listing{subject: about(h, p)}, p, nil
}

func filter(h Host, r FilterRequest) (feature.Intent[Host], error) {
	v, p, err := prepareListing(h, r.Target)
	if err != nil {
		return nil, err
	}
	query := ""
	if r.Query != nil {
		query = *r.Query
	}
	v.change, v.apply = p.State.options.FilterChange(query, p.State.directory != nil), (*listing).filter
	return v, nil
}

func reorder(h Host, r SortRequest) (feature.Intent[Host], error) {
	v, p, err := prepareListing(h, r.Target)
	if err != nil {
		return nil, err
	}
	if r.Sort == "" && r.FoldersFirst == nil {
		return nil, errors.New("请指定排序方式或文件夹优先")
	}
	order := p.State.options.Order()
	if r.Sort != "" {
		if _, _, ok := fileOrder(r.Sort); !ok {
			return nil, errors.New("未知文件排序方式")
		}
		order.Sort = r.Sort
	}
	if r.FoldersFirst != nil {
		order.FoldersFirst = *r.FoldersFirst
	}
	v.change, v.apply = filelist.OrderChange(order), (*listing).order
	return v, nil
}

func rescope(h Host, r ScopeRequest) (feature.Intent[Host], error) {
	v, p, err := prepareListing(h, r.Target)
	if err != nil {
		return nil, err
	}
	if p.State.directory == nil || !p.Revision() {
		return nil, errNoTree
	}
	change := filelist.ScopeChange(r.Scope == "all")
	if r.Query != nil {
		change = change.WithFilter(*r.Query)
	}
	return v.reading(p, change)
}

func reshape(h Host, r LayoutRequest) (feature.Intent[Host], error) {
	v, p, err := prepareListing(h, r.Target)
	if err != nil {
		return nil, err
	}
	if p.Revision() && p.State.directory == nil {
		return nil, errors.New("请先加载文件树")
	}
	return v.reading(p, filelist.LayoutChange(r.Mode == "list", p.State.directory != nil))
}

// reading decides whether every path has to be read before the change.
func (v *listing) reading(p Page, change filelist.Change) (feature.Intent[Host], error) {
	v.change, v.apply = change, (*listing).list
	v.read = p.State.directory != nil && change.Apply(p.State.options).Whole() && !p.State.directory.whole
	if v.read && !p.Window {
		return nil, errWindow
	}
	return v, nil
}

func (v *listing) Start(h Host) (feature.Start, error) {
	var binding *gitread.Binding
	if v.read {
		var err error
		if binding, err = h.List().Binding(); err != nil {
			return feature.Start{}, err
		}
	}
	asked := v.change.Apply(h.Page().State.options).Summary(v.mode == 1)
	v.binding, v.asked = binding, asked.View
	return feature.Start{Guard: v.guard, Binding: binding, Target: v.target(cmdkernel.Facts{ListFact.Of(&asked)}), Release: func() { v.h, v.binding = nil, nil }}, nil
}

// TaskGuard gives up a read once something else was chosen to be listed.
func (v *listing) TaskGuard(generation uint64) cmdkernel.Guard {
	p, g := v.live()
	if v.h == nil || p.State.reading.Choice != v.choice {
		return cmdkernel.Guard{}
	}
	if g.Owner.PageID != "" {
		g.Requests = []cmdkernel.RequestFence{{Lane: "files-view", Generation: v.choice}, {Lane: "tree-job", Generation: generation}}
	}
	return g
}

func (v *listing) Apply(h Host, e *cmdexec.Execution) error {
	p, live := v.live()
	if !v.guard.Matches(live) {
		return fmt.Errorf("历史目标已失效")
	}
	h.List().ReleaseFileFocus()
	return v.apply(v, e, p)
}

// show installs the options and what they list.
func (v *listing) show(commit commit, kind string, change filelist.Change, list func(State) State) error {
	s := v.h.Page().State
	next := change.Apply(s.options)
	before, after := v.target(nil), v.target(nil)
	from, to := s.options.Summary(v.mode == 1), next.Summary(v.mode == 1)
	ListFact.Set(&before, &from)
	ListFact.Set(&after, &to)
	return commit([]cmdkernel.Effect{{Kind: kind, Before: before, After: after}}, func() {
		v.h.List().InstallFileList(list(v.h.Page().State.WithOptions(next)))
	})
}

func (v *listing) order(e *cmdexec.Execution, p Page) error {
	return v.show(v.now(e), "files.view.applied", v.change, func(s State) State {
		if s.options == p.State.options {
			return s
		}
		return s.Arranged(p.Revision(), false).MovedTo(stdwidgets.ListPosition{}, "")
	})
}

// arrange lists the files for a filter. What is known of a revision is enough.
func (v *listing) arrange(s State) State { return s.Arranged(v.mode == 1, true) }
func (v *listing) relist(s State) State  { return s.Relisted(v.mode == 1) }

func (v *listing) filter(e *cmdexec.Execution, p Page) error {
	if v.change.Apply(p.State.options).Filter() == "" {
		v.stop(p, p.State.reading.Paused || v.h.List().Slot().Busy)
	}
	list := v.arrange
	if v.change.Relists() {
		list = v.relist
	}
	return v.show(v.now(e), "files.filter.applied", v.change, list)
}

// stop ends the read of folders for another choice of what is listed.
func (v *listing) stop(p Page, paused bool) {
	v.h.List().Slot().Stop()
	r := p.State.reading
	r.Folder, r.Expand, r.Paused = "", false, paused
	r.Choice++
	v.choice = r.Choice
	v.h.List().SetFolderRead(r)
}

func (v *listing) list(e *cmdexec.Execution, p Page) error {
	// What was typed applies at once. Typing on must not be undone by the paths
	// that arrive later.
	if filter, rest, ok := v.change.SplitFilter(); ok && v.read {
		if err := v.show(v.now(e), "files.filter.applied", filter, v.arrange); err != nil {
			return err
		}
		v.change = rest
	}
	v.stop(v.h.Page(), false)
	if !v.read {
		return v.show(v.now(e), "files.view.applied", v.change, v.relist)
	}
	entries, key := v.h.List().Entries(), p.State.directory.key
	r, asked := v.h.Page().State.reading, v.asked
	r.Folder, r.All, r.Retry, r.Asked = AllFolders, true, false, &asked
	v.h.List().SetFolderRead(r)
	slot := v.h.List().Slot()
	v.h.List().Worker(e, slot)(feature.Work{Name: "configure-files", Binding: v.binding, Location: entries.Location, Do: func(ctx context.Context) (func(feature.Answer), error) {
		found, err := entries.All(ctx)
		if err != nil {
			return nil, err
		}
		return func(answer feature.Answer) {
			d := v.h.Page().State.directory
			if d == nil || d.key != key {
				return
			}
			if err := v.show(answer.Commit, "files.view.applied", v.change, func(s State) State {
				return s.WithDirectory(d.WithAll(found), v.mode == 1)
			}); err != nil {
				answer.Fail("publication_failed", err.Error())
			}
		}, nil
	}})
	v.settle(slot, false)
	return nil
}

// settle forgets the folder that was read, however the read ends.
func (v *subject) settle(slot *cmdexec.Slot, expand bool) {
	h, seq := v.h, slot.Seq
	slot.Observe(func(error) {
		if slot.Seq != seq {
			return
		}
		r := h.Page().State.WithoutRead().reading
		if expand {
			r.Expand = false
		}
		h.List().SetFolderRead(r)
	})
}
