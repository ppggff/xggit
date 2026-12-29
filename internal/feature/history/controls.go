package history

import (
	"slices"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/historyview"
	"xggit/internal/navigationview"
	"xggit/internal/refname"
	"xggit/internal/searchterm"
)

type MenuInput struct {
	cmdexec.Empty
	Format          string  `json:"format,omitempty"`
	OnlyFile        *bool   `json:"onlyFile,omitempty"`
	Follow          *bool   `json:"follow,omitempty"`
	Job             string  `json:"job,omitempty"`
	Generation      string  `json:"generation,omitempty"`
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Sort            string  `json:"sort,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	Name            string  `json:"name,omitempty"`
	Direction       string  `json:"direction,omitempty"`
	Repository      string  `json:"repository,omitempty"`
	Page            string  `json:"page,omitempty"`
	Target          string  `json:"target,omitempty"`
	Path            string  `json:"path,omitempty"`
	Kind            string  `json:"kind,omitempty"`
	Query           *string `json:"query,omitempty"`
	Panel           string  `json:"panel,omitempty"`
	Visible         *bool   `json:"visible,omitempty"`
	Regexp          *bool   `json:"regexp,omitempty"`
	Since           string  `json:"since,omitempty"`
	Until           string  `json:"until,omitempty"`
}

// Controls exists only during projection. Register gives an item an opaque
// address on the host, without exposing the page, command table or executor.
type Controls struct {
	Text        func(string) string
	Register    func(label, id string, args MenuInput, disabled, checked bool) navigationview.MenuItem
	EditBlocked bool
}

type MenuStatus struct {
	HasHistory, Empty, Selected, Busy, Exporting bool
}

func (f Controls) Item(label, id string, args MenuInput, disabled, checked bool) historyview.MenuItem {
	if f.EditBlocked {
		switch id {
		case "history.find", "history.search", "history.filter.add", "history.filters.clear":
			disabled = true
		}
	}
	item := f.Register(label, id, args, disabled, checked)
	return historyview.MenuItem{Key: item.Key, Label: item.Label, Disabled: item.Disabled, Checked: item.Checked}
}

func (f Controls) Control(label, icon, id string, args MenuInput, disabled, selected bool) historyview.Control {
	item := f.Item(label, id, args, disabled, selected)
	return historyview.Control{Key: item.Key, Label: label, Tooltip: label, Icon: icon, Disabled: item.Disabled, Selected: selected}
}

func (f Controls) identityMenu(co gitread.Commit, role string, available bool) []historyview.MenuItem {
	id := co.Identity()
	name, email, prefix := co.Author, id.Email, "author"
	if role == "committer" {
		name, email, prefix = id.Committer, id.CommitterEmail, "committer"
	}
	missing := !co.SummaryOnly && strings.TrimSpace(name+email) == ""
	target := ""
	query := cmdexec.Text(searchterm.Identity(name, email))
	if co.SummaryOnly {
		target, query = co.OID, nil
	}
	return []historyview.MenuItem{
		f.Item(f.Text("在当前页筛选此身份"), "identity.search", MenuInput{Kind: role, Target: target, Query: query, Name: name, Mode: "current"}, missing || !available, false),
		f.Item(f.Text("在新标签页搜索此身份"), "identity.search", MenuInput{Kind: role, Target: target, Query: query, Name: name, Mode: "new"}, missing, false),
		{Separator: true}, f.Item(f.Text("复制姓名"), "clipboard.copy", MenuInput{Kind: prefix + "-name", Target: co.OID}, !co.SummaryOnly && name == "", false), f.Item(f.Text("复制邮箱"), "clipboard.copy", MenuInput{Kind: prefix + "-email", Target: co.OID}, !co.SummaryOnly && email == "", false),
	}
}

func (f Controls) ResultMenu(status MenuStatus) []historyview.MenuItem {
	empty, selected, busy := status.Empty, !status.Selected, status.Busy
	items := []historyview.MenuItem{f.Item(f.Text("所选结果在新标签页打开"), "results.open", MenuInput{}, selected || busy, false), {Separator: true}}
	for _, format := range []string{"csv", "json"} {
		for _, mode := range []string{"all", "selected"} {
			label := "导出全部结果 · CSV…"
			if mode == "selected" {
				label = "导出所选结果 · CSV…"
			}
			if format == "json" {
				label = strings.Replace(label, "CSV", "JSON", 1)
			}
			disabled := empty
			if mode == "selected" {
				disabled = selected
			}
			items = append(items, f.Item(f.Text(label), "results.export", MenuInput{Mode: mode, Format: format}, disabled || busy || status.Exporting, false))
		}
	}
	return items
}

func (f Controls) RowMenus(status MenuStatus, co gitread.Commit, refs []refname.Badge, reference func(refname.Badge) []navigationview.MenuItem) ([]historyview.MenuItem, []historyview.MenuItem) {
	items := []historyview.MenuItem{}
	for _, entry := range []struct{ label, kind string }{{"复制完整 message", "message"}, {"复制默认短 hash", "short-hash"}, {"复制完整 hash", "hash"}} {
		items = append(items, f.Item(f.Text(entry.label), "clipboard.copy", MenuInput{Kind: entry.kind, Target: co.OID}, false, false))
	}
	items = append(items, f.Item(f.Text("在新标签页查看相关分支 / tag"), "history.related.open", MenuInput{Target: co.OID}, !historyread.FixedRevision(co.OID), false))
	items = append(items, f.Item(f.Text("完整提交信息"), "message.open", MenuInput{Target: co.OID}, false, false))
	identity := []historyview.MenuItem{{Label: f.Text("搜索作者"), Children: f.identityMenu(co, "author", status.HasHistory)}, {Label: f.Text("搜索提交者"), Children: f.identityMenu(co, "committer", status.HasHistory)}}
	normal := append(slices.Clone(items), identity...)
	author := append(f.identityMenu(co, "author", status.HasHistory), historyview.MenuItem{Separator: true})
	author = append(author, items...)
	referenceItems := []historyview.MenuItem{}
	for _, badge := range refs {
		referenceItems = append(referenceItems, historyview.MenuItem{Label: badge.Text(), Children: MenuValues(reference(badge))})
	}
	finish := func(base []historyview.MenuItem) []historyview.MenuItem {
		if len(referenceItems) > 0 {
			base = append(base, historyview.MenuItem{Separator: true})
			base = append(base, referenceItems...)
		}
		base = append(base, historyview.MenuItem{Separator: true})
		disabled := co.Shallow && len(co.Parents) == 0
		for _, kind := range []string{"diff", "patch"} {
			label := "生成 Diff…"
			if kind == "patch" {
				label = "生成 Patch…"
			}
			base = append(base, f.Item(f.Text(label), "artifact.open", MenuInput{Kind: kind, Target: co.OID}, disabled, false))
		}
		base = append(base, historyview.MenuItem{Separator: true})
		base = append(base, f.ResultMenu(status)...)
		return base
	}
	return finish(normal), finish(author)
}
