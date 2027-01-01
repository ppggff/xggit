package discussion

import (
	"strings"
	"xggit/internal/collaboration"
	"xggit/internal/commandschema"
	"xggit/internal/feature"
)

// An authenticated client is still subject to the store's author, grant,
// revision and receipt checks. Local-only operations never enter that path.
type permission uint8

const (
	localOnly permission = iota
	readPublished
	publishContent
	editOwnContent
	changeStatus
)

type requestRule struct {
	access            permission
	cli               bool
	parameters, local []feature.Parameter
}

func (r requestRule) remote() bool { return r.access != localOnly }
func (r requestRule) fields() []feature.Parameter {
	out := commandschema.CloneParameters(r.parameters)
	return append(out, commandschema.CloneParameters(r.local)...)
}
func (r requestRule) localFields(p ...feature.Parameter) requestRule { r.local = p; return r }
func (r requestRule) publication() requestRule                       { r.cli = true; return r }

func text(name, title string, options ...string) feature.Parameter {
	return feature.Parameter{Name: name, Title: title, Type: "string", Enum: options, Independent: name == "kind"}
}
func numeric(name, title string) feature.Parameter {
	return feature.Parameter{Name: name, Title: title, Type: "integer"}
}
func required(p feature.Parameter) feature.Parameter { p.Required = true; return p }
func withValue(p feature.Parameter, key string) feature.Parameter {
	return p.WithCondition(commandschema.Condition{Selector: key, Present: true})
}
func byKind(p feature.Parameter, allowed, needed string) feature.Parameter {
	return p.WithCondition(commandschema.Condition{Selector: "kind", Allowed: strings.Fields(allowed), Required: strings.Fields(needed)})
}

