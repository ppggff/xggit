// Package clipboard prepares a copy from the selected window or page.
// All native writes and asynchronous reads stay with the execution owner.
package clipboard

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

type Host interface {
	feature.Host
	Ready() bool
	Window() Window
	Page(repository, page string) (Page, error)
	Stage(Value) (feature.Intent[Host], error)
}

// Window reads application-wide sources. No service for writing the
// clipboard can be reached from this interface.
type Window interface {
	Message() (gitread.Commit, bool)
	Usage() (string, error)
	Assistant() (string, error)
	Connection() (string, error)
	Result() (id, text string)
	Operation(id string) (string, error)
	Notice(id string) string
}
type Page interface {
	Number(kind, id string) (uint64, bool)
	Commit(target string, allowParent bool) (gitread.Commit, bool)
	Short(oid string) string
	Markdown() (string, bool)
	File() (path, revision string)
	Metadata(kind, target string) (string, error)
	Condition(target string) (string, error)
	Artifact() (id, text string, ready bool)
	Tag(object bool) (name, id string, err error)
	Module() *gitread.SubmoduleInfo
}
type Request struct {
	Scope      string `json:"scope,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Target     string `json:"target,omitempty"`
	Revision   string `json:"revision,omitempty"`
	Kind       string `json:"kind,omitempty"`
}

func Feature() feature.Feature[Host] {
	return feature.Feature[Host]{
		Name: "clipboard",
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID:               "clipboard.copy",
				Title:            "复制查看内容",
				Action:           "copy",
				Parameters:       []feature.Parameter{{Name: "scope", Title: "复制来源", Type: "string", Enum: []string{"page", "message-panel"}}, {Name: "kind", Title: "复制内容", Type: "string", Required: true, Enum: []string{"hash", "short-hash", "message", "author-name", "author-email", "committer-name", "committer-email", "path", "file-name", "file-path", "file-absolute", "file-old-path", "ref-name", "ref-full", "worktree-path", "hunk-header", "hunk-section", "condition", "artifact", "tag-object", "tag-target", "submodule-recorded", "submodule-head", "command-result", "operation", "notification", "diagram", "markdown-code", "todo-number", "thread-number", "comment-number", "cli-connection", "cli-ai", "cli-usage"}}, {Name: "target", Title: "提交/条件/结果/记录身份", Type: "string"}, {Name: "revision", Title: "预期内容摘要", Type: "string"}, {Name: "repository", Title: "仓库身份", Type: "string"}, {Name: "page", Title: "页面 ID", Type: "string"}},
				CheckTypes:       true,
				CheckTargetFirst: true,
				Admission:        feature.AdmitResolved,
				Availability:     feature.AvailableBase,
				State:            feature.StateExternalOutput,
				Result:           feature.ResultExternal,
			}, prepare),
		},
	}
}

// Value is bound to the source that supplied it. Text and Pending are
// private to the execution; only Summary belongs in the receipt.
type Value struct {
	Summary              feature.ClipboardSummary
	Text, Path, Revision string
	Pending              gitread.Commit
	Expected             string
}

func prepare(h Host, r Request) (feature.Intent[Host], error) {
	v, err := Resolve(h, r)
	if err != nil {
		return nil, err
	}
	return h.Stage(v)
}
func Resolve(h Host, r Request) (Value, error) {
	if h.Closing() || !h.Ready() {
		return Value{}, fmt.Errorf("剪贴板窗口不可用")
	}
	var v Value
	var err error
	kind, target := r.Kind, r.Target
	if r.Scope == "message-panel" {
		co, open := h.Window().Message()
		if !open || co.OID == "" || target != "" && target != co.OID || kind != "hash" && kind != "message" {
			return Value{}, fmt.Errorf("提交信息面板已变化")
		}
		target, v.Text, v.Revision = co.OID, co.Message, co.OID
		if kind == "hash" {
			v.Text = target
		}
	} else {
		switch kind {
		case "cli-usage":
			v.Text, err = h.Window().Usage()
		case "cli-ai":
			v.Text, err = h.Window().Assistant()
		case "cli-connection":
			v.Text, err = h.Window().Connection()
		case "command-result":
			id, text := h.Window().Result()
			if text == "" || target != "" && target != id {
				return Value{}, fmt.Errorf("命令结果已变化，请重新选择")
			}
			v.Text, target = text, id
		case "operation":
			v.Text, err = h.Window().Operation(target)
		case "notification":
			v.Text = h.Window().Notice(target)
			if v.Text == "" {
				return Value{}, fmt.Errorf("原通知已变化")
			}
		default:
			p, e := h.Page(r.Repository, r.Page)
			if e != nil {
				return Value{}, e
			}
			v, target, err = r.fromPage(p)
			if v.Pending.SummaryOnly {
				return v, err
			}
		}
	}
	if err != nil {
		return Value{}, err
	}
	if v.Text == "" && kind != "artifact" && kind != "message" && kind != "markdown-code" {
		return Value{}, fmt.Errorf("复制内容为空")
	}
	if r.Target != "" && r.Target != target {
		return Value{}, fmt.Errorf("复制目标已变化，请重新选择")
	}
	key := cmdkernel.Key(v.Text)
	if r.Revision != "" && r.Revision != key {
		return Value{}, fmt.Errorf("复制内容已变化，请重新查询")
	}
	v.Summary = feature.ClipboardSummary{Kind: kind, Target: target, Bytes: len(v.Text), Key: key}
	return v, nil
}
