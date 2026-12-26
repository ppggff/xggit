package files

import (
	"context"
	"errors"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/repopath"
)

type RetryRequest struct {
	Target          string `json:"target,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

// unfolding is one folder that a command opens or closes, with those below it.
type unfolding struct {
	target  string
	folders []string
	open    bool
}

// folding is one command that opens, closes or reads folders. It reads one
// folder after the other.
type folding struct {
	subject
	target  string // "" for all folders
	key     string
	changes []unfolding // one command from the list may change several
	folders []string    // of target, or those to read again
	open    bool
	read    bool
	all     bool // opens every folder, so it needs every path
	retry   bool
}

// unfold finds the folders that a request names on the page.
func (p Page) unfold(h Host, r cmdexec.Args) ([]string, error) {
	if r.Tree != "files" || r.Expanded == nil {
		return nil, errors.New("缺少正式文件目录合同")
	}
	if p.Refused != nil {
		return nil, p.Refused
	}
	d, recursive := p.State.directory, r.Recursive != nil && *r.Recursive
	if r.Target == "" {
		if recursive || r.ProjectionToken != "" {
			return nil, errors.New("请指定目录")
		}
		if r.Mode == "loaded" && !*r.Expanded {
			return nil, errors.New("已加载范围仅用于展开文件目录")
		}
		if *r.Expanded && r.Mode != "loaded" && d != nil && !d.whole && !p.Window {
			return nil, errWindow
		}
		return nil, nil
	}
	if r.Mode != "" {
		return nil, errors.New("指定目录不能与批量范围同时使用")
	}
	if err := repopath.Validate(r.Target); err != nil {
		return nil, err
	}
	if r.ProjectionToken != "" && r.ProjectionToken != h.Token() {
		return nil, errRows
	}
	folders := p.State.Tree().Under(r.Target, recursive)
	if len(folders) == 0 || p.State.options.Flat() {
		return nil, errors.New("目录已不可见，请重新选择")
	}
	if *r.Expanded && d != nil && !p.State.options.Whole() && !p.Window {
		for _, folder := range folders {
			if !d.Loaded(folder) {
				return nil, errWindow
			}
		}
	}
	return folders, nil
}

func (p Page) unfoldEach(h Host, r cmdexec.Args) ([]unfolding, error) {
	if r.Tree != "files" || r.Expanded != nil || r.Target != "" || r.Mode != "" || r.Recursive != nil {
		return nil, errors.New("批量目录意图不能混合单项目标")
	}
	var out []unfolding
	covered := map[string]bool{}
	for _, change := range r.TreeChanges {
		if change.Target == "" {
			return nil, errors.New("批量目录意图缺少路径")
		}
		single := r
		single.TreeChanges = nil
		single.Target, single.Expanded, single.Recursive = change.Target, cmdexec.Bool(change.Expanded), cmdexec.Bool(change.Recursive)
		folders, err := p.unfold(h, single)
		if err != nil {
			return nil, err
		}
		for _, folder := range folders {
			if covered[folder] {
				return nil, errors.New("批量目录目标重叠")
			}
			covered[folder] = true
		}
		out = append(out, unfolding{change.Target, folders, change.Expanded})
	}
	return out, nil
}

func (p Page) folding(h Host, target, token string) (*folding, error) {
	if token != "" && token != h.Token() {
		return nil, errRows
	}
	v := &folding{subject: about(h, p), target: target}
	if d := p.State.directory; d != nil {
		v.key = d.key
	}
	return v, nil
}

// unread reports folders that are neither known nor known to fail.
func (p Page) unread(folders []string) bool {
	d := p.State.directory
	if d == nil || p.State.options.Whole() {
		return false
	}
	for _, folder := range folders {
		if !d.Loaded(folder) && d.Failure(folder) == "" {
			return true
		}
	}
	return false
}

// admit refuses what cannot be read now.
func (v *folding) admit(p Page) (feature.Intent[Host], error) {
	if v.read && !p.Window {
		return nil, errWindow
	}
	// The list may be waiting for every path to change its shape. A folder that
	// is opened must neither join that read nor end it.
	if v.read && !v.all && v.h.Slot().Busy && p.State.reading.All {
		return nil, errors.New("请等待读取完成")
	}
	return v, nil
}

// Expand opens or closes folders of the list: one, several or all.
func Expand(h Host, r cmdexec.Args) (feature.Intent[Host], error) {
	p := h.Page()
	if len(r.TreeChanges) > 0 {
		changes, err := p.unfoldEach(h, r)
		if err != nil {
			return nil, err
		}
		v, err := p.folding(h, "", r.ProjectionToken)
		if err != nil {
			return nil, err
		}
		v.changes = changes
		for _, c := range changes {
			v.read = v.read || c.open && p.unread(c.folders)
		}
		return v.admit(p)
	}
	folders, err := p.unfold(h, r)
	if err != nil {
		return nil, err
	}
	v, err := p.folding(h, r.Target, r.ProjectionToken)
	if err != nil {
		return nil, err
	}
	v.folders, v.open = folders, *r.Expanded
	if d := p.State.directory; d != nil && v.open && r.Mode != "loaded" {
		v.all = r.Target == ""
		v.read = v.all && !d.whole || !v.all && p.unread(folders)
	}
	return v.admit(p)
}

// retry reads folders again that failed: the one named, or all of them.
func retry(h Host, r RetryRequest) (feature.Intent[Host], error) {
	p := h.Page()
	if p.Refused != nil {
		return nil, p.Refused
	}
	v, err := p.folding(h, r.Target, r.ProjectionToken)
	if err != nil {
		return nil, err
	}
	d := p.State.directory
	if !p.Revision() || d == nil {
		return nil, errNoTree
	}
	v.retry, v.read = true, true
	if r.Target == "" {
		v.folders = d.Failed()
	} else {
		if err := repopath.Validate(r.Target); err != nil {
			return nil, err
		}
		if d.Failure(r.Target) != "" {
			v.folders = []string{r.Target}
		}
	}
	if len(v.folders) == 0 {
		return nil, errors.New("没有需要重试的目录")
	}
	return v.admit(p)
}

func (v *folding) Start(h Host) (feature.Start, error) {
	var binding *gitread.Binding
	if v.read {
		var err error
		if binding, err = h.Binding(); err != nil {
			return feature.Start{}, err
		}
	}
	v.binding = binding
	asked := h.Page().State.About(v.target)
	if !v.retry && len(v.changes) == 0 {
		asked.Expanded = v.open
	}
	target := v.subject.target(cmdkernel.Facts{FolderFact.Of(&asked)})
	target.Path = v.target
	return feature.Start{Guard: v.guard, Binding: binding, Target: target, Release: func() { v.h, v.binding, v.folders, v.changes = nil, nil, nil, nil }}, nil
}

func (v *folding) TaskGuard(generation uint64) cmdkernel.Guard {
	_, g := v.here()
	if g.Owner.PageID != "" {
		g.Requests = []cmdkernel.RequestFence{{Lane: "tree-job", Generation: generation}}
	}
	return g
}

// here is the page if it still browses the same revision.
func (v *folding) here() (Page, cmdkernel.Guard) {
	p, g := v.live()
	if d := p.State.directory; v.key != "" && (d == nil || d.key != v.key) {
		return p, cmdkernel.Guard{}
	}
	return p, g
}

func (v *folding) now(e *cmdexec.Execution) commit {
	return func(effects []cmdkernel.Effect, apply func()) error {
		_, live := v.here()
		return e.Kernel.CommitGuard(v.guard, live, effects, func() cmdkernel.StateToken {
			apply()
			return v.h.StateToken()
		})
	}
}

func (v *folding) effect(kind, folder string, before, after FolderSummary) cmdkernel.Effect {
	from := v.subject.target(nil)
	from.Path = folder
	FolderFact.Set(&from, &before)
	to := from.Clone()
	FolderFact.Set(&to, &after)
	return cmdkernel.Effect{Kind: kind, Before: from, After: to}
}

func (v *folding) Apply(h Host, e *cmdexec.Execution) error {
	p, live := v.here()
	if !v.guard.Matches(live) {
		return fmt.Errorf("目录目标已失效")
	}
	if v.read {
		h.Slot().Stop()
		r := p.State.reading
		r.Folder, r.Expand, r.Paused = "", v.all, false
		h.SetFolderRead(r)
	}
	if v.all && v.read {
		v.load(e, AllFolders)
		return nil
	}
	var effects []cmdkernel.Effect
	var next func(State) State
	if len(v.changes) > 0 {
		for _, c := range v.changes {
			before := p.State.About(c.target)
			after := before
			after.Expanded = c.open
			effects = append(effects, v.effect("directory.expansion.applied", c.target, before, after))
		}
		next = func(s State) State {
			for _, c := range v.changes {
				s = s.Expand(c.folders, c.open)
			}
			return s
		}
	} else {
		effects, next = v.one(p)
	}
	if err := v.now(e)(effects, func() {
		if v.closesAll() {
			v.stopAll(h)
		}
		h.InstallFileList(next(h.Page().State))
		if v.retry {
			h.Slot().Err = ""
		}
	}); err != nil {
		return err
	}
	if v.read {
		v.next(e)
		return nil
	}
	v.leave(h)
	return nil
}

// one is a command about one folder or all of them.
func (v *folding) one(p Page) ([]cmdkernel.Effect, func(State) State) {
	d := p.State.directory
	if v.all && d != nil {
		d = d.Indexed()
	}
	before := p.State.About(v.target)
	after, kind := before, "directory.retry.requested"
	if !v.retry {
		after.Expanded, kind = v.open, "directory.expansion.applied"
	}
	if d != nil {
		after.LoadedCount, after.FullLoaded = len(d.folders), d.whole
	}
	return []cmdkernel.Effect{v.effect(kind, v.target, before, after)}, func(s State) State {
		if d != s.directory {
			s = s.WithDirectory(d, v.mode == 1)
		}
		switch {
		case v.retry:
			// A folder stays a failed one until it has been read. Ending the first
			// read must not hide the others.
			return s
		case v.target != "":
			return s.Expand(v.folders, v.open)
		case v.open:
			return s.ExpandLoaded()
		}
		return s.CollapseAll()
	}
}

func (v *folding) closesAll() bool {
	return !v.retry && len(v.changes) == 0 && v.target == "" && !v.open
}

// stopAll ends a read of folders that will be closed. A read of every path for
// the list goes on.
func (v *folding) stopAll(h Host) {
	slot, r := h.Slot(), h.Page().State.reading
	if slot.Busy && (!r.All || r.Expand) {
		slot.Stop()
		r.Folder = ""
		h.SetFolderRead(r)
	}
}

// leave ends a read whose folder the user has closed.
func (v *folding) leave(h Host) {
	s, slot := h.Page().State, h.Slot()
	if slot.Busy && !s.reading.All && !s.Expanded(s.reading.Folder) {
		slot.Stop()
		r := s.reading
		r.Folder = ""
		h.SetFolderRead(r)
	}
}

// next reads another folder, if there is one.
func (v *folding) next(e *cmdexec.Execution) {
	p, live := v.here()
	if !v.guard.Matches(live) {
		return
	}
	folder := ""
	if v.retry {
		if len(v.folders) > 0 {
			folder, v.folders = v.folders[0], v.folders[1:]
		}
	} else if !p.State.options.Whole() {
		folder = p.State.Unread()
	}
	if folder != "" {
		v.load(e, folder)
	}
}

func (v *folding) load(e *cmdexec.Execution, folder string) {
	h, slot, entries := v.h, v.h.Slot(), v.h.Entries()
	r := h.Page().State.reading
	r.Folder, r.All, r.Retry, r.Asked = folder, v.all, v.retry, nil
	h.SetFolderRead(r)
	name := "load-directory"
	if v.all {
		name = "load-tree"
	}
	h.Worker(e, slot)(feature.Work{Name: name, Binding: v.binding, Location: entries.Location, Do: func(ctx context.Context) (func(feature.Answer), error) {
		var found []gitread.File
		var err error
		if v.all {
			found, err = entries.All(ctx)
		} else {
			found, err = entries.Folder(ctx, folder)
		}
		return func(answer feature.Answer) { v.publishFolder(e, answer, folder, found, err) }, err
	}})
	v.settle(slot, true)
}

func (v *folding) publishFolder(e *cmdexec.Execution, answer feature.Answer, folder string, found []gitread.File, failed error) {
	p, live := v.here()
	if !v.guard.Matches(live) {
		return
	}
	named, kind := folder, "directory.metadata.loaded"
	var d *Directory
	switch {
	case failed != nil && v.all:
		return
	case failed != nil:
		d, kind = p.State.directory.WithFailure(folder, failed.Error()), "directory.metadata.failed"
	case v.all:
		d, named = p.State.directory.WithAll(found).Indexed().withoutFailures(), ""
	default:
		d = p.State.directory.WithFolder(folder, found)
	}
	before := p.State.About(named)
	after := before
	if failed != nil {
		after.Error = failed.Error()
	} else {
		after.Loaded, after.FullLoaded, after.LoadedCount, after.Error = true, d.whole, len(d.folders), ""
		after.Expanded = after.Expanded || v.all
	}
	if err := answer.Commit([]cmdkernel.Effect{v.effect(kind, named, before, after)}, func() {
		s := v.h.Page().State.WithDirectory(d, v.mode == 1)
		if v.all {
			s = s.ExpandLoaded()
		}
		v.h.InstallFileList(s)
	}); err != nil {
		answer.Fail("publication_failed", err.Error())
		return
	}
	if !v.all {
		v.next(e)
	}
}

// Browsed is a revision whose open folders the application reads by itself.
type Browsed struct{ folding *folding }

func Browse(h Host) Browsed {
	p := h.Page()
	v := &folding{subject: about(h, p)}
	if d := p.State.directory; d != nil {
		v.key = d.key
	}
	return Browsed{v}
}

// Current reports whether the page still browses it.
func (b Browsed) Current() bool {
	_, live := b.folding.here()
	return b.folding.guard.Matches(live)
}