// All schemas refer to the same JSON decoder, but only expose arguments
// consumed by that operation. The rule is also used before client lookup.
func declareRequests() map[string]requestRule {
	repo := required(text("repository", "仓库身份"))
	// Management is not bound to a page. An optional origin still identifies
	// the initiating repository in the operation receipt.
	origin := text("repository", "回执来源仓库")
	origin.Independent = true
	page := text("page", "页面 ID")
	key := text("requestId", "幂等请求 ID")
	key.IntentKey = true
	target := text("target", "目标 ID")
	title, body := text("title", "标题"), text("body", "正文")
	source, oid := text("source", "来源 ID"), text("oid", "完整提交 ID")
	draft, parent := text("draftId", "草稿 ID"), text("parent", "父评论 ID")
	expected := numeric("expectedRevision", "预期版本")
	status := text("status", "状态")
	todoType := text("todoType", "事项类型", collaboration.TodoComposite)
	cursor, limit := text("cursor", "分页游标"), numeric("limit", "页大小")
	kinds := func(options ...string) feature.Parameter {
		return required(text("kind", "操作类型", options...))
	}
	anchor := feature.Parameter{Name: "anchor", Title: "评论定位", Type: "object", Fields: []feature.Parameter{
		text("kind", "类型"), text("oid", "提交"), text("source", "来源"), text("todo", "Todo"),
		text("old", "旧版本"), text("new", "新版本"), text("path", "文件"), text("side", "侧"), text("worktree", "工作区位置"), text("context", "原文指纹"), numeric("line", "起始行"), numeric("endLine", "结束行"),
	}}
	item := feature.Parameter{Name: "item", Title: "已解析引用", Type: "object", Fields: []feature.Parameter{
		required(text("kind", "目标类型")), text("target", "目标 ID"), text("note", "说明"),
	}}
	changes := feature.Parameter{Name: "itemChanges", Title: "有序引用修改", Type: "object[]", Fields: []feature.Parameter{
		required(text("action", "动作", "add", "remove", "move", "note")), text("id", "条目 ID"), text("note", "说明"), numeric("position", "新位置"), item,
	}}
	reading := feature.Parameter{Name: "reading", Title: "评论阅读锚点", Type: "object", Fields: []feature.Parameter{
		required(text("rowKey", "可见行标识")), numeric("ordinal", "行顺序"),
	}}
	query := func(fields ...feature.Parameter) requestRule {
		return requestRule{access: readPublished, parameters: append([]feature.Parameter{repo, page}, fields...)}
	}
	onPage := func(fields ...feature.Parameter) requestRule {
		return requestRule{parameters: append([]feature.Parameter{repo, page}, fields...)}
	}
	write := func(access permission, fields ...feature.Parameter) requestRule {
		r := onPage(fields...)
		r.access = access
		r.parameters = append(r.parameters, key)
		return r
	}
	state := func() requestRule { return write(changeStatus, required(target), required(expected)) }
	author := func() requestRule { return write(editOwnContent, required(target), required(expected)) }
	updateTitle := title.WithCondition(commandschema.Condition{Alternatives: []string{"itemChanges", "markNumber", "kind"}})
	return map[string]requestRule{
		"todo.list":   query(cursor, limit, status, text("kind", "分类", "all", "todo", "composite", "comment", "commit", "comparison", "working", "line", "repo", "todo-comment"), withValue(title, "kind")),
		"todo.get":    query(required(target)),
		"thread.list": query(cursor, limit, oid),
		"thread.get":  query(required(target), cursor, limit),

		"todo.create": write(publishContent, required(title), body, oid, withValue(source, "oid")).localFields(todoType, changes, draft).publication(),
		"todo.update": write(editOwnContent, required(target), required(expected), updateTitle, body).localFields(changes,
			numeric("markNumber", "临时标记号"), withValue(required(text("viewToken", "标记现场")), "markNumber"), draft, withValue(text("kind", "引用说明草稿"), "draftId")).publication(),
		"todo.status":             write(changeStatus, required(target), required(expected), required(text("status", "事项状态", "open", "doing", "done", "cancelled"))),
		"todo.archive":            state(),
		"todo.restore":            state(),
		"todo.create-from-thread": write(publishContent, required(target), required(expected), required(title), body).localFields(draft),
		"thread.create": write(publishContent, kinds("repo", "commit", "todo", "comparison", "working", "line"), required(body),
			byKind(oid, "commit line working comparison", "commit"),
			byKind(target, "todo commit repo", "todo"), byKind(anchor, "commit line working comparison repo", "line working comparison"),
			byKind(source, "commit working line", ""), byKind(expected, "todo", "")).localFields(draft).publication(),
		"thread.resolve":  state(),
		"thread.reopen":   state(),
		"thread.delete":   write(localOnly, required(target), required(expected)),
		"comment.reply":   write(publishContent, required(target), parent, required(body), expected).localFields(draft).publication(),
		"comment.edit":    write(editOwnContent, required(target), required(expected), required(body)).localFields(draft),
		"comment.retract": author(),
		"comment.restore": author(),

		"collaboration.draft":         write(localOnly, required(draft), title, body, target, parent, anchor, expected, todoType, text("kind", "草稿类型"), oid),
		"collaboration.draft.discard": write(localOnly, required(draft), text("kind", "操作来源", "management"), byKind(expected, "management", "management")),
		"collaboration.view": onPage(kinds("toggle", "expand", "collapse", "scroll", "split", "edit", "close", "new", "select", "thread", "rebase", "resume", "filter", "tag", "branch", "history-toggle", "history-thread", "history-cancel", "history-confirm", "find-mode", "find-query", "find-move"),
			byKind(target, "expand collapse scroll select edit thread resume tag branch history-thread history-confirm find-mode find-query find-move", "expand collapse select resume history-thread history-confirm find-mode find-move"),
			byKind(status, "filter expand collapse scroll", "expand collapse scroll"),
			byKind(title, "filter find-query", ""), byKind(body, "scroll split", "scroll split"),
			byKind(source, "scroll", ""), byKind(expected, "scroll", ""), byKind(reading, "scroll", "")),
		"collaboration.client": {parameters: []feature.Parameter{origin, kinds("create", "scope", "enable", "disable", "delete"),
			byKind(title, "create", "create"), byKind(target, "scope enable disable delete", "scope enable disable delete"),
			byKind(expected, "scope enable disable delete", ""),
			byKind(text("status", "仓库范围", "selected", "all"), "scope", "scope"),
			byKind(body, "scope", ""), byKind(text("source", "CLI 权限", "none", collaboration.CLIRead, collaboration.CLICollaborate), "scope", "")}},
		"collaboration.management": {parameters: []feature.Parameter{origin, kinds("drafts", "grants"), byKind(target, "", "grants")}},
		"collaboration.grant":      onPage(required(title), feature.Parameter{Name: "statusWrite", Title: "允许 AI 状态管理", Type: "boolean"}),
		"collaboration.revoke":     onPage(required(target)),
	}
}

var requests = declareRequests()

// ControlRequest strips editor bookkeeping from a typed composer action.
// The editor name is already encoded in the draft ID. An item-note draft
// and a thread anchor have independent, meaningful kinds.
func ControlRequest(id string, r collaboration.Request) collaboration.Request {
	if r.DraftID != "" {
		switch id {
		case "todo.create", "todo.create-from-thread", "comment.edit", "comment.reply":
			r.Kind = ""
		case "todo.update":
			if !strings.HasPrefix(r.Kind, "item-note:") {
				r.Kind = ""
			}
		}
	}
	return r
}

// RequestAccess describes the installed rule for contract generation. The
// returned list is detached. Authorization always reads the original rule.
func RequestAccess(id string) (authority string, publication bool, local []string) {
	r, ok := requests[id]
	if !ok {
		return "", false, nil
	}
	for _, p := range r.local {
		local = append(local, p.Name)
	}
	authority = [...]string{localOnly: "仅本机", readPublished: "已发布内容读取", publishContent: "发布内容", editOwnContent: "编辑本人内容", changeStatus: "状态管理"}[r.access]
	return authority, r.cli, local
}
