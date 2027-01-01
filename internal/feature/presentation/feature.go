// Package presentation prepares display settings, search input and page layout.
package presentation

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/preferences"
)

const statePageListReading feature.StateID = "page-list-reading"
const stateEditor feature.StateID = "editor-options"

// Host installs an edit under the live reading execution. The settings, page,
// search and layout owners each keep their own state.
type Host interface {
	feature.Host
	AllowsInput() bool
	ListBlocked() string
	Configure(EditorRequest) (feature.Intent[Host], error)
	Resize(ResizeRequest) (feature.Intent[Host], error)
	Reset(cmdexec.Address) (feature.Intent[Host], error)
	Show(PanelRequest) (feature.Intent[Host], error)
	Input(InputRequest) (feature.Intent[Host], error)
	Top(cmdexec.Address) (feature.Intent[Host], error)
}

func Feature() feature.Feature[Host] {
	return feature.Feature[Host]{
		Name: "presentation",
		States: []feature.StateContract{{ID: string(stateEditor), Owners: []string{"application-settings", "page"}, Fields: []string{"repositories.pages.effectiveOptions", "settingsForm"},
			Default: "新页从应用偏好取得阅读选项，已有页沿用原值", Save: "defaults 进入应用设置，page 只保存到该页的工作区阅读选项",
			SaveFailure: "保存偏好失败不安装新默认值，工作区写失败保留上一快照", Restore: "分别安装默认值和页内值，保留显式关闭的选项，不重放编辑"}},

		Rules: []feature.Rule[Host]{{ID: feature.AvailablePresentation, Unavailable: unavailable}},
		Commands: []feature.Command[Host]{feature.NewCommand(feature.Definition{
			ID: "editor.configure", Outcomes: feature.Publishes("reading.presentation.applied"), Target: feature.TargetPolicy{WhenPage: feature.ByPageScope}, Exports: feature.PageExports(),
			Title:            "代码显示设置",
			Action:           "layout",
			Parameters:       []feature.Parameter{{Name: "scope", Title: "作用范围", Type: "string", Required: true, Enum: []string{"page", "defaults"}}, {Name: "repository", Title: "仓库身份", Type: "string"}, {Name: "page", Title: "页面 ID", Type: "string"}, {Name: "context", Title: "默认 Diff 上下文", Type: "string", Enum: preferences.DiffContexts}, {Name: "whitespace", Title: "显示不可见字符", Type: "boolean"}, {Name: "tabWidth", Title: "Tab 宽度", Type: "string", Enum: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14", "15", "16"}}, {Name: "columns", Title: "Diff 列数", Type: "string", Enum: []string{"1", "2"}}, {Name: "wrap", Title: "自动换行", Type: "boolean"}, {Name: "wrapEditor", Title: "换行视图", Type: "string", Enum: []string{"diff", "source"}}},
			Candidate:        true,
			CheckTypes:       true,
			CheckTargetFirst: true,
			Admission:        feature.AdmitResolved,
			Availability:     feature.AvailableBase,
			State:            stateEditor,
			Result:           feature.ResultReading,
		}, configure),
			feature.NewCommand(feature.Definition{
				ID: "layout.resize", Outcomes: feature.Publishes("reading.presentation.applied"), Target: feature.TargetPolicy{Page: feature.CurrentIfOmitted, WhenPage: resizePage}, Exports: feature.PageExports(),
				Title:            "设置分隔区域尺寸",
				Action:           "layout",
				Parameters:       []feature.Parameter{{Name: "panel", Title: "区域", Type: "string", Required: true, Enum: []string{"sidebar", "history", "files", "search-results", "diff-sides", "commit-info"}}, {Name: "value", Title: "尺寸或百分比", Type: "string", Required: true}, {Name: "repository", Title: "仓库身份", Type: "string"}, {Name: "page", Title: "页面 ID", Type: "string"}},
				Candidate:        true,
				CheckTypes:       true,
				CheckTargetFirst: true,
				Admission:        feature.AdmitResolved,
				Availability:     feature.AvailableBase,
				State:            feature.StateWorkspace,
				Result:           feature.ResultReading,
			}, resize),
			feature.NewCommand(feature.Definition{
				ID: "layout.reset", Target: feature.TargetPolicy{Interrupt: feature.WithinPage}, Outcomes: feature.Publishes("reading.presentation.applied"),
				Title:            "恢复此类标签的默认布局",
				Action:           "layout",
				Parameters:       []feature.Parameter{{Name: "repository", Title: "仓库身份", Type: "string", Required: true}, {Name: "page", Title: "页面 ID", Type: "string", Required: true}},
				Needs:            feature.NeedsPage,
				Candidate:        true,
				CheckTypes:       true,
				CheckTargetFirst: true,
				Admission:        feature.AdmitExplicitOwner,
				Availability:     feature.AvailableBase,
				State:            feature.StateTabLayout,
				Result:           feature.ResultReading,
			}, reset),
			feature.NewCommand(feature.Definition{
				ID: "layout.panel", Outcomes: feature.Publishes("reading.presentation.applied"), Target: feature.TargetPolicy{WhenPage: PanelNeedsPage}, Exports: feature.PageExports(),
				Title:            "面板显隐",
				Action:           "layout",
				Parameters:       []feature.Parameter{{Name: "panel", Title: "面板", Type: "string", Required: true, Enum: []string{"sidebar", "details", "files", "filters", "conditions", "commit-info", "search-records", "comparison-items", "comparison-compact", "comparison-metadata", "comparison-history", "comparison-common", "comparison-file-history"}}, {Name: "visible", Title: "显示", Type: "boolean", Required: true}, {Name: "repository", Title: "仓库 ID", Type: "string"}, {Name: "page", Title: "页面 ID", Type: "string"}},
				Candidate:        true,
				CheckTypes:       true,
				CheckTargetFirst: true,
				Admission:        feature.AdmitResolved,
				Availability:     feature.AvailableBase,
				State:            feature.StateWorkspace,
				Result:           feature.ResultReading,
			}, showPanel),
			feature.NewCommand(feature.Definition{
				ID: "search.input", Target: feature.TargetPolicy{Interrupt: feature.WithinPage}, Outcomes: feature.Publishes("reading.presentation.applied", "reading.navigation.requested"),
				Title:            "编辑搜索输入",
				Action:           "layout",
				Parameters:       []feature.Parameter{{Name: "target", Title: "输入字段或条件键", Type: "string"}, {Name: "query", Title: "输入内容", Type: "string"}, {Name: "kind", Title: "搜索类型", Type: "string", Enum: []string{"commit", "message", "author", "committer", "pickaxe", "ref", "code", "hash", "branch", "path", "date"}}, {Name: "regexp", Title: "正则表达式", Type: "boolean"}, {Name: "repository", Title: "仓库 ID", Type: "string"}, {Name: "page", Title: "页面 ID", Type: "string", Required: true}},
				Needs:            feature.NeedsPage,
				Candidate:        true,
				CheckTypes:       true,
				CheckTargetFirst: true,
				Admission:        feature.AdmitResolved,
				Availability:     feature.AvailablePresentation,
				State:            feature.StateHistory,
				Result:           feature.ResultReading,
			}, editInput),
			feature.NewCommand(feature.Definition{
				ID: "page.top", Outcomes: feature.Publishes("reading.presentation.applied"),
				Title:            "滚动到页面列表顶部",
				Action:           "layout",
				Parameters:       []feature.Parameter{{Name: "repository", Title: "仓库 ID", Type: "string"}, {Name: "page", Title: "页面 ID", Type: "string", Required: true}},
				Needs:            feature.NeedsPage,
				Candidate:        true,
				CheckTypes:       true,
				CheckTargetFirst: true,
				Admission:        feature.AdmitResolved,
				Availability:     feature.AvailablePresentation,
				State:            statePageListReading,
				Result:           feature.ResultReading,
			}, listTop)},
	}
}
func unavailable(h Host, q feature.Question) string {
	switch q.Command {
	case "search.input":
		if !h.AllowsInput() {
			return "当前页面没有搜索输入"
		}
	case "page.top":
		return h.ListBlocked()
	}
	return ""
}
func configure(h Host, r EditorRequest) (feature.Intent[Host], error) {
	if r.Scope == "page" && r.Page == "" {
		return nil, fmt.Errorf("本页显示设置需要明确页面 ID")
	}
	return h.Configure(r)
}
func resizePage(panel, _, _ string) bool                              { return Shared(panel) }
func resize(h Host, r ResizeRequest) (feature.Intent[Host], error)    { return h.Resize(r) }
func reset(h Host, r cmdexec.Address) (feature.Intent[Host], error)   { return h.Reset(r) }
func showPanel(h Host, r PanelRequest) (feature.Intent[Host], error)  { return h.Show(r) }
func editInput(h Host, r InputRequest) (feature.Intent[Host], error)  { return h.Input(r) }
func listTop(h Host, r cmdexec.Address) (feature.Intent[Host], error) { return h.Top(r) }
