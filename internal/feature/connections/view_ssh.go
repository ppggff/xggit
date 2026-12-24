package connections

import (
	"fmt"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/connectionform"
	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
	"xggit/internal/gitread"
)

// WindowInput is what the SSH window shows besides the state of the engine.
type WindowInput struct {
	Servers       []gitread.SSHConfig // that have been opened before
	Token         string              // of the draft
	Opening       bool                // a repository is being opened
	Testing, Open connectionview.Job  // how the two tasks are shown
}

// Window is one drawing of the SSH window.
type Window struct {
	Model   connectionview.Snapshot
	servers map[string][]connectionform.Value
}

// Tokens name the window and the draft that a control was drawn for. An edit in
// the same report moves the draft on.
type Tokens struct{ Panel, Draft string }

// Order is a command that a control asks for.
type Order struct {
	Command   string
	Arguments map[string]any
	Continues bool // the controls drawn with it stay valid after it
}

const badPort = "SSH 端口无效"

// Window draws the SSH window. The caller has filled in what all windows about
// connections have.
func (c *Engine) Window(b *connectionform.Builder, v connectionview.Values, in WindowInput, icons []connectionview.Icon) Window {
	s, f := c.State, c.State.form
	v.Open, v.PanelToken, v.DraftToken = f.Open, "", in.Token
	field := func(name, label, caption, value, placeholder string) *connectionview.Field {
		field := b.Text(name, label, value, "ssh/"+name, placeholder)
		field.Caption = b.T(caption)
		return field
	}
	field("host", "SSH 主机", "SSH 主机", f.Host, "host-alias")
	field("path", "远程绝对路径", "远程仓库路径", f.Path, "/absolute/repository")
	field("user", "用户", "SSH 用户", f.User, "使用 SSH 配置")
	_, _, err := f.Resolve()
	port := field("port", "端口", "SSH 端口", f.Port, "使用 SSH 配置")
	if err != nil && err.Error() == badPort {
		port.Invalid, port.Error, port.Tooltip = true, b.T("请输入 1–65535"), b.T("SSH 端口无效，请输入 1–65535")
	} else if err != nil && (f.Host != "" || f.Port != "" || f.Path != "") {
		v.Validation = b.T(err.Error())
	}
	b.Text("git", "远端 Git", f.Git, "ssh/git", "")
	b.Adapter(f.Adapter, f.Python, "ssh/python", "")
	servers := b.Servers(in.Servers, "", true)

	server := f.Address
	server.Path = ""
	candidate, _, testErr := server.Resolve()
	v.OpenDisabled = err != nil || f.Path == "" || in.Opening
	v.ProbeDisabled = testErr != nil || c.ssh.Busy || in.Opening
	v.ProbeJob, v.OpenJob = in.Testing, in.Open
	if connectionform.ServerOf(candidate) != s.server.at && !c.ssh.Busy {
		v.ProbeJob.Error, v.ProbeJob.ErrorDetail = "", ""
	}
	if s.server.found != nil && connectionform.ServerOf(candidate) == s.server.at {
		v.ProbeVersion = s.server.found.GitVersion
	}
	return Window{Model: b.Snapshot(v, nil, icons), servers: servers}
}

// Order says what a control of the window asks for. Tests and opening take the
// form as it is now.
func (w Window) Order(form Form, tokens Tokens, action connectionui.Action) (Order, error) {
	edit := func(values ...connectionform.Value) Order {
		var fields []cmdexec.FormField
		for _, v := range values {
			fields = append(fields, cmdexec.FormField(v))
		}
		return Order{Command: "repo.draft", Arguments: map[string]any{"target": "ssh", "fields": fields, "projectionToken": tokens.Draft}, Continues: true}
	}
	switch action.Kind {
	case connectionview.EditField:
		if !slices.ContainsFunc(w.Model.Fields(), func(f connectionview.Field) bool { return f.Name == action.Name }) {
			return Order{}, fmt.Errorf("未知连接字段")
		}
		return edit(connectionform.Value{Name: action.Name, Value: action.Value}), nil
	case connectionview.ChooseSavedSSH:
		fields, ok := w.servers[action.Value]
		if !ok {
			return Order{}, fmt.Errorf("原连接候选已失效")
		}
		return edit(fields...), nil
	case connectionview.CloseSSH:
		return Order{Command: "panel.close", Arguments: map[string]any{"panel": "ssh"}}, nil
	case connectionview.OpenSSHHelp:
		if action.Source != "button" {
			return Order{}, fmt.Errorf("SSH 入口无效")
		}
		return Order{Command: guideCommand, Arguments: map[string]any{}}, nil
	case connectionview.ProbeSSH, connectionview.OpenSSH:
		args := map[string]any{"host": form.Host, "user": form.User, "port": form.Port, "git": form.Git, "python": form.Python, "adapter": form.Adapter}
		if action.Kind == connectionview.ProbeSSH {
			return Order{Command: connectCommand, Arguments: args}, nil
		}
		args["path"] = form.Path
		return Order{Command: "repo.ssh.open", Arguments: args}, nil
	}
	return Order{}, fmt.Errorf("仓库管理入口无效")
}
