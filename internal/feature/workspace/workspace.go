// Package workspace coordinates tab order, restoration and checkpoints.
package workspace

import (
	"xggit/internal/feature"
)

const (
	UndoClosePage      feature.Undo           = "close-page"
	availablePageClose feature.AvailabilityID = "page-close"
	availableRepoClose feature.AvailabilityID = "repository-close"
)

// Host resolves repository identities and binds the chosen action to a live
// execution. The page index always refers to the repository in front.
type Host interface {
	feature.Host
	PageRange() (index, count int)
	Coordinate(Change) (feature.Intent[Host], error)
}

func Feature() feature.Feature[Host] {
	text := func(name, title string, required bool) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: required}
	}
	return feature.Feature[Host]{
		Name:     "workspace",
		States:   []feature.StateContract{{ID: string(feature.StateWorkspace), Owners: []string{"repository", "page", "file", "current-run"}, Fields: []string{"repositories", "activeRepository", "activePage", "panels"}, Default: "newPage/新仓库默认页与空集合；既有现场优先", Save: "原workspace v2/catalog/最近记录；草稿和阅读独立捕获", SaveFailure: "旧有效快照保留，原根实际前缀及失败可查询", Restore: "独立快照安装后必要只读重建；不重放创建/关闭/切换/焦点"}},
		Inverses: []feature.Inverse{ClosedPage{}},
		Policies: []feature.UndoPolicy{{ID: UndoClosePage, Kinds: []string{"close-page"}, Condition: "可恢复的非主历史页面实际关闭后"}},
		Rules: []feature.Rule[Host]{
			{ID: availableRepoClose, AllowUnavailable: true, Unavailable: func(Host, feature.Question) string { return "" }},
			{ID: availablePageClose, AllowUnavailable: true, Unavailable: pageCloseReason},
		},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{ID: "repo.close", Outcomes: feature.Publishes("repository.closed").ChangesRepository(), Title: "关闭当前仓库", Action: "close-repository", Parameters: []feature.Parameter{text("repository", "仓库身份", false)}, Needs: feature.NeedsRepository, Candidate: true, PageForm: true, FrontOnly: true, Admission: feature.AdmitResolved, Availability: availableRepoClose, State: feature.StateWorkspace, Result: feature.ResultRepository}, closeRepository),
			feature.NewCommand(feature.Definition{ID: "repo.activate", Outcomes: feature.Publishes("repository.activated").Reads().ChangesRepository(), ActivityVisit: true, Title: "切换仓库", Action: "switch-repository", Parameters: []feature.Parameter{text("repository", "仓库身份", true)}, Candidate: true, PageForm: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateWorkspace, Result: feature.ResultRepository}, activateRepository),
			feature.NewCommand(feature.Definition{ID: "page.activate", Outcomes: feature.Publishes("page.activated").Reads(), ActivityVisit: true, Title: "切换页面", Action: "switch-page", Parameters: []feature.Parameter{text("page", "页面 ID", true)}, Candidate: true, PageForm: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateWorkspace, Result: feature.ResultRepository}, activatePage),
			feature.NewCommand(feature.Definition{ID: "page.close", Outcomes: feature.Publishes("page.closed"), Sequence: feature.Grouped, Title: "关闭页面", Action: "close-page", Parameters: []feature.Parameter{text("page", "页面 ID", false), text("repository", "仓库身份", false), {Name: "mode", Title: "关闭范围", Type: "string", Enum: []string{"others", "left", "right"}}}, Needs: feature.NeedsPage, Candidate: true, PageForm: true, FrontOnly: true, Admission: feature.AdmitResolved, Availability: availablePageClose, State: feature.StateWorkspace, Result: feature.ResultRepository, Undo: UndoClosePage}, closePage),
		},
	}
}

type repositoryRequest struct {
	Repository string `json:"repository"`
}
type pageRequest struct {
	Page string `json:"page"`
}
type CloseRequest struct {
	Page       string `json:"page,omitempty"`
	Repository string `json:"repository,omitempty"`
	Mode       string `json:"mode,omitempty"`
}

func closeRepository(h Host, v repositoryRequest) (feature.Intent[Host], error) {
	return h.Coordinate(Change{Action: CloseRepository, Repository: v.Repository})
}
func activateRepository(h Host, v repositoryRequest) (feature.Intent[Host], error) {
	return h.Coordinate(Change{Action: ActivateRepository, Repository: v.Repository})
}
func activatePage(h Host, v pageRequest) (feature.Intent[Host], error) {
	return h.Coordinate(Change{Action: ActivatePage, Page: v.Page})
}
func closePage(h Host, v CloseRequest) (feature.Intent[Host], error) {
	return h.Coordinate(Change{Action: ClosePage, Page: v.Page, Repository: v.Repository, Mode: v.Mode})
}
func pageCloseReason(h Host, q feature.Question) string {
	args, _ := feature.Decode[CloseRequest](q.Arguments)
	index, count := h.PageRange()
	return CloseReason(index, count, args.Mode)
}
