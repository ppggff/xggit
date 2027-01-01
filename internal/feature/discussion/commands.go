package discussion

import (
	"slices"
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
)

const StateID feature.StateID = "collaboration"
const writeLimit = 256 << 10

var contract = feature.StateContract{ID: "collaboration", Owners: []string{"repository", "page"}, Fields: []string{"collaboration"}, Default: "empty; AI grants disabled", Save: "atomic collaboration shard index and page view workspace", SaveFailure: "previous data and draft retained", Restore: "install saved data; never replay commands"}

func Feature() feature.Feature[Host] {
	str := func(n, t string) feature.Parameter { return feature.Parameter{Name: n, Title: t, Type: "string"} }
	return feature.Feature[Host]{Name: "discussion", States: []feature.StateContract{contract}, Parts: []feature.Part{feature.NewPart("AppSavedPage", Restore)}, Commands: []feature.Command[Host]{
		feature.NewCommand(feature.Definition{ID: "comment.locate", Outcomes: feature.OpenPage(), Title: "跳转评论原位置", Action: "new-search-tab", Needs: feature.NeedsPage, Candidate: true, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailableBase, State: feature.StateWorkspace, Result: feature.ResultRepository, Async: true, Parameters: []feature.Parameter{{Name: "target", Title: "统一列表条目 ID", Type: "string", Required: true}, str("repository", "仓库身份"), str("page", "页面 ID")}}, prepareLocate),
		feature.NewCommand(feature.Definition{ID: "todo.open", Outcomes: feature.Publishes("page.created", "page.activated"), Title: "仓库 Todo 与讨论", Action: "new-search-tab", Needs: feature.NeedsPage, Candidate: true, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailableBase, State: feature.StateWorkspace, Result: feature.ResultRepository, Async: true, Parameters: []feature.Parameter{str("target", "事项ID"), str("mode", "new 或留空复用"), str("repository", "仓库身份"), str("page", "页面 ID")}}, prepareOpen),
		feature.NewCommand(feature.Definition{ID: "todo.item.open", Outcomes: feature.Publishes("page.created", "page.activated").Reads(), Title: "打开 Todo 引用", Action: "new-search-tab", Needs: feature.NeedsPage, FrontOnly: true, Candidate: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateWorkspace, Result: feature.ResultRepository, Async: true, Parameters: []feature.Parameter{str("repository", "仓库身份"), {Name: "page", Title: "来源页", Type: "string", Required: true}, {Name: "source", Title: "所属 Todo", Type: "string", Required: true}, {Name: "target", Title: "引用条目 ID", Type: "string", Required: true}, {Name: "revision", Title: "事项修订", Type: "string", Required: true}}}, prepareItem),
		feature.NewQuery(feature.Definition{QueryArgumentError: "无效查询参数", ID: "todo.list", Title: "查询仓库 Todo", Action: "collaboration", Parameters: requests["todo.list"].fields(), Admission: feature.AdmitResolved, Availability: feature.AvailableObservation}, queryTodoList),
		feature.NewQuery(feature.Definition{QueryArgumentError: "无效查询参数", ID: "todo.get", Title: "读取 Todo", Action: "collaboration", Parameters: requests["todo.get"].fields(), Admission: feature.AdmitResolved, Availability: feature.AvailableObservation}, queryTodoGet),
		feature.NewQuery(feature.Definition{QueryArgumentError: "无效查询参数", ID: "thread.list", Title: "查询讨论", Action: "collaboration", Parameters: requests["thread.list"].fields(), Admission: feature.AdmitResolved, Availability: feature.AvailableObservation}, queryThreadList),
		feature.NewQuery(feature.Definition{QueryArgumentError: "无效查询参数", ID: "thread.get", Title: "读取讨论", Action: "collaboration", Parameters: requests["thread.get"].fields(), Admission: feature.AdmitResolved, Availability: feature.AvailableObservation}, queryThreadGet),
		feature.NewCommand(feature.Definition{ID: "todo.create", Outcomes: feature.Publishes(AppliedEffect), Title: "创建待办事项", Action: "collaboration", Parameters: requests["todo.create"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareTodoCreate),
		feature.NewCommand(feature.Definition{ID: "todo.update", Outcomes: feature.Publishes(AppliedEffect), Title: "编辑待办事项", Action: "collaboration", Parameters: requests["todo.update"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareTodoUpdate),
		feature.NewCommand(feature.Definition{ID: "todo.status", Outcomes: feature.Publishes(AppliedEffect), Title: "设置事项状态", Action: "collaboration", Parameters: requests["todo.status"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareTodoStatus),
		feature.NewCommand(feature.Definition{ID: "todo.archive", Outcomes: feature.Publishes(AppliedEffect), Title: "归档事项", Action: "collaboration", Parameters: requests["todo.archive"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareTodoArchive),
		feature.NewCommand(feature.Definition{ID: "todo.restore", Outcomes: feature.Publishes(AppliedEffect), Title: "恢复事项", Action: "collaboration", Parameters: requests["todo.restore"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareTodoRestore),
		feature.NewCommand(feature.Definition{ID: "todo.create-from-thread", Outcomes: feature.Publishes(AppliedEffect), Title: "评论创建 Todo", Action: "collaboration", Parameters: requests["todo.create-from-thread"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareTodoCreateFromThread),
		feature.NewCommand(feature.Definition{ID: "thread.create", Outcomes: feature.Publishes(AppliedEffect).Reads(), Title: "创建整体评论", Action: "collaboration", Parameters: requests["thread.create"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration, Async: true}, prepareThreadCreate),
		feature.NewCommand(feature.Definition{ID: "thread.resolve", Outcomes: feature.Publishes(AppliedEffect), Title: "解决讨论", Action: "collaboration", Parameters: requests["thread.resolve"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareThreadResolve),
		feature.NewCommand(feature.Definition{ID: "thread.reopen", Outcomes: feature.Publishes(AppliedEffect), Title: "重新打开讨论", Action: "collaboration", Parameters: requests["thread.reopen"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareThreadReopen),
		feature.NewCommand(feature.Definition{ID: "thread.delete", Outcomes: feature.Publishes(AppliedEffect).Reads(), Title: "删除历史话题", Action: "collaboration", Parameters: requests["thread.delete"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration, Async: true}, prepareThreadDelete),
		feature.NewCommand(feature.Definition{ID: "comment.reply", Outcomes: feature.Publishes(AppliedEffect), Title: "回复评论", Action: "collaboration", Parameters: requests["comment.reply"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareCommentReply),
		feature.NewCommand(feature.Definition{ID: "comment.edit", Outcomes: feature.Publishes(AppliedEffect), Title: "编辑评论", Action: "collaboration", Parameters: requests["comment.edit"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareCommentEdit),
		feature.NewCommand(feature.Definition{ID: "comment.retract", Outcomes: feature.Publishes(AppliedEffect), Title: "撤回评论", Action: "collaboration", Parameters: requests["comment.retract"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareCommentRetract),
		feature.NewCommand(feature.Definition{ID: "comment.restore", Outcomes: feature.Publishes(AppliedEffect), Title: "恢复评论", Action: "collaboration", Parameters: requests["comment.restore"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareCommentRestore),
		feature.NewCommand(feature.Definition{ID: "collaboration.draft", Outcomes: feature.Publishes(AppliedEffect, unsavedEffect), Title: "保存讨论草稿", Action: "collaboration", Parameters: requests["collaboration.draft"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareCollaborationDraft),
		feature.NewCommand(feature.Definition{ID: "collaboration.draft.discard", Outcomes: feature.Publishes(AppliedEffect), Title: "丢弃讨论草稿", Action: "collaboration", Parameters: requests["collaboration.draft.discard"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareCollaborationDraftDiscard),
		feature.NewCommand(feature.Definition{ID: "collaboration.view", Outcomes: feature.Publishes(AppliedEffect).Reads(), Title: "设置讨论页面视图", Action: "collaboration", Parameters: requests["collaboration.view"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration, Async: true}, prepareCollaborationView),
		feature.NewCommand(feature.Definition{ID: "collaboration.client", Outcomes: feature.Publishes(AppliedEffect), Title: "管理 AI 客户端", Action: "collaboration", Parameters: requests["collaboration.client"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Result: feature.ResultCollaboration}, prepareCollaborationClient),
		feature.NewCommand(feature.Definition{ID: "collaboration.management", Outcomes: feature.Publishes(AppliedEffect), Title: "选择协作管理对象", Action: "collaboration", Parameters: requests["collaboration.management"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Result: feature.ResultCollaboration}, prepareCollaborationManagement),
		feature.NewCommand(feature.Definition{ID: "collaboration.grant", Outcomes: feature.Publishes(AppliedEffect), Title: "授权 AI 访问仓库讨论", Action: "collaboration", Parameters: requests["collaboration.grant"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareCollaborationGrant),
		feature.NewCommand(feature.Definition{ID: "collaboration.revoke", Outcomes: feature.Publishes(AppliedEffect), Title: "撤销 AI 协作授权", Action: "collaboration", Parameters: requests["collaboration.revoke"].fields(), Admission: feature.AdmitResolved, ArgumentLimit: writeLimit, Availability: feature.AvailableBase, ApplicationControl: true, State: StateID, Exports: feature.PageExports(), Result: feature.ResultCollaboration}, prepareCollaborationRevoke),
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
var writeIDs, editorLabels = func() ([]string, map[string]string) {
	var ids []string
	labels := map[string]string{}
	for _, command := range Feature().Commands {
		d := command.Definition()
		if d.State == StateID {
			ids = append(ids, d.ID)
		}
		if _, ok := requests[d.ID]; ok {
			// The compact composer uses the existing no-space localization keys.
			labels[d.ID] = strings.ReplaceAll(d.Title, " ", "")
		}
	}
	return ids, labels
}()

func WriteIDs() []string           { return slices.Clone(writeIDs) }
func EditorLabel(id string) string { return editorLabels[id] }
