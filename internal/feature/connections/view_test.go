package connections

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/connectionform"
	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func plainText(key string) string { return key }

func newBuilder() *connectionform.Builder { return connectionform.NewBuilder(plainText, plainText) }

func (h *fakeHost) draw(in WindowInput) Window {
	return h.engine.Window(newBuilder(), connectionview.Values{}, in, nil)
}

func TestWindowOffersWhatTheFormAllows(t *testing.T) {
	h := newHost(t)
	valid := connectionform.Address{Host: "alpha", Path: "/repo", Git: "git", Python: "python3", Adapter: "ssh-native"}
	for name, c := range map[string]struct {
		change      func(*connectionform.Address)
		open, probe bool // offered
		validation  bool
		port        bool // told at the field
	}{
		"complete":    {func(*connectionform.Address) {}, true, true, false, false},
		"no path":     {func(a *connectionform.Address) { a.Path = "" }, false, true, false, false},
		"bad path":    {func(a *connectionform.Address) { a.Path = "relative" }, false, true, true, false},
		"bad port":    {func(a *connectionform.Address) { a.Port = "x" }, false, false, false, true},
		"nothing yet": {func(a *connectionform.Address) { a.Host, a.Path = "", "" }, false, false, false, false},
		"no host":     {func(a *connectionform.Address) { a.Host = "" }, false, false, true, false},
	} {
		address := valid
		c.change(&address)
		h.window(true, address)
		v := h.draw(WindowInput{Token: "draft"})
		values := v.Model.Values()
		port := v.Model.Fields()[slices.IndexFunc(v.Model.Fields(), func(f connectionview.Field) bool { return f.Name == "port" })]
		if !values.Open || values.DraftToken != "draft" || values.OpenDisabled == c.open || values.ProbeDisabled == c.probe || (values.Validation != "") != c.validation || port.Invalid != c.port || (port.Error != "") != c.port {
			t.Error(name, values.OpenDisabled, values.ProbeDisabled, values.Validation, port)
		}
		if values = h.draw(WindowInput{Opening: true}).Model.Values(); !values.OpenDisabled || !values.ProbeDisabled {
			t.Error(name, "offered while a repository opens")
		}
	}
	names := ""
	h.window(true, connectionform.Address{Adapter: "ssh-helper"})
	for _, f := range h.draw(WindowInput{}).Model.Fields() {
		names += f.Name + " "
	}
	if names != "host path user port git adapter python " {
		t.Error("fields", names)
	}
}

func TestWindowShowsATestOnlyForTheServerItWasFor(t *testing.T) {
	useFakeSSH(t)
	h := newHost(t)
	address := connectionform.Address{Host: "alpha", Path: "/repo", Adapter: "ssh-native"}
	h.window(true, address)
	failed := WindowInput{Testing: connectionview.Job{Error: "failed", ErrorDetail: "why"}}
	h.run(t, "repo.ssh.probe", `{"host":"alpha","adapter":"ssh-native"}`)
	if !h.draw(WindowInput{}).Model.Values().ProbeDisabled {
		t.Error("offered a second test")
	}
	h.Finish(t)
	if v := h.draw(failed).Model.Values(); !strings.HasPrefix(v.ProbeVersion, "git version ") || v.ProbeJob.Error != "failed" {
		t.Error(v.ProbeVersion, v.ProbeJob)
	}
	address.User = "other"
	h.engine.State = h.engine.State.WithForm(Form{Open: true, Address: address})
	if v := h.draw(failed).Model.Values(); v.ProbeVersion != "" || v.ProbeJob.Error != "" || v.ProbeJob.ErrorDetail != "" {
		t.Error("told about another server", v.ProbeVersion, v.ProbeJob)
	}
	cfg, found := h.engine.State.Tested()
	if cfg.Host != "alpha" || found == nil {
		t.Fatal(cfg, found)
	}
	found.GitVersion = "changed by a caller"
	if _, again := h.engine.State.Tested(); again.GitVersion == found.GitVersion {
		t.Error("the state was handed out")
	}
}

