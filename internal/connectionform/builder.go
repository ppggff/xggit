package connectionform

import (
	"fmt"
	"strconv"

	"xggit/internal/connectionview"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// Builder collects the controls of one window.
type Builder struct {
	text     func(string) string
	lifetime func(key string) string
	fields   []connectionview.Field
	buttons  []connectionview.Button
	menus    []connectionview.Menu
}

// NewBuilder takes the texts of the window's language, and the function that
// says how long the input of a field lives.
func NewBuilder(text, lifetime func(string) string) *Builder {
	return &Builder{text: text, lifetime: lifetime}
}

// T is a text in the language of the window.
func (b *Builder) T(key string) string { return b.text(key) }

// Text adds a field for typing. The caller may change it until the next one.
func (b *Builder) Text(name, label, value, key, placeholder string) *connectionview.Field {
	return b.Add(connectionview.Field{Name: name, Label: b.text(label), Caption: b.text(label), Value: value, InputKey: key, Lifetime: b.lifetime(key), Placeholder: b.text(placeholder), Kind: connectionview.TextField})
}

// Choose adds a field with a list of choices.
func (b *Builder) Choose(name, label, value, caption string, choices []connectionview.Choice) *connectionview.Field {
	return b.Add(connectionview.Field{Name: name, Label: b.text(label), Value: value, Caption: caption, Kind: connectionview.MenuField, Fill: true, Choices: choices})
}

func (b *Builder) Add(field connectionview.Field) *connectionview.Field {
	b.fields = append(b.fields, field)
	return &b.fields[len(b.fields)-1]
}

func (b *Builder) Button(kind connectionview.ActionKind, label, value string, primary, disabled bool, group uint8) *connectionview.Button {
	b.buttons = append(b.buttons, connectionview.Button{Kind: kind, Value: value, Label: b.text(label), Key: fmt.Sprintf("%d:%s", kind, value), Primary: primary, Disabled: disabled, Group: group})
	return &b.buttons[len(b.buttons)-1]
}

func (b *Builder) Menu(menu connectionview.Menu) { b.menus = append(b.menus, menu) }

// Backends are the ways to run Git that a repository or a profile may choose.
func (b *Builder) Backends(name, label, value string) *connectionview.Field {
	caption := b.text("本地 Git")
	if value == "ssh-git" {
		caption = b.text("SSH")
	}
	return b.Choose(name, label, value, caption, []connectionview.Choice{{Value: "local-git", Label: b.text("本地 Git")}, {Value: "ssh-git", Label: b.text("SSH")}})
}

// Adapter adds how xggit works on an SSH server, and the program that one of
// the ways needs there.
func (b *Builder) Adapter(value, python, key, placeholder string) {
	label := "Python helper"
	if value == "ssh-native" {
		label = "SSH + SFTP"
	}
	field := b.Choose("adapter", "SSH 策略", value, label, []connectionview.Choice{{Value: "ssh-native", Label: "SSH + SFTP"}, {Value: "ssh-helper", Label: "Python helper"}})
	field.Accessible = b.text("SSH 策略")
	if value == "" || value == "ssh-helper" {
		b.Text("python", "远端 Python", python, key, placeholder)
	}
}

// Value is what a field is filled with.
type Value struct{ Name, Value string }

// Servers adds a menu of the servers that have been opened before. Choosing one
// fills the fields that it returns for that server.
func (b *Builder) Servers(servers []gitread.SSHConfig, after string, last bool) map[string][]Value {
	menu := connectionview.Menu{Kind: connectionview.ChooseSavedSSH, Key: "saved-ssh", Label: b.text("已有连接"), AfterField: after, AfterFields: last}
	filled := map[string][]Value{}
	for _, cfg := range servers {
		port := ""
		if cfg.Port > 0 {
			port = strconv.Itoa(cfg.Port)
		}
		id := cfg.ID()
		menu.Choices = append(menu.Choices, connectionview.Choice{Value: id, Label: id})
		filled[id] = []Value{{Name: "host", Value: cfg.Host}, {Name: "user", Value: cfg.User}, {Name: "port", Value: port}, {Name: "git", Value: cfg.Git}, {Name: "python", Value: cfg.Python}, {Name: "adapter", Value: cfg.EffectiveAdapter()}}
	}
	if len(menu.Choices) > 0 {
		b.Menu(menu)
	}
	return filled
}

// Connection adds the choice of a shared connection profile.
func (b *Builder) Connection(c repocatalog.Catalog, value, label string) {
	custom := b.text("自定义连接")
	name := custom
	if p, ok := c.Connections[value]; ok {
		name = p.Name
		if name == "" {
			name = p.Host
		}
	}
	choices := []connectionview.Choice{{Value: "", Label: custom}}
	for _, id := range repocatalog.SortedIDs(c.Connections) {
		p := c.Connections[id]
		choices = append(choices, connectionview.Choice{Value: id, Label: p.Name + " · " + p.Endpoint()})
	}
	b.Choose("connection", label, value, name, choices)
}

var labels = []string{
	"已打开", "未保存", "已保存来源", "编辑中", "搜索名称、用户、主机或端口", "搜索名称、后端或程序路径", "没有匹配的配置", "筛选外", "显示此项", "搜索名称或主机", "搜索配置名称", "我的仓库", "未归档", "输入主机后可测试连接", "填写远程绝对路径后可打开仓库", "浏览代码的来路", "本地 Git 仓库路径", "打开 SSH 仓库", "取消", "读取中…", "测试连接", "打开",
	"xggit 使用系统 SSH 配置。请先配置公钥登录，再测试连接。", "SSH 配置说明",
	"浏览…",
	"仓库管理", "登记仓库", "新增配置", "关闭管理窗口", "仓库", "连接配置", "执行配置", "连接", "执行环境", "搜索仓库", "搜索名称、分组或位置",
	"清除仓库搜索", "收藏", "已归档", "全部", "条目范围", "最近打开", "名称", "自定义顺序", "仓库排序", "仓库管理操作失败：", "仓库目录列表", "共享配置列表", "没有匹配的仓库", "关闭",
}

// Snapshot is the window with everything that has been added.
func (b *Builder) Snapshot(v connectionview.Values, rows []connectionview.Row, icons []connectionview.Icon) connectionview.Snapshot {
	texts := map[string]string{}
	for _, key := range labels {
		texts[key] = b.text(key)
	}
	return connectionview.New(v, b.fields, rows, b.buttons, b.menus, texts, icons)
}
