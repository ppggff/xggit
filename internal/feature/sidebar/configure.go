package sidebar

import (
	"errors"
	"fmt"
	"strconv"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

const configured = "sidebar.preferences.applied"

var errArguments = errors.New("偏好操作参数无效")

// Host is what the sidebar needs from the application. It is bound to the page
// that a command names.
type Host interface {
	feature.Host
	// Ready says why the sidebar cannot be changed now.
	Ready() error
	// Guard is empty once the page is closed.
	Guard() cmdkernel.Guard
	Sidebar() State
	Install(State)
	// Settle saves the page after the change has been published.
	Settle()
	Covered() bool
	Navigate(Navigate) (feature.Intent[Host], error)
	Expand(Expand) (feature.Intent[Host], error)
}

// Feature is the sidebar's state contract, availability and commands.
const stateView feature.StateID = "sidebar-view"

func Feature() feature.Feature[Host] {
	text := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string"}
	}
	flag := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "boolean"}
	}
	return feature.Feature[Host]{
		Name: "sidebar",
		States: []feature.StateContract{{ID: string(stateView), Owners: []string{"page"}, Fields: []string{"repositories.sidebarPreferences", "repositories.pages.sidebar"},
			Default: "新页无筛选，显示全部。分组沿用各自默认排序", Save: "工作区保存原页的侧栏筛选、模式、顺序和分组设置",
			SaveFailure: "保留旧快照和当前页的有效值", Restore: "恢复该页的输入与顺序，切页不覆盖其他页，不重新发起导航"}},

		Parts: []feature.Part{feature.NewPart("AppPageSidebar", restoreCheckpoint)},
		Rules: []feature.Rule[Host]{{ID: availableModal, Unavailable: func(h Host, _ feature.Question) string {
			if h.Covered() {
				return "请先关闭当前面板"
			}
			return ""
		}}},
		Commands: []feature.Command[Host]{
			navigationCommand(), expansionCommand(),
			feature.NewCommand(feature.Definition{
				ID: "sidebar.configure", Outcomes: feature.Publishes("sidebar.preferences.applied"), Target: feature.TargetPolicy{Interrupt: feature.WithinRepository, Page: feature.BoundPage}, Exports: feature.PageExports(), Title: "设置侧栏表现", Action: "sidebar-settings",
				Parameters: []feature.Parameter{
					text("query", "侧栏过滤"), text("mode", "侧栏显示范围"), text("sort", "侧栏排序"), text("group", "侧栏分组 ID"),
					flag("foldersFirst", "文件夹优先"), flag("starredFirst", "收藏优先"), flag("reset", "恢复分组默认"),
					text("repository", "仓库身份"), {Name: "page", Title: "页面 ID", Type: "string", Required: true},
				},
				Needs: feature.NeedsRepository, Uncovered: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase,
				State: stateView, Result: feature.ResultPreferences,
			}, prepareConfigure),
		},
	}
}

// Configure is the arguments of sidebar.configure. The application has already
// used Repository and Page to find the page.
type Configure struct {
	Query        *string `json:"query,omitempty"`
	Mode         string  `json:"mode,omitempty"`
	Sort         string  `json:"sort,omitempty"`
	Group        string  `json:"group,omitempty"`
	FoldersFirst *bool   `json:"foldersFirst,omitempty"`
	StarredFirst *bool   `json:"starredFirst,omitempty"`
	Reset        *bool   `json:"reset,omitempty"`
	Repository   string  `json:"repository,omitempty"`
	Page         string  `json:"page"`
}

// configure is one admitted command. It changes the sidebar as it is when the
// command is carried out: what the command stopped may have changed it.
type configure struct {
	guard  cmdkernel.Guard
	target cmdkernel.Target
	args   Configure
}

func prepareConfigure(h Host, args Configure) (feature.Intent[Host], error) {
	if err := h.Ready(); err != nil {
		return nil, err
	}
	next, err := args.change(h.Sidebar())
	if err != nil {
		return nil, err
	}
	v := &configure{guard: h.Guard(), args: args}
	v.target = v.describe(next)
	return v, nil
}

func (v *configure) describe(s State) cmdkernel.Target {
	return cmdkernel.Target{Owner: v.guard.Owner, Facts: cmdkernel.Facts{PreferencesFact.Of(Describe(s, GroupName(v.args.Group)))}}
}

func (args Configure) change(s State) (State, error) {
	if args.Query == nil && args.Mode == "" && args.Sort == "" && args.Group == "" && args.FoldersFirst == nil {
		return s, errArguments
	}
	if args.Group != "" {
		return args.changeGroup(s)
	}
	if args.Reset != nil || args.StarredFirst != nil {
		return s, errArguments
	}
	if args.Query != nil && *args.Query != s.filter {
		s = s.WithFilter(*args.Query).WithFilterCollapsed(nil)
	}
	if args.Mode != "" {
		mode, ok := modeFor(args.Mode)
		if !ok {
			return s, errArguments
		}
		s = s.WithMode(mode)
	}
	if args.Sort != "" || args.FoldersFirst != nil {
		next, ok := s.sorted(args.Sort, args.FoldersFirst)
		if !ok {
			return s, errArguments
		}
		s = next
	}
	return s, nil
}

