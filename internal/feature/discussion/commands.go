package discussion

import (
	"slices"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
)

const StateID feature.StateID = "collaboration"

var contract = feature.StateContract{ID: "collaboration", Owners: []string{"repository", "page"}, Fields: []string{"collaboration"}, Default: "empty; AI grants disabled", Save: "atomic collaboration shard index and page view workspace", SaveFailure: "previous data and draft retained", Restore: "install saved data; never replay commands"}

func Feature() feature.Feature[Host] {
	str := func(n, t string) feature.Parameter { return feature.Parameter{Name: n, Title: t, Type: "string"} }
	params := []feature.Parameter{{Name: "anchor", Title: "评论定位", Type: "object", Fields: []feature.Parameter{str("kind", "类型"), str("oid", "提交"), str("source", "来源"), str("todo", "Todo"), str("old", "旧版本"), str("new", "新版本"), str("path", "文件"), str("side", "侧"), str("worktree", "工作区位置"), str("context", "原文指纹"), {Name: "line", Title: "起始行", Type: "integer"}, {Name: "endLine", Title: "结束行", Type: "integer"}}}, str("parent", "父评论ID"), str("cursor", "分页游标"), {Name: "limit", Title: "页大小", Type: "integer"}, str("repository", "仓库身份"), str("page", "页面ID"), str("target", "目标ID"), str("title", "标题"), str("body", "正文"), str("status", "状态"), str("oid", "完整提交ID"), str("source", "来源ID"), str("kind", "目标类型"), str("draftId", "草稿ID"), str("requestId", "幂等请求ID"), {Name: "expectedRevision", Title: "预期版本", Type: "integer"}, {Name: "statusWrite", Title: "允许AI状态管理", Type: "boolean"}}
	fields := func(id string) []feature.Parameter {
		parameters := params
		if id == "todo.create" || id == "collaboration.draft" {
			parameters = append(parameters[:len(parameters):len(parameters)], str("todoType", "事项类型"))
		}
		if id == "todo.create" || id == "todo.update" {
			parameters = append(parameters[:len(parameters):len(parameters)], feature.Parameter{
				Name: "itemChanges", Title: "有序引用修改", Type: "object[]",
				Fields: []feature.Parameter{str("action", "动作"), str("id", "条目 ID"), str("note", "说明"),
					{Name: "position", Title: "新位置", Type: "integer"}, {Name: "item", Title: "已解析引用", Type: "object",
						Fields: []feature.Parameter{str("kind", "目标类型"), str("target", "目标 ID"), str("note", "说明")}}},
			})
		}
		if id == "todo.update" {
			parameters = append(parameters, feature.Parameter{Name: "markNumber", Title: "临时标记号", Type: "integer"}, str("viewToken", "标记现场"))
		}
		if id == "collaboration.view" {
			parameters = append(parameters, feature.Parameter{Name: "reading", Title: "评论阅读锚点", Type: "object", Fields: []feature.Parameter{
				str("rowKey", "可见行标识"), {Name: "ordinal", Title: "行顺序", Type: "integer"},
			}})
		}
		return parameters
	}
	return feature.Feature[Host]{Name: "discussion", States: []feature.StateContract{contract}, Parts: []feature.Part{feature.NewPart("AppSavedPage", Restore)}, Commands: []feature.Command[Host]{
		feature.NewCommand(feature.Definition{ID: "comment.locate", Title: "跳转评论原位置", Action: "new-search-tab", Needs: feature.NeedsPage, Candidate: true, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailableBase, State: feature.StateWorkspace, Result: feature.ResultRepository, Async: true, Parameters: []feature.Parameter{{Name: "target", Title: "统一列表条目 ID", Type: "string", Required: true}, str("repository", "仓库身份"), str("page", "页面 ID")}}, prepareLocate),
		feature.NewCommand(feature.Definition{ID: "todo.open", Title: "仓库 Todo 与讨论", Action: "new-search-tab", Needs: feature.NeedsPage, Candidate: true, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailableBase, State: feature.StateWorkspace, Result: feature.ResultRepository, Async: true, Parameters: []feature.Parameter{str("target", "事项ID"), str("mode", "new 或留空复用"), str("repository", "仓库身份"), str("page", "页面 ID")}}, prepareOpen),
		feature.NewCommand(feature.Definition{ID: "todo.item.open", Title: "打开 Todo 引用", Action: "new-search-tab", Needs: feature.NeedsPage, FrontOnly: true, Candidate: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateWorkspace, Result: feature.ResultRepository, Async: true, Parameters: []feature.Parameter{str("repository", "仓库身份"), {Name: "page", Title: "来源页", Type: "string", Required: true}, {Name: "source", Title: "所属 Todo", Type: "string", Required: true}, {Name: "target", Title: "引用条目 ID", Type: "string", Required: true}, {Name: "revision", Title: "事项修订", Type: "string", Required: true}}}, prepareItem),
		feature.NewQuery(feature.Definition{QueryArgumentError: "无效查询参数", ID: "todo.list", Title: "查询仓库 Todo", Action: "collaboration", Parameters: fields("todo.list"), Admission: feature.AdmitResolved, Availability: feature.AvailableObservation}, queryTodoList),
		feature.NewQuery(feature.Definition{QueryArgumentError: "无效查询参数", ID: "todo.get", Title: "读取 Todo", Action: "collaboration", Parameters: fields("todo.get"), Admission: feature.AdmitResolved, Availability: feature.AvailableObservation}, queryTodoGet),
		feature.NewQuery(feature.Definition{QueryArgumentError: "无效查询参数", ID: "thread.list", Title: "查询讨论", Action: "collaboration", Parameters: fields("thread.list"), Admission: feature.AdmitResolved, Availability: feature.AvailableObservation}, queryThreadList),
		feature.NewQuery(feature.Definition{QueryArgumentError: "无效查询参数", ID: "thread.get", Title: "读取讨论", Action: "collaboration", Parameters: fields("thread.get"), Admission: feature.AdmitResolved, Availability: feature.AvailableObservation}, queryThreadGet),
		feature.NewCommand(feature.Definition{ID: "todo.create", Title: "创建待办事项", Action: "collaboration", Parameters: fields("todo.create"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareTodoCreate),
		feature.NewCommand(feature.Definition{ID: "todo.update", Title: "编辑待办事项", Action: "collaboration", Parameters: fields("todo.update"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareTodoUpdate),
		feature.NewCommand(feature.Definition{ID: "todo.status", Title: "设置事项状态", Action: "collaboration", Parameters: fields("todo.status"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareTodoStatus),
		feature.NewCommand(feature.Definition{ID: "todo.archive", Title: "归档事项", Action: "collaboration", Parameters: fields("todo.archive"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareTodoArchive),
		feature.NewCommand(feature.Definition{ID: "todo.restore", Title: "恢复事项", Action: "collaboration", Parameters: fields("todo.restore"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareTodoRestore),
		feature.NewCommand(feature.Definition{ID: "todo.create-from-thread", Title: "评论创建 Todo", Action: "collaboration", Parameters: fields("todo.create-from-thread"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareTodoCreateFromThread),
		feature.NewCommand(feature.Definition{ID: "thread.create", Title: "创建整体评论", Action: "collaboration", Parameters: fields("thread.create"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration, Async: true}, prepareThreadCreate),
		feature.NewCommand(feature.Definition{ID: "thread.resolve", Title: "解决讨论", Action: "collaboration", Parameters: fields("thread.resolve"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareThreadResolve),
		feature.NewCommand(feature.Definition{ID: "thread.reopen", Title: "重新打开讨论", Action: "collaboration", Parameters: fields("thread.reopen"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareThreadReopen),
		feature.NewCommand(feature.Definition{ID: "thread.delete", Title: "删除历史话题", Action: "collaboration", Parameters: fields("thread.delete"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration, Async: true}, prepareThreadDelete),
		feature.NewCommand(feature.Definition{ID: "comment.reply", Title: "回复评论", Action: "collaboration", Parameters: fields("comment.reply"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareCommentReply),
		feature.NewCommand(feature.Definition{ID: "comment.edit", Title: "编辑评论", Action: "collaboration", Parameters: fields("comment.edit"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareCommentEdit),
		feature.NewCommand(feature.Definition{ID: "comment.retract", Title: "撤回评论", Action: "collaboration", Parameters: fields("comment.retract"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareCommentRetract),
		feature.NewCommand(feature.Definition{ID: "comment.restore", Title: "恢复评论", Action: "collaboration", Parameters: fields("comment.restore"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareCommentRestore),
		feature.NewCommand(feature.Definition{ID: "collaboration.draft", Title: "保存讨论草稿", Action: "collaboration", Parameters: fields("collaboration.draft"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareCollaborationDraft),
		feature.NewCommand(feature.Definition{ID: "collaboration.draft.discard", Title: "丢弃讨论草稿", Action: "collaboration", Parameters: fields("collaboration.draft.discard"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareCollaborationDraftDiscard),
		feature.NewCommand(feature.Definition{ID: "collaboration.view", Title: "设置讨论页面视图", Action: "collaboration", Parameters: fields("collaboration.view"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration, Async: true}, prepareCollaborationView),
		feature.NewCommand(feature.Definition{ID: "collaboration.client", Title: "管理 AI 客户端", Action: "collaboration", Parameters: fields("collaboration.client"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Result: feature.ResultCollaboration}, prepareCollaborationClient),
		feature.NewCommand(feature.Definition{ID: "collaboration.management", Title: "选择协作管理对象", Action: "collaboration", Parameters: fields("collaboration.management"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Result: feature.ResultCollaboration}, prepareCollaborationManagement),
		feature.NewCommand(feature.Definition{ID: "collaboration.grant", Title: "授权 AI 访问仓库讨论", Action: "collaboration", Parameters: fields("collaboration.grant"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareCollaborationGrant),
		feature.NewCommand(feature.Definition{ID: "collaboration.revoke", Title: "撤销 AI 协作授权", Action: "collaboration", Parameters: fields("collaboration.revoke"), Admission: feature.AdmitResolved, ArgumentLimit: 256 << 10, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareCollaborationRevoke),
	}}
}
func queryTodoList(h Host, r collaboration.Request) (any, *cmdkernel.Error) {
	return h.Lookup("todo.list", r).Answer("todo.list", r)
}
func queryTodoGet(h Host, r collaboration.Request) (any, *cmdkernel.Error) {
	return h.Lookup("todo.get", r).Answer("todo.get", r)
}
func queryThreadList(h Host, r collaboration.Request) (any, *cmdkernel.Error) {
	return h.Lookup("thread.list", r).Answer("thread.list", r)
}
func queryThreadGet(h Host, r collaboration.Request) (any, *cmdkernel.Error) {
	return h.Lookup("thread.get", r).Answer("thread.get", r)
}
func prepareTodoCreate(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "todo.create", r)
}
func prepareTodoUpdate(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "todo.update", r)
}
func prepareTodoStatus(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "todo.status", r)
}
func prepareTodoArchive(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "todo.archive", r)
}
func prepareTodoRestore(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "todo.restore", r)
}
func prepareTodoCreateFromThread(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "todo.create-from-thread", r)
}
func prepareThreadCreate(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "thread.create", r)
}
func prepareThreadResolve(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "thread.resolve", r)
}
func prepareThreadReopen(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "thread.reopen", r)
}
func prepareThreadDelete(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "thread.delete", r)
}
func prepareCommentReply(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "comment.reply", r)
}
func prepareCommentEdit(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "comment.edit", r)
}
func prepareCommentRetract(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "comment.retract", r)
}
func prepareCommentRestore(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "comment.restore", r)
}
func prepareCollaborationDraft(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "collaboration.draft", r)
}
func prepareCollaborationDraftDiscard(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "collaboration.draft.discard", r)
}
func prepareCollaborationView(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "collaboration.view", r)
}
func prepareCollaborationClient(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "collaboration.client", r)
}
func prepareCollaborationManagement(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "collaboration.management", r)
}
func prepareCollaborationGrant(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "collaboration.grant", r)
}
func prepareCollaborationRevoke(h Host, r collaboration.Request) (feature.Intent[Host], error) {
	return prepare(h, "collaboration.revoke", r)
}

func prepare(h Host, id string, r collaboration.Request) (feature.Intent[Host], error) {
	v, err := Resolve(h, id, r)
	if err != nil {
		return nil, err
	}
	return h.Coordinate(Plan{Change: v})
}

// Page navigation reuses the reading lifecycle and must never be admitted
// as a store write by the external client endpoint.
var writeIDs = func() []string {
	var ids []string
	for _, command := range Feature().Commands {
		if command.Definition().State == StateID {
			ids = append(ids, command.Definition().ID)
		}
	}
	return ids
}()

func WriteIDs() []string { return slices.Clone(writeIDs) }
func EditorLabel(id string) string {
	labels := map[string]string{"todo.list": "查询仓库Todo", "todo.get": "读取Todo", "thread.list": "查询讨论", "thread.get": "读取讨论", "todo.create": "创建待办事项", "todo.update": "编辑待办事项", "todo.status": "设置事项状态", "todo.archive": "归档事项", "todo.restore": "恢复事项", "todo.create-from-thread": "评论创建Todo", "thread.create": "创建整体评论", "thread.resolve": "解决讨论", "thread.reopen": "重新打开讨论", "comment.reply": "回复评论", "comment.edit": "编辑评论", "comment.retract": "撤回评论", "comment.restore": "恢复评论", "collaboration.draft": "保存讨论草稿", "collaboration.draft.discard": "丢弃讨论草稿", "collaboration.view": "设置讨论页面视图", "collaboration.grant": "授权AI访问仓库讨论", "collaboration.revoke": "撤销AI协作授权"}
	return labels[id]
}