func TestWindowOrders(t *testing.T) {
	h := newHost(t)
	address := connectionform.Address{Host: "alpha", Path: "/repo", User: "u", Port: "2", Git: "g", Python: "p", Adapter: "ssh-helper"}
	h.window(true, address)
	server := gitread.SSHConfig{Host: "beta", Port: 22}
	w := h.draw(WindowInput{Servers: []gitread.SSHConfig{server}})
	form := h.engine.State.Form()
	tokens := connectionform.Tokens{Draft: "draft"}
	draft := func(fields ...cmdexec.FormField) string {
		return fmt.Sprint(connectionform.Order{Command: "repo.draft", Arguments: map[string]any{"target": "ssh", "fields": fields, "projectionToken": "draft"}, Continues: true})
	}
	args := map[string]any{"host": "alpha", "user": "u", "port": "2", "git": "g", "python": "p", "adapter": "ssh-helper"}
	opening := map[string]any{"path": "/repo"}
	for k, v := range args {
		opening[k] = v
	}
	for _, c := range []struct {
		action connectionui.Action
		want   string
	}{
		{connectionui.Action{Kind: connectionview.EditField, Name: "user", Value: "x"}, draft(cmdexec.FormField{Name: "user", Value: "x"})},
		{connectionui.Action{Kind: connectionview.EditField, Name: "secret"}, ""},
		{connectionui.Action{Kind: connectionview.ChooseSavedSSH, Value: server.ID()}, draft(cmdexec.FormField{Name: "host", Value: "beta"}, cmdexec.FormField{Name: "user"}, cmdexec.FormField{Name: "port", Value: "22"}, cmdexec.FormField{Name: "git"}, cmdexec.FormField{Name: "python"}, cmdexec.FormField{Name: "adapter", Value: server.EffectiveAdapter()})},
		{connectionui.Action{Kind: connectionview.ChooseSavedSSH, Value: "gone"}, ""},
		{connectionui.Action{Kind: connectionview.CloseSSH}, fmt.Sprint(connectionform.Order{Command: "panel.close", Arguments: map[string]any{"panel": "ssh"}})},
		{connectionui.Action{Kind: connectionview.OpenSSHHelp, Source: "button"}, fmt.Sprint(connectionform.Order{Command: "repo.ssh.help", Arguments: map[string]any{}})},
		{connectionui.Action{Kind: connectionview.OpenSSHHelp, Source: "menu"}, ""},
		{connectionui.Action{Kind: connectionview.ProbeSSH}, fmt.Sprint(connectionform.Order{Command: "repo.ssh.probe", Arguments: args})},
		{connectionui.Action{Kind: connectionview.OpenSSH}, fmt.Sprint(connectionform.Order{Command: "repo.ssh.open", Arguments: opening})},
		{connectionui.Action{Kind: connectionview.SaveRepository}, ""},
	} {
		got, err := w.Order(form, tokens, c.action)
		if (err != nil) != (c.want == "") || err == nil && fmt.Sprint(got) != c.want {
			t.Error(c.action, got, err)
		}
	}
}

func TestProfileEditor(t *testing.T) {
	h := withProfiles(t)
	draw := func(in ProfileInput) (connectionview.Values, connectionview.Snapshot, Profiles) {
		b, v := newBuilder(), connectionview.Values{}
		p := h.engine.Profiles(b, &v, h.profiles(), in)
		return v, b.Snapshot(v, p.Rows, nil), p
	}
	button := func(s connectionview.Snapshot, kind connectionview.ActionKind) *connectionview.Button {
		for _, b := range s.Buttons() {
			if b.Kind == kind {
				return &b
			}
		}
		return nil
	}
	h.engine.State = h.engine.State.checked(&Check{Connection, "beta", "9.9"})
	saved := connectionform.NewDraft(h.profiles(), Connection, "beta")
	in := ProfileInput{Kind: Connection, Target: "beta", Draft: saved, Saved: saved, Token: "draft", Selected: true}
	v, s, p := draw(in)
	remove := button(s, connectionview.RemoveProfile)
	if len(p.Rows) != 2 || v.Dirty || v.Outside || v.Target != "beta" || v.DraftToken != "draft" || v.CheckVersion != "9.9" || remove == nil || remove.Disabled || remove.Reason != "" || button(s, connectionview.ProbeProfile) == nil || button(s, connectionview.ConfigureProfile) == nil {
		t.Error("beta", v, remove, p.Rows)
	}
	in.Selected = false
	if v, _, _ = draw(in); v.CheckVersion != "" {
		t.Error("told a check of a profile that nobody has selected")
	}
	in.Selected, in.Draft.Name = true, "typed"
	if v, s, _ = draw(in); !v.Dirty || !strings.Contains(button(s, connectionview.RemoveProfile).Description, "包含未保存的修改") {
		t.Error("typing was not told", v.Dirty)
	}
	in.Query = "ALPHA"
	if v, s, p = draw(in); !v.Outside || len(p.Rows) != 1 || !button(s, connectionview.RemoveProfile).Disabled || button(s, connectionview.RemoveProfile).Reason != "请先显示此项" {
		t.Error("hidden", v.Outside, p.Rows)
	}
	// The execution profile is in use, and so is its server.
	for kind, target := range map[string]string{Connection: "alpha", Execution: "remote"} {
		draft := connectionform.NewDraft(h.profiles(), kind, target)
		_, s, p = draw(ProfileInput{Kind: kind, Target: target, Draft: draft, Saved: draft, Selected: true})
		remove = button(s, connectionview.RemoveProfile)
		if !remove.Disabled || !strings.HasPrefix(remove.Reason, "仍有 1 个来源") || len(p.Sources) != 1 || !slices.ContainsFunc(s.Menus(), func(m connectionview.Menu) bool {
			return m.Kind == connectionview.FollowReference && len(m.Choices) == 1
		}) {
			t.Error(kind, remove, p.Sources, s.Menus())
		}
	}
	if button(s, connectionview.RemoveProfile) == nil {
		t.Error("an existing profile cannot be removed")
	}
	fresh := connectionform.NewDraft(h.profiles(), Execution, connectionform.NewProfile)
	v, s, _ = draw(ProfileInput{Kind: Execution, Target: connectionform.NewProfile, Draft: fresh, Saved: fresh})
	if v.EditorTitle != "新增执行配置" || button(s, connectionview.RemoveProfile) != nil || button(s, connectionview.ProbeProfile) != nil || len(s.Fields()) != 3 {
		t.Error("new", v.EditorTitle, s.Fields())
	}
	fresh.Backend, fresh.Adapter = "ssh-git", "ssh-helper"
	if _, s, _ = draw(ProfileInput{Kind: Execution, Target: connectionform.NewProfile, Draft: fresh}); len(s.Fields()) != 6 {
		t.Error("over SSH", s.Fields())
	}
	h.edit(t, func(c *repocatalog.Catalog) error { return c.SetApplicationGit("") })
	_, s, _ = draw(ProfileInput{Kind: Execution, Target: repocatalog.LocalDefaultExecution})
	if remove = button(s, connectionview.RemoveProfile); !remove.Disabled || remove.Reason != "内置配置不能删除" {
		t.Error("built in", remove)
	}
	for want, p := range map[string]repocatalog.ExecutionProfile{
		"本地 Git · /g":               {Backend: repocatalog.LocalGit, Git: "/g"},
		"SSH + SFTP · g":            {Backend: repocatalog.SSHGit, Git: "g", Adapter: "ssh-native", Python: "p"},
		"Python helper · g · /py/3": {Backend: repocatalog.SSHGit, Git: "g", Adapter: "ssh-helper", Python: "/py/3"},
	} {
		if got := Summary(p, plainText); got != want {
			t.Error(got, want)
		}
	}
}

