package detail

import (
	"fmt"
	"strconv"
	"strings"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/detailview"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/searchterm"
)

type ControlInput struct {
	cmdexec.Empty
	Value      string  `json:"value,omitempty"`
	Part       string  `json:"part,omitempty"`
	Parent     string  `json:"parent,omitempty"`
	Worktree   string  `json:"worktree,omitempty"`
	Scope      string  `json:"scope,omitempty"`
	Enabled    *bool   `json:"enabled,omitempty"`
	Mode       string  `json:"mode,omitempty"`
	Name       string  `json:"name,omitempty"`
	Repository string  `json:"repository,omitempty"`
	Page       string  `json:"page,omitempty"`
	Target     string  `json:"target,omitempty"`
	Kind       string  `json:"kind,omitempty"`
	Query      *string `json:"query,omitempty"`
	Panel      string  `json:"panel,omitempty"`
	Visible    *bool   `json:"visible,omitempty"`
	Expanded   *bool   `json:"expanded,omitempty"`
}

func (b *Frame) choices(mount Mount, working, disabled bool) []detailview.Choice {
	d, control := &b.Shown, mount.Control
	choices := []detailview.Choice{}
	addChoice := func(group, label, id string, args ControlInput, selected bool) {
		item := control(label, "", id, args, disabled)
		item.Selected = selected
		choices = append(choices, detailview.Choice{Group: group, Control: item})
	}
	if working {
		for _, scope := range []string{"staged", "unstaged", "untracked", "conflicts", "all"} {
			addChoice("working", b.ScopeLabel(scope), "comparison.configure", ControlInput{Scope: scope}, d.Scope == scope)
			if n, ok := d.Counts[scope]; ok {
				choices[len(choices)-1].Control.Count = strconv.Itoa(n)
			}
		}
	} else {
		for i, mode := range []string{"changes", "tree"} {
			addChoice("mode", []string{"变更", "文件树"}[i], "detail.mode", ControlInput{Mode: mode}, d.RequestedMode == i)
		}
		for i := range min(len(d.State.parts), 4) {
			addChoice("stash", []string{"整体", "已暂存", "未暂存", "未跟踪"}[i], "comparison.configure", ControlInput{Part: b.Parts[i]}, d.State.Part() == i)
		}
	}
	return choices
}
func (b *Frame) controls(mount Mount, v *detailview.Values, includeCommitInfo bool) ([]detailview.MenuItem, []detailview.Parent) {
	p, d := &b.Live, &b.Shown
	control, disabled := mount.Control, v.Disabled
	menus := []detailview.MenuItem{}
	addMenu := func(menu, label, id string, args ControlInput, off bool) {
		item := control(label, "", id, args, disabled || off)
		menus = append(menus, detailview.MenuItem{Menu: menu, Control: item})
		if v.Working && menu == "commit" {
			menus = append(menus, detailview.MenuItem{Menu: "working-overflow", Control: item})
		}
	}
	separator := func(menu string) {
		menus = append(menus, detailview.MenuItem{Menu: menu, Separator: true})
		if v.Working && menu == "commit" {
			menus = append(menus, detailview.MenuItem{Menu: "working-overflow", Separator: true})
		}
	}
	if !v.Working && len(d.State.parts) == 0 && len(d.Commit.Parents) > 1 && d.Selected != 2 && (d.Kind != pagekind.Compare || d.Visiting) {
		v.ParentMenu = detailview.Control{Key: "parents", Label: fmt.Sprintf(b.Text("父版本 %d"), d.State.Parent()+1)}
		parentIDs := d.Commit.Parents
		for i, id := range parentIDs {
			addMenu("parent", fmt.Sprintf(b.Text("父 %d · %s"), i+1, ParentID(id, parentIDs, b.HashLength)), "comparison.configure", ControlInput{Parent: strconv.Itoa(i + 1)}, false)
			menus[len(menus)-1].Control.Selected = d.State.Parent() == i
		}
	}
	infoLabel := "完整信息"
	if p.State.Info() {
		infoLabel = "收起信息"
	}
	v.Info = control(infoLabel, "info", "layout.panel", ControlInput{Panel: "commit-info", Visible: cmdexec.Bool(!p.State.Info())}, disabled || v.OID == "")
	bodyMatch := !p.State.Info() && b.TextFormat.BodyMatches(d.Commit)
	if bodyMatch {
		v.Info.Marker, v.Info.IconColor = b.TextFormat.Background, b.TextFormat.Foreground
	}
	if (!disabled || v.Frozen) && (v.Working || historyread.FixedRevision(d.Commit.OID) || historyread.FixedRevision(d.Comparison.New)) {
		if !disabled {
			mount.RegisterComments()
		}
		tip := "展开评论"
		if p.Notes {
			tip = "收起评论"
		}
		v.Comments = detailview.Control{Key: "collaboration-toggle", Label: b.Text("评论"), Tooltip: b.Text(tip), IconColor: b.DiscussionIcon, Selected: p.Notes}
		v.CommentsOpen = p.Notes && !v.ListOnly

		if v.CommentsOpen && includeCommitInfo {
			v.CommentsHeaderOnly, v.CommentsFit = mount.Comments()

		}
	}
	v.Info.Tooltip = b.Text("展开/收起完整 commit message、作者、提交者和父版本")
	if bodyMatch {
		v.Info.Tooltip = b.Text("提交正文有命中，展开查看")
	}
	if d.Commit.OID != "" {
		v.CopyHash = control("复制默认短 hash", "hash", "clipboard.copy", ControlInput{Kind: "short-hash", Target: d.Commit.OID}, disabled)
		v.CopyHash.Tooltip = fmt.Sprintf(b.Text("复制 hash · 默认 %d 位；完整 hash 见提交菜单"), b.HashLength)
		v.CopyMessage = control("复制完整 message", "copy", "clipboard.copy", ControlInput{Kind: "message", Target: d.Commit.OID}, disabled)
		v.CopyMessage.Tooltip = b.Text("复制完整 commit message")
	}
	if v.Working && v.Comments.Key != "" {
		menus = append(menus, detailview.MenuItem{Menu: "working-overflow", Control: v.Comments}, detailview.MenuItem{Menu: "working-overflow", Separator: true})
	}
	exportOff := d.FileBusy || d.DetailBusy || d.Comparison.Scope != "" || d.Comparison.Old == "" || d.Comparison.New == ""
	addMenu("commit", "生成 Diff…", "artifact.open", ControlInput{Kind: "diff"}, exportOff)
	addMenu("commit", "生成 Patch…", "artifact.open", ControlInput{Kind: "patch"}, exportOff)
	separator("commit")
	for i, kind := range []string{"message", "short-hash", "hash"} {
		addMenu("commit", []string{"复制完整 message", "复制默认短 hash", "复制完整 hash"}[i], "clipboard.copy", ControlInput{Kind: kind, Target: d.Commit.OID}, d.Commit.OID == "")
	}
	star := bookmark.Bookmark{Kind: "commit", Target: d.Commit.OID, Label: b.Short(d.Commit.OID) + " " + d.Commit.Subject()}
	addMenu("commit", "收藏 / 取消收藏", "favorite.set", ControlInput{Kind: star.Kind, Target: star.Target, Name: star.Label, Enabled: cmdexec.Bool(!b.Starred)}, d.Commit.OID == "")
	addMenu("commit", "交换比较方向", "comparison.swap", ControlInput{}, d.SwapBlocked())
	if p.Kind.Traits().Reading && !v.ListOnly {
		label, icon := "最大化详情", "expand"
		if p.State.Focused() {
			label, icon = "还原布局", "restore-detail"
		}
		v.Expand = control(label, icon, "layout.detail", ControlInput{Expanded: cmdexec.Bool(!p.State.Focused())}, disabled)
		v.Expand.Tooltip = b.Text(label)
	}
	metadata := d.Commit.Identity()
	for _, role := range []string{"author", "committer"} {
		name, email := d.Commit.Author, metadata.Email
		if role == "committer" {
			name, email = metadata.Committer, metadata.CommitterEmail
		}
		missing := strings.TrimSpace(name+email) == ""
		for i, mode := range []string{"current", "new"} {
			addMenu(role, []string{"在当前页筛选此身份", "在新标签页搜索此身份"}[i], "identity.search", ControlInput{Kind: role, Query: cmdexec.Text(searchterm.Identity(name, email)), Name: name, Mode: mode}, missing || mode == "current" && p.Kind.Traits().List != pagekind.Commits)
		}
		separator(role)
		addMenu(role, "复制姓名", "clipboard.copy", ControlInput{Kind: role + "-name", Target: d.Commit.OID}, name == "")
		addMenu(role, "复制邮箱", "clipboard.copy", ControlInput{Kind: role + "-email", Target: d.Commit.OID}, email == "")
	}
	parents := []detailview.Parent{}
	parentIDs := d.Commit.Parents
	for i, id := range parentIDs {
		// Parent links keep the existing main-history destination, fixed here.
		item := control("", "", "history.locate", ControlInput{Page: mount.MainPage(), Worktree: b.Worktree, Target: id}, disabled)
		parent := detailview.Parent{Label: b.Text("父提交 ") + id, Display: fmt.Sprintf(b.Text("父 %d · %s"), i+1, ParentID(id, parentIDs, b.HashLength)), Tooltip: id + "\n" + b.Text("点击定位父提交"), Key: item.Key, MenuKey: "parent-copy:" + id}
		if i == d.State.Parent() && v.ParentMenu.Key != "" {
			parent.Current = b.Text("当前基准")
		}
		addMenu(parent.MenuKey, "复制完整 hash", "clipboard.copy", ControlInput{Kind: "hash", Target: id}, false)
		parents = append(parents, parent)
	}
	return menus, parents
}
func (b *Frame) labels() ([]detailview.Icon, []detailview.Label) {
	d := &b.Shown
	icons := []detailview.Icon{}
	for _, name := range []string{"info", "hash", "copy", "expand", "restore-detail", "more", "discussion"} {
		icons = append(icons, detailview.Icon{Name: name, SVG: b.Icons[name]})
	}
	empty := "选择一个或两个提交查看详情"
	if d.Selected > 2 {
		empty = ""
	}
	labels := []detailview.Label{}
	for _, entry := range []struct{ key, text string }{{"empty", empty}, {"commit", "提交"}, {"info-body", "完整提交信息正文"}, {"separator", "提交信息分隔线"}, {"parent-prefix", "父提交 "}} {
		labels = append(labels, detailview.Label{Key: entry.key, Text: b.Text(entry.text)})
	}
	return icons, labels
}
