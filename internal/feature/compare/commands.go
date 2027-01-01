package compare

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

// Host is what the commands need from the application. It is bound to the page a
// command names.
type Host interface {
	feature.Host
	Place() (location string, guard cmdkernel.Guard)
	Page() Page
	// Listed finds a commit among the rows that the page shows.
	Listed(oid string) gitread.Commit
	// Front refuses any other page than the one in front.
	Front(repository, page string) error
	// Settle takes over what the window knows better than the page, before the
	// details show something else. Leaving also hands over a comment that is
	// being written.
	Settle(leaving bool) error
	// Lifecycle describes the page.
	Lifecycle(phase string) feature.LifecycleSummary
	// Publish commits one effect of a command and reports whether it was.
	Publish(e *cmdexec.Execution, kind string, before, after cmdkernel.Facts, apply func(Display)) bool
	// ReadDetails reads what the page shows now.
	ReadDetails(*cmdexec.Execution)
}

// Display is supplied only inside a successful, guarded publication.
type Display interface {
	ShowCommit(gitread.Commit, Visit)
	ShowCompared()
	ShowConfigured(next feature.ConfigurationSummary, swapped bool)
}

var (
	errRepository = errors.New("仓库暂不可用，请重试")
	errWindow     = errors.New("此命令需要应用窗口")
)

// Parts names the comparisons of a stash, in their order.
var Parts = []string{"all", "staged", "unstaged", "untracked"}