func TestProfileOrders(t *testing.T) {
	d := connectionform.Draft{Name: "n", Host: "h", User: "u", Port: "1", Backend: "ssh-git", Git: "g", Python: "p", Adapter: "ssh-native", Connection: "c"}
	local := d
	local.Backend = "local-git"
	tokens := connectionform.Tokens{Panel: "panel", Draft: "draft"}
	shown := func(kind, target string) connectionview.Values {
		return connectionview.Values{ProfileKind: kind, Target: target, PanelToken: "panel", DraftToken: "draft"}
	}
	outside, otherPanel, otherDraft := shown(Connection, "a"), shown(Connection, "a"), shown(Connection, "a")
	outside.Outside, otherPanel.PanelToken, otherDraft.DraftToken = true, "old", "old"
	remove := connectionui.Action{Kind: connectionview.RemoveProfile, Source: "menu"}
	probe, save := connectionui.Action{Kind: connectionview.ProbeProfile}, connectionui.Action{Kind: connectionview.ConfigureProfile}
	connection := map[string]any{"projectionToken": "panel", "name": "n", "host": "h", "user": "u", "port": "1"}
	named := map[string]any{"projectionToken": "panel", "name": "n", "host": "h", "user": "u", "port": "1", "target": "a"}
	execution := func(kind, adapter string) map[string]any {
		return map[string]any{"projectionToken": "panel", "name": "n", "kind": kind, "git": "g", "python": "p", "connection": "c", "adapter": adapter}
	}
	for i, c := range []struct {
		values connectionview.Values
		draft  connectionform.Draft
		action connectionui.Action
		want   connectionform.Order
	}{
		{shown(Connection, "a"), d, remove, connectionform.Order{Command: "connection.remove", Arguments: map[string]any{"projectionToken": "panel", "target": "a"}}},
		{shown(Execution, "a"), d, remove, connectionform.Order{Command: "execution.remove", Arguments: map[string]any{"projectionToken": "panel", "target": "a"}}},
		{shown(Connection, "a"), d, connectionui.Action{Kind: connectionview.RemoveProfile, Source: "button"}, connectionform.Order{}},
		{outside, d, remove, connectionform.Order{}}, {otherPanel, d, remove, connectionform.Order{}}, {otherDraft, d, remove, connectionform.Order{}},
		{shown(Connection, "new"), d, probe, connectionform.Order{Command: "connection.probe", Arguments: connection}},
		{shown(Connection, "a"), d, save, connectionform.Order{Command: "connection.configure", Arguments: named}},
		{shown(Execution, "new"), d, save, connectionform.Order{Command: "execution.configure", Arguments: execution("ssh-git", "ssh-native")}},
		{shown(Execution, "new"), local, save, connectionform.Order{Command: "execution.configure", Arguments: execution("local-git", "local")}},
		{shown(Execution, "a"), d, probe, connectionform.Order{}}, {shown("other", "a"), d, save, connectionform.Order{}},
	} {
		got, err := ProfileOrder(c.values, c.draft, tokens, c.action)
		if (err != nil) != (c.want.Command == "") || err == nil && fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Error(i, got, err)
		}
	}
}
