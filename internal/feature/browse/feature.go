package browse

import "xggit/internal/feature"

// Available admits the commands of a window that is open or can be opened for
// the draft in the catalog.
const Available feature.AvailabilityID = "repository-browse"

const command = "repo.browse"

const stateContract feature.StateID = "repository-browser"

// Feature is everything the browser adds to the application.
func Feature() feature.Feature[Host] {
	text := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string"}
	}
	return feature.Feature[Host]{
		Name: "browse",
		States: []feature.StateContract{{
			ID: string(stateContract), Owners: []string{"application-settings", "current-run"},
			Fields:      []string{"repositoryBrowser", "catalog"},
			Default:     "关闭；直接打开时从本地开始，管理选择沿原草稿来源；名称升序、无过滤、隐藏点目录，默认无历史",
			Save:        "成功读取的目录按来源保存；确认管理选择只填写原草稿，草稿沿管理面板保存",
			SaveFailure: "读取失败保留同一来源上次目录；历史保存失败保留当前目录与原历史；过期草稿不提交",
			Restore:     "重启加载历史及原管理草稿，浏览面板默认关闭，不重放目录读取或选择",
		}},
		Rules: []feature.Rule[Host]{{ID: Available, Unavailable: unavailable}},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "repo.browse", Title: "浏览仓库目录", Action: "open-repository", Parameters: []feature.Parameter{
					{Name: "mode", Title: "浏览操作", Type: "string", Required: true, Enum: []string{"close", "source", "address", "go", "up", "home", "refresh", "enter", "filter", "hidden", "select", "sort", "history", "catalog", "choose"}},
					text("repository", "仓库条目 ID 或 new"), text("target", "连接、目录或排序方式"), text("path", "仓库目录"), text("value", "输入内容"),
					{Name: "enabled", Title: "显示隐藏文件夹", Type: "boolean"}, text("projectionToken", "仓库浏览窗口版本"),
				},
				Admission: feature.AdmitResolved, Availability: Available, State: stateContract, Result: feature.ResultAuxiliary, Async: true,
			}, prepare),
		},
	}
}