type InspectRequest struct {
	Target     string `json:"target,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}

// The application has used Repository and Page of the next two to find the page.
type SwapRequest struct {
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}

type ConfigureRequest struct {
	Scope       string `json:"scope,omitempty"`
	Part        string `json:"part,omitempty"`
	Parent      string `json:"parent,omitempty"`
	IgnoreSpace *bool  `json:"ignoreSpace,omitempty"`
	Repository  string `json:"repository,omitempty"`
	Page        string `json:"page,omitempty"`
}

// Feature is everything a comparison adds to the application, apart from
// opening one, which works like opening any other page.
func Feature() feature.Feature[Host] {
	repository := feature.Parameter{Name: "repository", Title: "仓库身份", Type: "string"}
	page := feature.Parameter{Name: "page", Title: "页面 ID", Type: "string"}
	return feature.Feature[Host]{
		Name:  "compare",
		Rules: []feature.Rule[Host]{{ID: AvailableSwap, Unavailable: func(h Host, _ feature.Question) string { return h.Page().SwapBlocked() }}},
		Parts: []feature.Part{savedChoices, savedInputs},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "comparison.inspect", Outcomes: feature.Publishes("reading.configuration.applied").And(feature.PageRead()), Exports: feature.PageExports(), Title: "查看比较中的提交", Action: "select-commit",
				Parameters: []feature.Parameter{{From: feature.FromCommit, Name: "target", Title: "提交 ID", Type: "string"}, repository, page},
				Admission:  feature.AdmitForeground, Availability: feature.AvailableBase, State: feature.StateFileReading, Result: feature.ResultReading,
			}, inspect),
			feature.NewCommand(feature.Definition{
				ID: "comparison.swap", Outcomes: feature.Publishes("reading.configuration.applied").And(feature.PageRead()), Title: "交换比较方向", Action: "compare-commits",
				Parameters: []feature.Parameter{repository, page},
				Needs:      feature.NeedsPage, Admission: feature.AdmitExplicitOwner, Availability: AvailableSwap, State: feature.StateFileReading, Result: feature.ResultReading, Async: true,
			}, swap),
			feature.NewCommand(feature.Definition{
				ID: "comparison.configure", Outcomes: feature.Publishes("reading.configuration.applied").And(feature.PageRead()), Title: "设置比较范围", Action: "compare-commits",
				Parameters: []feature.Parameter{
					{Name: "scope", Title: "工作区范围", Type: "string", Enum: []string{"staged", "unstaged", "untracked", "conflicts", "all"}},
					{Name: "part", Title: "Stash 分段", Type: "string", Enum: Parts},
					{Name: "parent", Title: "父版本序号", Type: "string"},
					{Name: "ignoreSpace", Title: "忽略空白", Type: "boolean"},
					repository, page,
				},
				Needs: feature.NeedsPage, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailableBase, State: feature.StateFileReading, Result: feature.ResultReading, Async: true,
			}, configure),
		},
	}
}

const AvailableSwap feature.AvailabilityID = "comparison-swap"

// SwapBlocked is why the two sides cannot change places.
func (p Page) SwapBlocked() string {
	if p.State.visit != nil {
		return "请先返回比较"
	}
	if p.Blocked != "" {
		return p.Blocked
	}
	if c := p.Target; c.Scope != "" || c.Old == "" || c.New == "" || c.Old == p.EmptyTree || c.New == p.EmptyTree {
		return "请选择两个可比较的提交版本"
	}
	return ""
}

// inspecting is one command that looks at a commit of the comparison, or goes
// back to the comparison.
type inspecting struct {
	target string
	chosen gitread.Commit // none to go back
	guard  cmdkernel.Guard
}

func (p Page) chosen(h Host, target string) (gitread.Commit, error) {
	if _, _, paired := p.Compared(); !paired || !p.Fixed && !p.State.only || p.Restoring {
		return gitread.Commit{}, fmt.Errorf("当前页面没有可查看的比较提交")
	}
	if target == "" {
		if p.State.visit == nil {
			return gitread.Commit{}, fmt.Errorf("当前已在比较视图")
		}
		return gitread.Commit{}, nil
	}
	commit := h.Listed(target)
	if commit.OID == "" {
		return gitread.Commit{}, fmt.Errorf("提交不在当前比较列表中")
	}
	return commit, nil
}

func inspect(h Host, args InspectRequest) (feature.Intent[Host], error) {
	if err := h.Front(args.Repository, args.Page); err != nil {
		return nil, err
	}
	p := h.Page()
	if p.Covered {
		return nil, fmt.Errorf("比较需要在当前页面查看")
	}
	chosen, err := p.chosen(h, args.Target)
	if err != nil {
		return nil, err
	}
	if !p.Window {
		return nil, errWindow
	}
	if err := h.Settle(true); err != nil {
		return nil, err
	}
	return &inspecting{target: args.Target, chosen: chosen}, nil
}

func (*inspecting) ReadsPage() {}

func (v *inspecting) Start(h Host) (feature.Start, error) {
	location, guard := h.Place()
	v.guard = guard
	start := feature.ReadingStart("comparison.inspect", location, guard)
	start.Release = func() { v.chosen = gitread.Commit{} }
	return start, nil
}

func (v *inspecting) Apply(h Host, e *cmdexec.Execution) error {
	p := h.Page()
	if _, guard := h.Place(); h.Front("", "") != nil || !v.guard.Matches(guard) {
		return fmt.Errorf("原比较页面已变化")
	}
	chosen, err := p.chosen(h, v.target)
	if err != nil || chosen.OID != v.chosen.OID {
		return fmt.Errorf("原比较提交已变化")
	}
	visit, visiting := p.State.Visit()
	if visiting && chosen.OID != "" && chosen.OID == p.Commit.OID && !p.Pending && !p.Failed {
		return nil
	}
	if !visiting {
		visit = Visit{Target: p.Reading, Commit: p.Commit, Ends: p.Commits(), Path: p.Kept, OldPath: p.OldPath}
	}
	before, after := h.Lifecycle("reading"), h.Lifecycle("selected")
	after.Revision, after.Path = chosen.OID, ""
	if chosen.OID == "" {
		after.Revision, after.Path = visit.Target.Comparison.New, visit.Path
	}
	if h.Publish(e, "reading.configuration.applied", cmdkernel.Facts{feature.LifecycleFact.Of(&before)}, cmdkernel.Facts{feature.LifecycleFact.Of(&after)}, func(display Display) {
		if chosen.OID != "" {
			display.ShowCommit(chosen, visit)
		} else {
			display.ShowCompared()
		}
	}) {
		h.ReadDetails(e)
	}
	return nil
}

// configuring is one command that compares something else on the same page.
type configuring struct {
	command string
	page    Page
	next    feature.ConfigurationSummary
	guard   cmdkernel.Guard
	swapped bool
}

func swap(h Host, _ SwapRequest) (feature.Intent[Host], error) {
	p := h.Page()
	if p.Closed {
		return nil, errRepository
	}
	if reason := p.SwapBlocked(); reason != "" {
		return nil, errors.New(reason)
	}
	if !p.Window {
		return nil, errWindow
	}
	v := &configuring{command: "comparison.swap", page: p, next: p.Configured, swapped: true}
	c := &v.next.Comparison
	c.Old, c.New = c.New, c.Old
	return v, h.Settle(false)
}

func configure(h Host, args ConfigureRequest) (feature.Intent[Host], error) {
	p := h.Page()
	if p.Closed {
		return nil, errRepository
	}
	next, err := p.configured(args)
	if err != nil {
		return nil, err
	}
	if !p.Window {
		return nil, errWindow
	}
	return &configuring{command: "comparison.configure", page: p, next: next}, h.Settle(false)
}

func (p Page) configured(args ConfigureRequest) (feature.ConfigurationSummary, error) {
	next := p.Configured
	refuse := func(reason string) (feature.ConfigurationSummary, error) { return next, errors.New(reason) }
	if p.Blocked != "" {
		return refuse(p.Blocked)
	}
	if args.Scope == "" && args.Part == "" && args.Parent == "" && args.IgnoreSpace == nil {
		return refuse("请至少指定一项比较设置")
	}
	c := &next.Comparison
	if args.Scope != "" {
		if !p.Working {
			return refuse("范围只适用于工作区页面")
		}
		c.Old, c.New = "", ""
		next.Scope, c.Scope = args.Scope, args.Scope
		if args.Scope == "untracked" || args.Scope == "conflicts" {
			c.Scope = "unstaged"
		}
	}
	if args.Part != "" {
		part := slices.Index(Parts, args.Part)
		if !p.Stash || part < 0 || part >= len(p.Parts) {
			return refuse("当前 Stash 没有此分段")
		}
		next.Part, *c = part, p.Parts[part]
		c.IgnoreSpace = p.Configured.Comparison.IgnoreSpace
	}
	if args.Parent != "" {
		n, err := strconv.Atoi(args.Parent)
		if parents := p.Commit.Parents; err != nil || n < 1 || n > len(parents) || len(parents) < 2 || p.Fixed && p.State.visit == nil || p.Stash || p.Pair {
			return refuse("请选择有效的父版本序号")
		}
		next.Parent = n
		c.Old, c.New = p.Commit.Parents[n-1], p.Commit.OID
	}
	if args.IgnoreSpace != nil {
		c.IgnoreSpace = *args.IgnoreSpace
	}
	return next, nil
}

func (*configuring) ReadsPage() {}

func (v *configuring) Start(h Host) (feature.Start, error) {
	location, guard := h.Place()
	v.guard = guard
	start := feature.ReadingStart(v.command, location, guard)
	if v.swapped {
		configured := v.page.Configured
		start = feature.ReadingStart(v.command, location, guard, feature.ConfigurationFact.Of(&configured))
	}
	start.Release = func() { v.page = Page{} }
	return start, nil
}

func (v *configuring) Apply(h Host, e *cmdexec.Execution) error {
	p := h.Page()
	if _, guard := h.Place(); !v.guard.Matches(guard) || p.Target != v.page.Target {
		return fmt.Errorf("比较目标已变化，请重新选择")
	}
	if v.swapped {
		if reason := p.SwapBlocked(); reason != "" {
			return errors.New(reason)
		}
	}
	old, next := v.page.Configured, v.next
	before, after := h.Lifecycle("reading"), h.Lifecycle("configured")
	if h.Publish(e, "reading.configuration.applied",
		cmdkernel.Facts{feature.LifecycleFact.Of(&before), feature.ConfigurationFact.Of(&old)},
		cmdkernel.Facts{feature.LifecycleFact.Of(&after), feature.ConfigurationFact.Of(&next)},
		func(display Display) { display.ShowConfigured(next, v.swapped) }) {
		h.ReadDetails(e)
	}
	return nil
}
