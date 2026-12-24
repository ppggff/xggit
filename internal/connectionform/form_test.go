package connectionform

import (
	"testing"

	"xggit/internal/connectionview"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func TestAddressResolves(t *testing.T) {
	for _, c := range []struct {
		in       Address
		want     gitread.SSHConfig
		location bool
		fails    bool
	}{
		{in: Address{Host: " h ", User: " u ", Port: "22", Git: " /g ", Adapter: "ssh-native", Python: "bad-relative"}, want: gitread.SSHConfig{Host: "h", User: "u", Port: 22, Git: "/g", Adapter: "ssh-native"}},
		{in: Address{Host: "h", Path: "/a/../b", Python: "python3"}, want: gitread.SSHConfig{Host: "h", Python: "python3"}, location: true},
		{in: Address{Host: "h", Adapter: "ssh-helper", Python: "bad-relative/x"}, fails: true},
		{in: Address{Host: "h", Port: "0"}, fails: true},
		{in: Address{Host: "h", Port: "65536"}, fails: true},
		{in: Address{Host: "h", Port: "x"}, fails: true},
		{in: Address{Host: "h", Path: "relative"}, fails: true},
		{in: Address{Host: "h", Path: "/a\nb"}, fails: true},
		{in: Address{}, fails: true},
	} {
		got, location, err := c.in.Resolve()
		if (err != nil) != c.fails || err == nil && got != c.want || (location != "") != c.location {
			t.Error(c.in, got, location, err)
		}
		if c.in.Port != "" && err != nil && err.Error() != "SSH 端口无效" {
			t.Error("the window finds the field by this text", err)
		}
		if c.location && location != got.Location("/b") {
			t.Error("the path was not cleaned", location)
		}
	}
}

func TestDraftBeginsWithItsProfile(t *testing.T) {
	c := repocatalog.Catalog{
		Connections: map[string]repocatalog.ConnectionProfile{"c": {Name: "C", Host: "h", User: "u", Port: 22}, "bare": {Host: "b"}},
		Executions:  map[string]repocatalog.ExecutionProfile{"e": {Name: "E", Backend: repocatalog.SSHGit, Git: "g", Python: "p", Adapter: "ssh-helper"}},
	}
	fresh := Draft{Backend: "local-git", Python: "python3", Adapter: "ssh-native"}
	connection, bare := fresh, fresh
	connection.Name, connection.Host, connection.User, connection.Port = "C", "h", "u", "22"
	bare.Host = "b"
	for _, v := range []struct {
		kind, target string
		want         Draft
	}{
		{"connection", "c", connection}, {"connection", "bare", bare}, {"connection", NewProfile, fresh}, {"execution", NewProfile, fresh}, {"execution", "c", fresh},
		{"execution", "e", Draft{Name: "E", Backend: "ssh-git", Git: "g", Python: "p", Adapter: "ssh-helper"}},
	} {
		if got := NewDraft(c, v.kind, v.target); got != v.want {
			t.Error(v.kind, v.target, got)
		}
	}
	if Target("") != NewProfile || Target("c") != "c" || Key("a", "b") != "a/b" {
		t.Error("names of a draft")
	}
}

func builder() *Builder {
	return NewBuilder(func(s string) string { return "t:" + s }, func(key string) string { return "life:" + key })
}

func values(choices []connectionview.Choice) (all string) {
	for _, c := range choices {
		all += c.Value + "=" + c.Label + ";"
	}
	return all
}

func TestSharedControls(t *testing.T) {
	b := builder()
	if f := b.Text("host", "主机", "v", "ssh/host", "hint"); f.Name != "host" || f.Label != "t:主机" || f.Caption != "t:主机" || f.Value != "v" || f.InputKey != "ssh/host" || f.Lifetime != "life:ssh/host" || f.Placeholder != "t:hint" || f.Kind != connectionview.TextField {
		t.Error(f)
	}
	if f := b.Backends("mode", "后端", "ssh-git"); f.Caption != "t:SSH" || f.Kind != connectionview.MenuField || values(f.Choices) != "local-git=t:本地 Git;ssh-git=t:SSH;" {
		t.Error(f)
	}
	if f := b.Backends("mode", "后端", "local-git"); f.Caption != "t:本地 Git" {
		t.Error(f)
	}
	for adapter, python := range map[string]bool{"": true, "ssh-helper": true, "ssh-native": false} {
		b := builder()
		b.Adapter(adapter, "py", "ssh/python", "")
		if (len(b.fields) == 2) != python || b.fields[0].Accessible != "t:SSH 策略" || (b.fields[0].Caption == "SSH + SFTP") == python {
			t.Error(adapter, b.fields)
		}
	}
	c := repocatalog.Catalog{Connections: map[string]repocatalog.ConnectionProfile{"b": {Host: "hb"}, "a": {Name: "A", Host: "ha"}}}
	for value, caption := range map[string]string{"": "t:自定义连接", "a": "A", "b": "hb", "gone": "t:自定义连接"} {
		b := builder()
		b.Connection(c, value, "连接")
		if f := b.fields[0]; f.Caption != caption || len(f.Choices) != 3 || f.Choices[0].Value != "" || f.Choices[1].Value != "a" || f.Choices[2].Value != "b" {
			t.Error(value, f)
		}
	}
	first, second := b.Button(connectionview.ProbeProfile, "测试", "x", true, false, 2), b.Button(connectionview.ProbeProfile, "测试", "y", false, true, 0)
	if first.Label != "t:测试" || !first.Primary || first.Disabled || first.Group != 2 || !second.Disabled || first.Key == second.Key {
		t.Error(first, second)
	}
}

func TestRememberedServersFillTheAddress(t *testing.T) {
	b := builder()
	servers := []gitread.SSHConfig{{Host: "a", User: "u", Port: 22, Git: "g", Python: "p", Adapter: "ssh-helper"}, {Host: "b"}}
	filled := b.Servers(servers, "", true)
	if len(filled) != 2 || len(builder().Servers(nil, "", true)) != 0 {
		t.Fatal(filled)
	}
	got := map[string]string{}
	for _, v := range filled[servers[0].ID()] {
		got[v.Name] = v.Value
	}
	for name, want := range map[string]string{"host": "a", "user": "u", "port": "22", "git": "g", "python": "p", "adapter": "ssh-helper"} {
		if got[name] != want {
			t.Error(name, got[name])
		}
	}
	got = map[string]string{}
	for _, v := range filled[servers[1].ID()] {
		got[v.Name] = v.Value
	}
	if port, ok := got["port"]; got["host"] != "b" || port != "" || !ok {
		t.Error("a server without a port keeps the old one", got)
	}
}
