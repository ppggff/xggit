package connections

import (
	"fmt"
	"strings"

	"xggit/internal/connectionform"
	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
	"xggit/internal/repocatalog"
)

// ProfileInput is the part of the management window that edits one shared
// profile.
type ProfileInput struct {
	Kind, Target string
	Draft, Saved connectionform.Draft // as typed, and as the draft began
	Token        string               // of the draft
	Query        string               // which profiles the list shows
	Selected     bool                 // rather than the new one that is shown when nothing is
}

// Profiles is one drawing of that part.
type Profiles struct {
	Rows    []connectionview.Row
	Sources map[string]bool // that use the profile
}

// Profiles adds the editor of a profile to the window and lists the others.
func (c *Engine) Profiles(b *connectionform.Builder, v *connectionview.Values, catalog repocatalog.Catalog, in ProfileInput) Profiles {
	kind, target, d := in.Kind, in.Target, in.Draft
	out := Profiles{Rows: profileRows(catalog, kind, in.Query, b.T), Sources: map[string]bool{}}
	v.ProfileKind, v.Target, v.Selected, v.DraftToken = kind, target, target, in.Token
	v.EditorTitle = b.T("新增执行配置")
	refs, reserved, detail, name := catalog.ExecutionRefs(target), catalog.ReservedExecution(target), Summary(catalog.Executions[target], b.T), catalog.Executions[target].Name
	if kind == Connection {
		v.EditorTitle = b.T("新增连接配置")
		refs, reserved, detail, name = catalog.ConnectionRefs(target), catalog.ReservedConnection(target), catalog.Connections[target].Endpoint(), catalog.Connections[target].Name
	}
	exists := target != connectionform.NewProfile
	if exists {
		if name == "" {
			name = target
		}
		v.EditorTitle = b.T("编辑配置") + " · " + name
		v.Dirty = d != in.Saved
		v.Outside = true
		for _, row := range out.Rows {
			if row.ID == target {
				v.Outside = false
			}
		}
	}
	prefix := "profile/" + connectionform.Key(kind, target) + "/"
	b.Text("name", "显示名称", d.Name, prefix+"name", "")
	if kind == Connection {
		b.Text("host", "SSH 主机", d.Host, prefix+"host", "")
		b.Text("user", "SSH 用户", d.User, prefix+"user", "")
		b.Text("port", "SSH 端口", d.Port, prefix+"port", "")
	} else {
		b.Backends("mode", "执行后端", d.Backend)
		b.Text("git", "Git 程序", d.Git, prefix+"git", "")
		if d.Backend == "ssh-git" {
			b.Adapter(d.Adapter, d.Python, prefix+"python", "")
			b.Connection(catalog, d.Connection, "验证连接")
		}
	}
	if len(refs) > 0 {
		menu := connectionview.Menu{Kind: connectionview.FollowReference, Key: "references", Label: fmt.Sprintf(b.T("引用来源：%d"), len(refs)), AfterFields: true}
		for _, ref := range refs {
			entry := catalog.Entries[ref.EntryID]
			menu.Choices = append(menu.Choices, connectionview.Choice{Value: ref.SourceID, Label: entry.Label() + " · " + catalog.SourceDisplay(entry.Sources[ref.SourceID])})
			out.Sources[ref.SourceID] = true
		}
		b.Menu(menu)
	}
	if exists {
		remove := b.Button(connectionview.RemoveProfile, "删除配置", "", false, len(refs) > 0 || reserved || v.Outside, 0)
		remove.Confirm = b.T("确认删除此配置")
		remove.Description = v.EditorTitle + " · " + detail
		switch {
		case reserved:
			remove.Reason = b.T("内置配置不能删除")
		case len(refs) > 0:
			remove.Reason = fmt.Sprintf(b.T("仍有 %d 个来源引用此配置"), len(refs))
		case v.Outside:
			remove.Reason = b.T("请先显示此项")
		}
		if v.Dirty {
			remove.Description += " · " + b.T("包含未保存的修改")
		}
	}
	if kind == Connection {
		b.Button(connectionview.ProbeProfile, "测试连接", "", false, false, 0)
	}
	b.Button(connectionview.ConfigureProfile, "保存", "", true, false, 0)
	if check := c.State.check; check != nil && check.Kind == kind && check.Target == target && in.Selected {
		v.CheckVersion = check.Version
	}
	return out
}

