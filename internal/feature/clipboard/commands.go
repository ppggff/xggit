// Package clipboard prepares a copy from the selected window or page.
// All native writes and asynchronous reads stay with the execution owner.
package clipboard

import (
	"fmt"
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
	abbreviator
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
				ID: "clipboard.copy", Outcomes: feature.Publishes("clipboard.written").Reads(), Target: feature.TargetPolicy{WhenPage: NeedsPage, Subject: copySubject}, BindingRule: copySources, Exports: feature.FileExports(),
				Title:            "复制查看内容",
				Action:           "copy",
				Parameters:       []feature.Parameter{{Name: "scope", Title: "复制来源", Type: "string", Enum: []string{"page", "message-panel"}}, {Name: "kind", Title: "复制内容", Type: "string", Required: true, Enum: kindNames()}, {Name: "target", Title: "提交/条件/结果/记录身份", Type: "string", From: feature.FromCommit | feature.FromPath | feature.FromAction | feature.FromRequest}, {Name: "revision", Title: "预期内容摘要", Type: "string"}, {Name: "repository", Title: "仓库身份", Type: "string"}, {Name: "page", Title: "页面 ID", Type: "string"}},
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
func Resolve(h Host, r Request) (v Value, err error) {
	if h.Closing() || !h.Ready() {
		return Value{}, fmt.Errorf("剪贴板窗口不可用")
	}
	d, target := Describe(r.Kind), r.Target
	if r.Scope == "message-panel" {
		co, open := h.Window().Message()
		if !open || co.OID == "" || target != "" && target != co.OID || !d.messagePanel() {
			return Value{}, fmt.Errorf("提交信息面板已变化")
		}
		target, v.Text, v.Revision = co.OID, d.format.text(commitValue{Commit: co}), co.OID
	} else {
		switch d.Source {
		case UsageReport:
			v.Text, err = h.Window().Usage()
		case assistant:
			v.Text, err = h.Window().Assistant()
		case connection:
			v.Text, err = h.Window().Connection()
		case CommandResult:
			id, text := h.Window().Result()
			if text == "" || target != "" && target != id {
				return Value{}, fmt.Errorf("命令结果已变化，请重新选择")
			}
			v.Text, target = text, id
		case Operation:
			v.Text, err = h.Window().Operation(target)
		case Notification:
			v.Text = h.Window().Notice(target)
			if v.Text == "" {
				return Value{}, fmt.Errorf("原通知已变化")
			}
		default:
			p, e := h.Page(r.Repository, r.Page)
			if e != nil {
				return Value{}, e
			}
			target, err = v.fromPage(r, p, d)
		}
	}
	if err != nil {
		return Value{}, err
	}
	if err := v.finish(&d, target, r.Target, r.Revision); err != nil {
		return Value{}, err
	}
	return v, nil
}

// Check the selected object and the expected contents before producing
// the same receipt for an immediate read or a completed metadata request.
func (v *Value) finish(d *Definition, target, requested, expected string) error {
	if v.Text == "" && !v.Pending.SummaryOnly && !d.allowsEmpty() {
		return fmt.Errorf("复制内容为空")
	}
	if requested != "" && requested != target {
		return fmt.Errorf("复制目标已变化，请重新选择")
	}
	v.Summary = feature.ClipboardSummary{Kind: d.Kind, Target: target}
	if v.Pending.SummaryOnly {
		v.Expected = expected
		return nil
	}
	key := TextKey(v.Text)
	if expected != "" && expected != key {
		return fmt.Errorf("复制内容已变化，请重新查询")
	}
	v.Summary.Bytes, v.Summary.Key = len(v.Text), key
	return nil
}

func copySubject(p feature.CommandInput) feature.Subject {
	switch Describe(p.Kind).Source {
	case UsageReport:
		return feature.UsageReport
	case Notification:
		return feature.NoticeText
	case CommandResult:
		return feature.CommandOutput
	case Operation:
		return feature.OperationRecord
	}
	return feature.NoSubject
}
