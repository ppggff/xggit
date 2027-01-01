package tag

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

// Host is what tags need from the application. It is bound to the page the
// command starts from.
type Host interface {
	feature.Host
	// Source describes that page as it is now.
	Source() (Source, error)
	// Object is the object of a tag in the list of its repository, or "".
	Object(name string) string
	// Find returns the open page of a target.
	Find(Target) (Page, bool)
	// Create prepares a page that is not in the window yet.
	Create(Target) (Page, *gitread.Binding, error)
	// Leave hands over unfinished input before another page comes to the front.
	Leave(Page) error
	// Open puts the page in the window, in one receipt with the effects.
	Open(*cmdexec.Execution, Page, []cmdkernel.Effect) error
	// Read starts reading a page that Open has added.
	Read(*cmdexec.Execution, Page)
	// Remember lists the page among those visited recently.
	Remember(Page)
}

// Source is the page a command starts from.
type Source struct {
	Location, Worktree string
	Front              bool // it is in front, so the page it opens comes to the front
	Window             bool // there is a window to open pages in
	Guard              cmdkernel.Guard
}

// Page is a tag page held by the application.
type Page interface {
	ID() string
	Owner() cmdkernel.Owner
	Target() Target
	Content() Content
	// Guard is empty once the page is closed or has lost its repository.
	Guard() cmdkernel.Guard
}

// Feature is everything tags add to the application.
func Feature() feature.Feature[Host] {
	return feature.Feature[Host]{
		Name:  "tag",
		Parts: []feature.Part{saved},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "tag.open", Outcomes: feature.OpenTag(), ActivityVisit: true, Target: feature.TargetPolicy{Page: feature.NamedPage}, Exports: objectExports(), Title: "查看标签详情", Action: "open-tag",
				Parameters: []feature.Parameter{
					{From: feature.FromCommit, Name: "target", Title: "标签或对象 ID", Type: "string", Required: true},
					{Name: "repository", Title: "仓库 ID", Type: "string"},
					{Name: "page", Title: "页面 ID", Type: "string"},
					{Name: "worktree", Title: "工作区路径", Type: "string"},
					{From: feature.FromCommit, Name: "revision", Title: "预期标签对象 ID", Type: "string"},
				},
				Needs: feature.NeedsRepository, Admission: feature.AdmitResolved, Availability: feature.AvailableBase,
				State: feature.StateWorkspace, Result: feature.ResultRepository, Async: true,
			}, prepareOpen),
		},
	}
}

// OpenRequest is the arguments of tag.open. The application has already used
// Repository and Page to find the page the command starts from.
type OpenRequest struct {
	Target     string `json:"target"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Worktree   string `json:"worktree,omitempty"`
	Revision   string `json:"revision,omitempty"`
}

// Open is one command that opens the page of a tag.
type Open struct {
	source Source
	target Target
	guard  cmdkernel.Guard // of a page that was open already
	page   Page            // nil before a new page is prepared and after the command
	names  cmdkernel.Target
	reused bool
}

func prepareOpen(h Host, args OpenRequest) (feature.Intent[Host], error) {
	v, err := Prepare(h, args)
	if err != nil {
		return nil, err
	}
	return v, nil
}

// Prepare fixes the object now, so that a tag moved later does not change it.
func Prepare(h Host, args OpenRequest) (*Open, error) {
	source, err := h.Source()
	if err != nil {
		return nil, err
	}
	if args.Worktree != "" && args.Worktree != source.Worktree {
		return nil, fmt.Errorf("工作区已变化，请重新选择")
	}
	target := Target{Name: args.Target, Object: h.Object(args.Target)}
	if target.Object == "" && historyread.FixedRevision(args.Target) {
		target.Object = args.Target
	}
	if target.Object == "" {
		return nil, fmt.Errorf("标签已不存在，请重新选择")
	}
	if args.Revision != "" && args.Revision != target.Object {
		return nil, fmt.Errorf("引用目标已变化，请重新查询")
	}
	if !source.Window {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	v := &Open{source: source, target: target}
	v.page, v.reused = h.Find(target)
	if source.Front {
		if err := h.Leave(v.page); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// Page is the page being opened, or nil.
func (v *Open) Page() Page { return v.page }

func (v *Open) Start(h Host) (feature.Start, error) {
	start := feature.Start{Guard: v.source.Guard, Release: func() { v.page = nil }}
	if !v.reused {
		var err error
		if v.page, start.Binding, err = h.Create(v.target); err != nil {
			return feature.Start{}, err
		}
	}
	v.guard = cmdkernel.Guard{Owner: v.page.Owner()}
	if v.reused {
		v.guard = v.live()
	}
	v.names = cmdkernel.Target{Owner: v.source.Guard.Owner, Reference: v.target.Name, Revision: v.target.Object, ObjectIDs: []string{v.target.Object}, DestinationPageID: v.page.ID(), Facts: cmdkernel.Facts{ObjectFact.Of(v.page.Content().Object())}}
	start.Target = v.names
	return start, nil
}

// live describes the page while it still shows the target.
func (v *Open) live() cmdkernel.Guard {
	if v.page == nil || v.page.Target() != v.target {
		return cmdkernel.Guard{}
	}
	return v.page.Guard()
}

func (v *Open) Apply(h Host, e *cmdexec.Execution) error {
	now, err := h.Source()
	if err != nil || now.Location != v.source.Location || !v.source.Guard.Matches(now.Guard) || v.reused && !v.guard.Matches(v.live()) {
		return fmt.Errorf("标签目标已失效")
	}
	before, after := v.names.Clone(), v.names.Clone()
	kind := "tag.page.reused"
	switch {
	case !v.reused:
		kind = "tag.page.created"
		before.DestinationPageID = ""
	case v.source.Front:
		kind = "tag.page.activated"
	}
	if err := h.Open(e, v.page, []cmdkernel.Effect{{Kind: kind, Before: before, After: after}}); err != nil {
		return err
	}
	if !v.reused {
		h.Read(e, v.page)
		return nil
	}
	// A page that is still reading, or whose read failed, is only shown. It
	// keeps its own read, and trying again stays the user's choice.
	if v.page.Content().Loaded() {
		h.Remember(v.page)
	}
	return nil
}

// TaskGuard is what a read of the new page still belongs to.
func (v *Open) TaskGuard(generation uint64) cmdkernel.Guard {
	g := v.live()
	if g.Owner != (cmdkernel.Owner{}) {
		g.Requests = []cmdkernel.RequestFence{{Lane: "tag-read", Generation: generation}}
	}
	return g
}

// Loaded is the effect of showing c in place of what the page shows now.
func (v *Open) Loaded(c Content) cmdkernel.Effect {
	before := v.names.Clone()
	before.Owner = v.guard.Owner
	ObjectFact.Set(&before, v.page.Content().Object())
	after := before.Clone()
	ObjectFact.Set(&after, c.Object())
	return cmdkernel.Effect{Kind: "tag.loaded", Before: before, After: after}
}

// A tag object's own ID is not the commit to which it may eventually point.
func objectExports() feature.Exports {
	v := feature.PageExports()
	v.Fields |= feature.FromCommit
	v.Content = func(t cmdkernel.Target) (string, string) {
		if obj := ObjectFact.In(t); obj != nil && obj.Type == "commit" {
			return obj.OID, ""
		}
		return "", ""
	}
	return v
}
