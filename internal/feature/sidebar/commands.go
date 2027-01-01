package sidebar

import (
	"errors"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
)

const availableModal feature.AvailabilityID = "workspace-modal"

type Navigate struct {
	Direction       string `json:"direction"`
	Target          string `json:"target,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

type Expand struct {
	Tree            string                    `json:"tree"`
	Expanded        *bool                     `json:"expanded,omitempty"`
	TreeChanges     []cmdexec.DirectoryChange `json:"treeChanges,omitempty"`
	Mode            string                    `json:"mode,omitempty"`
	Target          string                    `json:"target,omitempty"`
	Recursive       *bool                     `json:"recursive,omitempty"`
	Repository      string                    `json:"repository,omitempty"`
	Page            string                    `json:"page,omitempty"`
	ProjectionToken string                    `json:"projectionToken,omitempty"`
}

func navigationCommand() feature.Command[Host] {
	return feature.NewCommand(feature.Definition{
		ID: "sidebar.navigate", Outcomes: feature.Publishes("sidebar.cursor.applied", "sidebar.expansion.applied").And(feature.OpenPage(), feature.OpenTag(), feature.LocateCommit()), ActivityVisit: true, Target: feature.TargetPolicy{Page: feature.NamedPage}, Exports: feature.HistoryExports(), Title: "侧栏键盘导航", Action: "focus",
		Parameters: []feature.Parameter{
			{Name: "direction", Title: "导航方式", Type: "string", Required: true, Enum: []string{"next", "previous", "open", "close", "activate"}},
			{Name: "target", Title: "侧栏条目 ID", Type: "string"},
			{Name: "repository", Title: "仓库身份", Type: "string"},
			{Name: "page", Title: "页面 ID", Type: "string"},
			{Name: "projectionToken", Title: "侧栏视图版本", Type: "string"},
		},
		Needs: feature.NeedsRepository, FrontOnly: true, Admission: feature.AdmitForeground, Availability: availableModal,
		State: feature.StateWorkspace, Result: feature.ResultRepository,
	}, prepareNavigate)
}

func expansionCommand() feature.Command[Host] {
	return feature.NewCommand(feature.Definition{
		ID: "tree.expand", Outcomes: feature.Publishes("directory.expansion.applied", "directory.metadata.failed", "directory.metadata.loaded", "sidebar.cursor.applied", "sidebar.expansion.applied").Reads(), Target: feature.TargetPolicy{Page: feature.NamedPage}, Exports: feature.FileExports(), Title: "展开或折叠目录", Action: "layout",
		Parameters: []feature.Parameter{
			{Name: "tree", Title: "目录区域", Type: "string", Required: true, Enum: []string{"sidebar", "files"}},
			{Name: "expanded", Title: "展开", Type: "boolean"},
			{Name: "treeChanges", Title: "文件目录批量意图", Type: "object[]", Fields: []feature.Parameter{{From: feature.FromPath, Name: "target", Title: "目录路径", Type: "string", Required: true},
				{Name: "expanded", Title: "展开", Type: "boolean", Required: true},
				{Name: "recursive", Title: "包括已知子目录", Type: "boolean"}}},
			{Name: "mode", Title: "目录展开范围", Type: "string", Enum: []string{"all", "loaded"}},
			{From: feature.FromPath, Name: "target", Title: "目录路径或侧栏条目 ID", Type: "string"},
			{Name: "recursive", Title: "包括已知子目录", Type: "boolean"},
			{Name: "repository", Title: "仓库 ID", Type: "string"},
			{Name: "page", Title: "页面 ID", Type: "string"},
			{Name: "projectionToken", Title: "目录视图版本", Type: "string"},
		},
		Needs: feature.NeedsRepository, FrontOnly: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase,
		State: feature.StateWorkspace, Result: feature.ResultReading, CheckTypes: true,
	}, prepareExpand)
}
func prepareNavigate(h Host, args Navigate) (feature.Intent[Host], error) { return h.Navigate(args) }
func prepareExpand(h Host, args Expand) (feature.Intent[Host], error) {
	if args.Tree != "sidebar" && args.Tree != "files" {
		return nil, errors.New("missing tree target contract")
	}
	return h.Expand(args)
}