func (args Configure) changeGroup(s State) (State, error) {
	group := GroupName(args.Group)
	if group == "" || args.Query != nil || args.Mode != "" {
		return s, errArguments
	}
	untouched := args.Sort == "" && args.FoldersFirst == nil && args.StarredFirst == nil
	if args.Reset != nil && *args.Reset {
		if !untouched {
			return s, errArguments
		}
		return s.WithoutOrder(group), nil
	}
	if untouched {
		return s, errArguments
	}
	o := s.Group(group)
	if args.Sort != "" {
		order, ok := orderOf(Choices(group), args.Sort)
		if !ok {
			return s, errArguments
		}
		o.Order = order
	}
	if args.FoldersFirst != nil {
		if !HoldsFolders(group) {
			return s, errArguments
		}
		o.FoldersFirst = *args.FoldersFirst
	}
	if args.StarredFirst != nil {
		if !RanksFavorites(group) {
			return s, errArguments
		}
		o.StarredFirst = *args.StarredFirst
	}
	return s.WithOrder(group, o), nil
}

func orderOf(orders []string, id string) (string, bool) {
	for _, choice := range orders {
		if OrderID(choice) == id {
			return choice, true
		}
	}
	return "", false
}

func (v *configure) Start(Host) (feature.Start, error) {
	return feature.Start{Target: v.target, Guard: v.guard, Release: func() { v.args, v.target = Configure{}, cmdkernel.Target{} }}, nil
}

func (v *configure) Apply(h Host, e *cmdexec.Execution) error {
	live := h.Guard()
	if !v.guard.Matches(live) {
		return fmt.Errorf("仓库目标已变化，请重新选择")
	}
	old := h.Sidebar()
	next, err := v.args.change(old)
	if err != nil {
		return err
	}
	before, after := v.describe(old), v.describe(next)
	if PreferencesFact.In(before).Key == PreferencesFact.In(after).Key {
		return nil
	}
	if err := e.Kernel.CommitGuard(v.guard, live, []cmdkernel.Effect{{Kind: configured, Before: before, After: after}}, func() cmdkernel.StateToken {
		h.Install(next)
		return h.StateToken()
	}); err != nil {
		return err
	}
	h.Settle()
	return nil
}

// Asks reports whether the form of sidebar.configure shows an argument, given
// the others, so that a hidden one is not submitted with them.
func Asks(argument string, values map[string]string) bool {
	switch argument {
	case "repository", "group":
		return true
	}
	group := GroupName(values["group"])
	if group == "" {
		return argument == "query" || argument == "mode" || argument == "sort" || argument == "foldersFirst"
	}
	switch argument {
	case "reset":
		return true
	case "sort":
		return values["reset"] != "true"
	case "foldersFirst":
		return values["reset"] != "true" && HoldsFolders(group)
	case "starredFirst":
		return values["reset"] != "true" && RanksFavorites(group)
	}
	return false
}

// A root-level folders-first preset has a separate persisted flag.
func NormalizeForm(out map[string]string) {
	if name, first, ok := baseOrderOf(out["sort"]); out["group"] == "" && ok && first {
		out["sort"], out["foldersFirst"] = OrderID(name), "true"
	}
}

func CommandDefaults(v map[string]string, s State, present bool) {
	v["group"], v["reset"] = "", "false"
	if present {
		v["sort"], v["mode"], v["query"] = s.BaseOrder(), s.ModeID(), s.Filter()
		v["foldersFirst"] = strconv.FormatBool(s.FoldersFirst())
	}
}

// TargetDefaults uses the addressed page, never the foreground sidebar.
// A group has its own ordering and flags. Explicit inputs win as a unit,
// independently of the order in which the fields were supplied.
func TargetDefaults(values map[string]string, supplied map[string]bool, s State) {
	defaults := map[string]string{}
	CommandDefaults(defaults, s, true)
	if group := GroupName(values["group"]); group != "" {
		order := s.Group(group)
		defaults["sort"] = OrderID(order.Order)
		defaults["foldersFirst"] = strconv.FormatBool(order.FoldersFirst)
		defaults["starredFirst"] = strconv.FormatBool(order.StarredFirst)
	}
	for _, key := range []string{"query", "mode", "sort", "foldersFirst", "starredFirst", "reset"} {
		if !supplied[key] {
			if value, ok := defaults[key]; ok {
				values[key] = value
			} else {
				delete(values, key)
			}
		}
	}
}