func profileRows(c repocatalog.Catalog, kind, query string, t func(string) string) []connectionview.Row {
	var rows []connectionview.Row
	add := func(id, name, detail string, more ...string) {
		words := strings.Join(append([]string{name, detail}, append(more, id)...), " ")
		if !strings.Contains(strings.ToLower(words), strings.ToLower(query)) {
			return
		}
		if name == "" {
			name = id
		}
		rows = append(rows, connectionview.Row{ID: id, Name: name, Detail: detail})
	}
	if kind == Connection {
		for _, id := range repocatalog.SortedIDs(c.Connections) {
			p := c.Connections[id]
			add(id, p.Name, p.Endpoint(), p.Host, p.User)
		}
		return rows
	}
	for _, id := range repocatalog.SortedIDs(c.Executions) {
		p := c.Executions[id]
		add(id, p.Name, Summary(p, t), string(p.Backend), p.Adapter, p.Git, p.Python)
	}
	return rows
}

// Summary tells how an execution profile runs Git, without what has been typed
// and not saved.
func Summary(p repocatalog.ExecutionProfile, t func(string) string) string {
	backend := t("本地 Git")
	if p.Backend == repocatalog.SSHGit {
		backend = "SSH + SFTP"
		if p.Adapter == "ssh-helper" {
			backend = "Python helper"
		}
	}
	if p.Git != "" {
		backend += " · " + p.Git
	}
	if p.Python != "" && p.Adapter == "ssh-helper" {
		backend += " · " + p.Python
	}
	return backend
}

// ProfileOrder says what a control of the editor asks for. The draft is taken
// as it is now.
func ProfileOrder(v connectionview.Values, draft connectionform.Draft, tokens connectionform.Tokens, action connectionui.Action) (connectionform.Order, error) {
	kind, target := v.ProfileKind, v.Target
	if kind != Connection && kind != Execution {
		return connectionform.Order{}, fmt.Errorf("共享配置目标无效")
	}
	args := map[string]any{"projectionToken": tokens.Panel}
	if action.Kind == connectionview.RemoveProfile {
		if v.Outside || action.Source != "menu" || tokens.Panel != v.PanelToken || tokens.Draft != v.DraftToken {
			return connectionform.Order{}, fmt.Errorf("请重新确认删除目标")
		}
		args["target"] = target
		return connectionform.Order{Command: kind + ".remove", Arguments: args}, nil
	}
	id := kind + ".configure"
	if action.Kind == connectionview.ProbeProfile {
		if kind != Connection {
			return connectionform.Order{}, fmt.Errorf("连接探测目标无效")
		}
		id = "connection.probe"
	}
	args["name"] = draft.Name
	if target != connectionform.NewProfile {
		args["target"] = target
	}
	if kind == Connection {
		args["host"], args["user"], args["port"] = draft.Host, draft.User, draft.Port
	} else {
		args["kind"], args["git"], args["python"], args["connection"], args["adapter"] = draft.Backend, draft.Git, draft.Python, draft.Connection, draft.Adapter
		if draft.Backend == "local-git" {
			args["adapter"] = "local"
		}
	}
	return connectionform.Order{Command: id, Arguments: args}, nil
}

func ProfileAction(kind connectionview.ActionKind) bool {
	switch kind {
	case connectionview.ConfigureProfile, connectionview.ProbeProfile, connectionview.RemoveProfile:
		return true
	}
	return false
}
