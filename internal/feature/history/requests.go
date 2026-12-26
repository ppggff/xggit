package history

import "xggit/internal/feature"

type FoldRequest struct {
	Mode            string `json:"mode,omitempty"`
	Target          string `json:"target,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}
type Owner struct {
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}
type LocateRequest struct {
	Target     string `json:"target,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Worktree   string `json:"worktree,omitempty"`
	Revision   string `json:"revision,omitempty"`
}
type SearchRequest struct {
	Mode       string  `json:"mode,omitempty"`
	Target     string  `json:"target,omitempty"`
	Scope      string  `json:"scope,omitempty"`
	Join       string  `json:"join,omitempty"`
	Query      *string `json:"query,omitempty"`
	Kind       string  `json:"kind,omitempty"`
	Regexp     *bool   `json:"regexp,omitempty"`
	Repository string  `json:"repository,omitempty"`
	Page       string  `json:"page,omitempty"`
}
type BackgroundRequest struct {
	Mode       string `json:"mode,omitempty"`
	Generation string `json:"generation,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}
type FindRequest struct {
	Mode       string  `json:"mode,omitempty"`
	Target     string  `json:"target,omitempty"`
	Scope      string  `json:"scope,omitempty"`
	Join       string  `json:"join,omitempty"`
	Kind       string  `json:"kind,omitempty"`
	Regexp     *bool   `json:"regexp,omitempty"`
	Query      *string `json:"query,omitempty"`
	Direction  string  `json:"direction,omitempty"`
	Repository string  `json:"repository,omitempty"`
	Page       string  `json:"page,omitempty"`
}
type FilterRequest struct {
	Path       string `json:"path,omitempty"`
	Since      string `json:"since,omitempty"`
	Until      string `json:"until,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}
type ScopeRequest struct {
	Mode       string `json:"mode,omitempty"`
	Target     string `json:"target,omitempty"`
	Enabled    *bool  `json:"enabled,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}
type OrderRequest struct {
	Sort       string `json:"sort,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}
type LoadRequest struct {
	Mode       string `json:"mode,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}
type TargetRequest struct {
	Target     string `json:"target,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}
type Empty struct {
}
type StepRequest struct {
	Direction       string `json:"direction,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
	SelectionToken  string `json:"selectionToken,omitempty"`
}
type FileRequest struct {
	OnlyFile   *bool  `json:"onlyFile,omitempty"`
	Follow     *bool  `json:"follow,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}
type IdentityRequest struct {
	Kind       string  `json:"kind,omitempty"`
	Query      *string `json:"query,omitempty"`
	Target     string  `json:"target,omitempty"`
	Name       string  `json:"name,omitempty"`
	Mode       string  `json:"mode,omitempty"`
	Repository string  `json:"repository,omitempty"`
	Page       string  `json:"page,omitempty"`
}

// Plan is a typed request for the shared page coordinator. A history
// command chooses exactly one source and action before reaching the host.
type Plan struct {
	Command         string
	Mode            string
	Target          string
	Repository      string
	Page            string
	ProjectionToken string
	Worktree        string
	Revision        string
	Scope           string
	Join            string
	Query           *string
	Kind            string
	Regexp          *bool
	Generation      string
	Direction       string
	Path            string
	Since           string
	Until           string
	Enabled         *bool
	Sort            string
	SelectionToken  string
	OnlyFile        *bool
	Follow          *bool
	Name            string
	Columns         *feature.ColumnsRequest
}

func (v FoldRequest) plan() Plan {
	return Plan{Mode: v.Mode, Target: v.Target, Repository: v.Repository, Page: v.Page, ProjectionToken: v.ProjectionToken}
}
func (v Owner) plan() Plan { return Plan{Repository: v.Repository, Page: v.Page} }
func (v LocateRequest) plan() Plan {
	return Plan{Target: v.Target, Repository: v.Repository, Page: v.Page, Worktree: v.Worktree, Revision: v.Revision}
}
func (v SearchRequest) plan() Plan {
	return Plan{Mode: v.Mode, Target: v.Target, Scope: v.Scope, Join: v.Join, Query: v.Query, Kind: v.Kind, Regexp: v.Regexp, Repository: v.Repository, Page: v.Page}
}
func (v BackgroundRequest) plan() Plan {
	return Plan{Mode: v.Mode, Generation: v.Generation, Repository: v.Repository, Page: v.Page}
}
func (v FindRequest) plan() Plan {
	return Plan{Mode: v.Mode, Target: v.Target, Scope: v.Scope, Join: v.Join, Kind: v.Kind, Regexp: v.Regexp, Query: v.Query, Direction: v.Direction, Repository: v.Repository, Page: v.Page}
}
func (v FilterRequest) plan() Plan {
	return Plan{Path: v.Path, Since: v.Since, Until: v.Until, Repository: v.Repository, Page: v.Page}
}
func (v ScopeRequest) plan() Plan {
	return Plan{Mode: v.Mode, Target: v.Target, Enabled: v.Enabled, Repository: v.Repository, Page: v.Page}
}
func (v OrderRequest) plan() Plan { return Plan{Sort: v.Sort, Repository: v.Repository, Page: v.Page} }
func (v LoadRequest) plan() Plan  { return Plan{Mode: v.Mode, Repository: v.Repository, Page: v.Page} }
func (v TargetRequest) plan() Plan {
	return Plan{Target: v.Target, Repository: v.Repository, Page: v.Page}
}
func (v Empty) plan() Plan { return Plan{} }
func (v StepRequest) plan() Plan {
	return Plan{Direction: v.Direction, Repository: v.Repository, Page: v.Page, ProjectionToken: v.ProjectionToken, SelectionToken: v.SelectionToken}
}
func (v FileRequest) plan() Plan {
	return Plan{OnlyFile: v.OnlyFile, Follow: v.Follow, Repository: v.Repository, Page: v.Page}
}
func (v IdentityRequest) plan() Plan {
	return Plan{Kind: v.Kind, Query: v.Query, Target: v.Target, Name: v.Name, Mode: v.Mode, Repository: v.Repository, Page: v.Page}
}
func prepareHistoryFold(h Host, v FoldRequest) (feature.Intent[Host], error) {
	p := v.plan()
	p.Command = "history.fold"
	return h.Coordinate(p)
}
func prepareHistoryLatest(h Host, v Owner) (feature.Intent[Host], error) {
	p := v.plan()
	p.Command = "history.latest"
	return h.Coordinate(p)
}
func prepareHistoryLocate(h Host, v LocateRequest) (feature.Intent[Host], error) {
	p := v.plan()
	p.Command = "history.locate"
	return h.Coordinate(p)
}
func prepareHistorySearch(h Host, v SearchRequest) (feature.Intent[Host], error) {
	p := v.plan()
	if err := p.ValidateEdit(); err != nil {
		return nil, err
	}
	p.Command = "history.search"
	return h.Coordinate(p)
}
func prepareHistoryBackground(h Host, v BackgroundRequest) (feature.Intent[Host], error) {
	p := v.plan()
	p.Command = "history.background"
	return h.Coordinate(p)
}
func prepareHistoryFind(h Host, v FindRequest) (feature.Intent[Host], error) {
	p := v.plan()
	p.Command = "history.find"
	return h.Coordinate(p)
}
func prepareHistoryFilterAdd(h Host, v FilterRequest) (feature.Intent[Host], error) {
	p := v.plan()
	p.Command = "history.filter.add"
	return h.Coordinate(p)
}
func prepareHistoryFiltersClear(h Host, v Owner) (feature.Intent[Host], error) {
	p := v.plan()
	p.Command = "history.filters.clear"
	return h.Coordinate(p)
}
func prepareHistoryScope(h Host, v ScopeRequest) (feature.Intent[Host], error) {
	p := v.plan()
	p.Command = "history.scope"
	return h.Coordinate(p)
}
func prepareHistoryOrder(h Host, v OrderRequest) (feature.Intent[Host], error) {
	p := v.plan()
	p.Command = "history.order"
	return h.Coordinate(p)
}
func prepareHistoryLoad(h Host, v LoadRequest) (feature.Intent[Host], error) {
	p := v.plan()
	p.Command = "history.load"
	return h.Coordinate(p)
}
func prepareHistoryConditionRemove(h Host, v TargetRequest) (feature.Intent[Host], error) {
	p := v.plan()
	p.Command = "history.condition.remove"
	return h.Coordinate(p)
}
func prepareHistoryMain(h Host, v Empty) (feature.Intent[Host], error) {
	p := v.plan()
	p.Command = "history.main"
	return h.Coordinate(p)
}
func prepareSearchNavigate(h Host, v StepRequest) (feature.Intent[Host], error) {
	p := v.plan()
	p.Command = "search.navigate"
	return h.Coordinate(p)
}
func prepareFileHistoryConfigure(h Host, v FileRequest) (feature.Intent[Host], error) {
	p := v.plan()
	p.Command = "file.history.configure"
	return h.Coordinate(p)
}
func prepareHistoryRelatedOpen(h Host, v TargetRequest) (feature.Intent[Host], error) {
	p := v.plan()
	p.Command = "history.related.open"
	return h.Coordinate(p)
}
func prepareIdentitySearch(h Host, v IdentityRequest) (feature.Intent[Host], error) {
	p := v.plan()
	p.Command = "identity.search"
	return h.Coordinate(p)
}
func arrange(h Host, v feature.ColumnsRequest) (feature.Intent[Host], error) {
	return h.Coordinate(Plan{Command: "history.columns", Repository: v.Repository, Page: v.Page, Columns: &v})
}
