package navigator

import (
	"xggit/internal/feature"
)

const (
	StateID feature.StateID        = "navigator"
	back    feature.AvailabilityID = "back"
	forward feature.AvailabilityID = "forward"
)

// Host binds repository navigation to the live reading lifecycle and a
// panel change to the existing coordinated window submission.
type Host interface {
	feature.Host
	Panel(Request) (feature.Intent[Host], error)
	CanStep(int) bool
	Visit(command, repository, target string) (feature.Intent[Host], error)
}

type Recent struct {
	Target     string `json:"target"`
	Repository string `json:"repository,omitempty"`
}

func Feature() feature.Feature[Host] {
	text := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string"}
	}
	token := text("projectionToken", "跳转候选版本")
	return feature.Feature[Host]{
		Name:   "navigator",
		States: []feature.StateContract{{ID: string(StateID), Owners: []string{"application-settings", "repository", "current-run"}, Fields: []string{"navigator", "repositories"}, Default: "空输入/当前选择与defaults()的最近项限制", Save: "原workspace面板输入/阅读；settings最近/搜索记录只消费实际事实", SaveFailure: "保当前实际前缀及旧有效磁盘，报告失败", Restore: "只装面板/最近记录，不激活结果或推进轨迹"}},
		Parts:  []feature.Part{feature.NewPart("AppSavedPanels", Restore)},
		Rules: []feature.Rule[Host]{
			{ID: back, Unavailable: func(h Host, _ feature.Question) string {
				if !h.CanStep(-1) {
					return "没有可返回的位置"
				}
				return ""
			}},
			{ID: forward, Unavailable: func(h Host, _ feature.Question) string {
				if !h.CanStep(1) {
					return "没有可前进的位置"
				}
				return ""
			}},
		},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "navigation.open", Windows: feature.ShowNavigator, Outcomes: feature.Publishes("panel.opened", "navigator.focus.requested"), Title: "快速跳转", Action: "open-panel",
				Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: StateID, Result: feature.ResultAuxiliary,
			}, prepareOpen),
			feature.NewCommand(feature.Definition{
				ID: "navigation.input", Outcomes: feature.Publishes("navigator.input.applied"), Title: "编辑快速跳转", Action: "navigator-input",
				Parameters: []feature.Parameter{text("query", "跳转输入"), {Name: "category", Title: "跳转类型", Type: "string", Enum: CategoryIDs()}, token},
				Admission:  feature.AdmitResolved, Availability: feature.AvailableBase, State: StateID, Result: feature.ResultAuxiliary,
			}, prepareInput),
			feature.NewCommand(feature.Definition{
				ID: "navigation.select", Outcomes: feature.Publishes("navigator.selection.applied"), Title: "选择跳转候选", Action: "navigator-select",
				Parameters: []feature.Parameter{text("target", "跳转候选 ID"), {Name: "direction", Title: "移动方向", Type: "string", Enum: []string{"next", "previous"}}, token},
				Admission:  feature.AdmitResolved, Availability: feature.AvailableBase, State: StateID, Result: feature.ResultAuxiliary,
			}, prepareSelection),
			feature.NewCommand(feature.Definition{
				ID: "navigation.back", Outcomes: feature.Publishes("navigation.applied").And(feature.RestorePage()), Target: feature.TargetPolicy{Page: feature.NoPageAddress}, Title: "后退", Action: "navigate-history", Needs: feature.NeedsPage, Async: true, Candidate: true,
				Admission: feature.AdmitExplicitOwner, Availability: back, State: feature.StateWorkspace, Result: feature.ResultRepository,
			}, prepareBack),
			feature.NewCommand(feature.Definition{
				ID: "navigation.forward", Outcomes: feature.Publishes("navigation.applied").And(feature.RestorePage()), Target: feature.TargetPolicy{Page: feature.NoPageAddress}, Title: "前进", Action: "navigate-history", Needs: feature.NeedsPage, Async: true, Candidate: true,
				Admission: feature.AdmitExplicitOwner, Availability: forward, State: feature.StateWorkspace, Result: feature.ResultRepository,
			}, prepareForward),
			feature.NewCommand(feature.Definition{
				ID: "navigation.recent.open", Outcomes: feature.Publishes("page.activated", "page.rebuilt").And(feature.RestorePage()), ActivityVisit: true, Target: feature.TargetPolicy{Page: feature.NoPageAddress}, Sequence: feature.Standalone, Exports: feature.FileExports(), Title: "重新打开最近页面", Action: "open-file", Needs: feature.NeedsRepository, FrontOnly: true, Async: true, Candidate: true,
				Admission: feature.AdmitExplicitOwner, Availability: feature.AvailableBase, State: feature.StateWorkspace, Result: feature.ResultRepository,
				Parameters: []feature.Parameter{{Name: "target", Title: "最近页面 ID", Type: "string", Required: true}, text("repository", "仓库身份")},
			}, prepareRecent),
		},
	}
}

func prepareOpen(h Host, _ struct{}) (feature.Intent[Host], error) {
	return h.Panel(Request{Open: true})
}
func prepareInput(h Host, args Input) (feature.Intent[Host], error) {
	return h.Panel(Request{Input: args})
}
func prepareSelection(h Host, args Selection) (feature.Intent[Host], error) {
	return h.Panel(Request{Input: Input{ProjectionToken: args.ProjectionToken}, Select: true, Target: args.Target, Direction: args.Direction})
}
func prepareBack(h Host, _ struct{}) (feature.Intent[Host], error) {
	return h.Visit("navigation.back", "", "")
}
func prepareForward(h Host, _ struct{}) (feature.Intent[Host], error) {
	return h.Visit("navigation.forward", "", "")
}
func prepareRecent(h Host, args Recent) (feature.Intent[Host], error) {
	return h.Visit("navigation.recent.open", args.Repository, args.Target)
}
