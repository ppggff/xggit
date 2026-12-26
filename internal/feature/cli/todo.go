package cli

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
)

type TodoScope struct {
	Instance        string
	State           collaboration.State
	Spaces          map[string]bool
	Author          *collaboration.CLIAuthorIdentity
	CanPublish      bool
	Aliases         map[string]string
	Local, Replayed bool
	ContentRead     bool
	AdmittedSource  *SourceReference
}

type Object struct {
	Kind, Space, ID string
	Number          uint64
}

func (o Object) Ref(instance string) string {
	return fmt.Sprintf("xggit:%s:%s:%s:%d", instance, o.Space, o.Kind, o.Number)
}

func (s TodoScope) Object(value, kind string) (Object, error) {
	var space string
	if parts := strings.Split(value, ":"); len(parts) > 1 {
		if len(parts) != 5 || parts[0] != "xggit" || parts[3] == "" {
			return Object{}, TodoError("invalid_arguments", "无效的对象引用")
		}
		if parts[1] != s.Instance {
			return Object{}, TodoError("instance_mismatch", "引用属于另一个实例")
		}
		if !s.Spaces[parts[2]] {
			return Object{}, TodoError("permission_denied", "引用不在授权仓库范围内")
		}
		if kind != "" && kind != parts[3] || kind == "" && parts[3] != "todo" && parts[3] != "thread" {
			return Object{}, TodoError("invalid_arguments", "引用类型与请求不符")
		}
		space, kind, value = parts[2], parts[3], parts[4]
	}
	n, err := strconv.ParseUint(strings.TrimPrefix(value, "#"), 10, 64)
	if err != nil || n == 0 {
		return Object{}, TodoError("invalid_arguments", "请输入正整数编号或完整引用")
	}
	if kind == "" || kind == "todo" {
		for _, t := range s.State.Todos {
			if t.PublicNumber == n && (space == "" || t.Space == space) {
				return Object{"todo", t.Space, t.ID, n}, nil
			}
		}
	}
	if kind == "" || kind == "thread" {
		for _, t := range s.State.Threads {
			if t.PublicNumber == n && (space == "" || t.Space == space) {
				return Object{"thread", t.Space, t.ID, n}, nil
			}
		}
	}
	if kind == "comment" {
		for _, c := range s.State.Comments {
			t := s.State.Threads[c.Thread]
			if c.PublicNumber == n && (space == "" || t.Space == space) {
				return Object{"comment", t.Space, c.ID, n}, nil
			}
		}
	}
	return Object{}, TodoError("not_found", "授权范围内没有这一编号")
}

func (s TodoScope) discussionIDs(o Object) map[string]bool {
	if o.Kind == "thread" {
		return map[string]bool{o.ID: true}
	}
	todo := s.State.Todos[o.ID]
	ids := map[string]bool{}
	for id, thread := range s.State.Threads {
		if thread.Space == todo.Space && (thread.Anchor.Kind == "todo" && thread.Anchor.Todo == todo.ID || slices.Contains(todo.ThreadIDs, id)) {
			ids[id] = true
		}
	}
	return ids
}

func (s TodoScope) Publication(method string, r automation.TodoRequest) (string, collaboration.Request, error) {
	q := collaboration.Request{Repository: r.Repository, Body: r.Body, RequestID: r.RequestKey, ExpectedRevision: r.Revision}
	if method == "cli.todo.create" {
		if r.AtRef != "" {
			anchor, space, err := s.publicationAnchor(r.AtRef)
			if err != nil {
				return "", q, err
			}
			if r.Kind != "" && r.Kind != "thread" {
				return "", q, TodoError("invalid_arguments", "代码引用可创建话题")
			}
			q.Repository, q.Kind, q.Anchor, q.OID = space, anchor.Kind, anchor, anchor.OID
			if s.AdmittedSource != nil {
				q.CLISourceRef = r.AtRef
			}
		} else {
			if r.Repository == "" {
				return "", q, TodoError("invalid_arguments", "请指定 --repo")
			}
			if r.Kind == "" || r.Kind == "todo" {
				q.Title = r.Title
				return "todo.create", q, nil
			}
			if r.Kind != "thread" {
				return "", q, TodoError("invalid_arguments", "类型应为 todo 或 thread")
			}
			q.Kind = "repo"
		}
		if r.Title != "" {
			q.Body = strings.TrimSpace(r.Title + "\n\n" + q.Body)
		}
		return "thread.create", q, nil
	}
	target, err := s.Object(r.Target, "")
	if err != nil {
		return "", q, err
	}
	q.Repository, q.Target = target.Space, target.ID
	if r.Parent == "" && target.Kind == "todo" {
		q.Kind = "todo"
		return "thread.create", q, nil
	}
	if r.Parent != "" {
		parent, err := s.Object(r.Parent, "comment")
		if err != nil {
			return "", q, err
		}
		thread := s.State.Comments[parent.ID].Thread
		if !s.discussionIDs(target)[thread] {
			return "", q, TodoError("parent_mismatch", "父评论不属于此事项或话题")
		}
		q.Target, q.Parent = thread, parent.ID
	}
	return "comment.reply", q, nil
}

func (s TodoScope) publicationAnchor(ref string) (collaboration.Anchor, string, error) {
	if s.AdmittedSource != nil {
		return s.AdmittedSource.Reference.Anchor, s.AdmittedSource.Repository, nil
	}
	return s.SourceAnchor(ref)
}
