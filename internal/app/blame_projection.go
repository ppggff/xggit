package app

import (
	"path/filepath"
	"strings"
	"xggit/internal/blamestate"
	"xggit/internal/blameview"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/preferences"
	"xggit/internal/typeface"

	"github.com/egoist/mygo/ui"
)

type blameFrame struct {
	owner                  *session
	page                   *page
	guard                  cmdkernel.Guard
	scene, document, token string
	model                  blameview.Snapshot
	requests               map[string]UICommandRequest
}

func (a *App) blameScene(s *session, p *page) string {
	return a.pageMountScene("blame", s, p)
}
func (a *App) blameFrameToken(s *session, p *page) string {
	return cmdkernel.Key([]any{a.blameScene(s, p), resultProjectionToken(p), resultSelectionToken(p), p.blame.Version(), a.tabLayouts[p.kind].revision, p.primaryJob.Busy, p.primaryJob.Err, p.loadingSnapshot, a.navigationMenuToken(s), a.prefs.Font, a.prefs.FontSize, a.prefs.Typefaces["blame"], a.prefs.TabSize, a.prefs.HashLength, a.effectiveReadingOptions(p).ShowWhitespace, a.prefs.BlameWrap})
}
func (a *App) blameFrameValid(f blameFrame) bool {
	return !a.closing && f.owner != nil && f.page != nil && a.current() == f.owner && f.owner.current() == f.page && f.guard.Matches(a.liveOpenPageGuard(f.owner, f.page)) && f.document == resultProjectionToken(f.page) && f.token == a.blameFrameToken(f.owner, f.page)
}
func (a *App) projectBlame(c *ui.Context, s *session, p *page) blameFrame {
	// Initializing the existing result identity does not execute a user action.
	document := resultProjectionToken(p)
	f := blameFrame{owner: s, page: p, guard: a.historyOwnerGuard(s, p), scene: a.blameScene(s, p), document: document, requests: map[string]UICommandRequest{}}
	f.token = a.blameFrameToken(s, p)
	lines, row := p.blame.Lines(), p.blame.Row()
	values := blameview.Values{NoRowHover: a.prefs.NoListHover("blame"), Scene: f.scene, Token: f.token, ProjectionToken: document, SelectionToken: resultSelectionToken(p), Selected: row, Disabled: p.loadingSnapshot || p.primaryJob.Busy || p.restoring(), Ready: primaryPageReady(p), PreviousDisabled: row < 0 || p.blame.GroupRow(-1) == row, NextDisabled: len(lines) == 0 || p.blame.GroupRow(1) == row, OpenDisabled: row < 0 || row >= len(lines), Delivery: p.blame.Delivery()}
	if !values.OpenDisabled {
		values.OpenDisabled = !blamestate.Navigable(lines[row].OID)
	}
	font, size := typeface.Of(a.prefs.Typefaces, "blame", a.prefs.Font, a.prefs.FontSize)
	options := blameview.Options{Wrap: a.prefs.BlameWrap, Font: font, FontSize: size, TabSize: a.prefs.TabSize, HashLength: preferences.HashLength(a.prefs.HashLength), ShowWhitespace: a.effectiveReadingOptions(p).ShowWhitespace, Theme: *a.colors.Code(c.Theme()), UpIcon: appIcons["up"], DownIcon: appIcons["down"]}
	columns := historyColumnValues(a.tabLayouts[p.kind].Primary)
	reading := blameview.Reading{Version: p.blame.Version(), LayoutVersion: a.tabLayouts[p.kind].revision, Position: p.blame.Position(), Order: columns.Order}
	for _, w := range columns.Widths {
		reading.Widths = append(reading.Widths, blameview.ColumnWidth{ID: w.ID, Width: w.Width})
	}
	labels := []blameview.Label{{Key: "basename", Text: filepath.Base(p.currentPath)}, {Key: "error", Text: jobErrorFor(c, &p.primaryJob)}}
	for _, label := range []struct{ key, text string }{{"previous", "上一归因段"}, {"previous-tip", "上一归因段 · ⌥↑"}, {"next", "下一归因段"}, {"next-tip", "下一归因段 · ⌥↓"}, {"open", "定位归因"}, {"open-tip", "打开选中行的归因提交；也可双击或按回车"}, {"commit", "提交"}, {"author", "作者"}, {"line", "行"}, {"text", "内容"}, {"list", "Blame 列表"}, {"uncommitted", "未提交"}, {"open-commit", "定位到提交 · "}, {"search-author", "搜索作者"}, {"search-committer", "搜索提交者"}, {"author-prefix", "作者："}, {"committer-prefix", "\n提交者："}, {"missing", "未记录"}} {
		labels = append(labels, blameview.Label{Key: label.key, Text: tr(c, label.text)})
	}
	seen := map[string]bool{}
	menus := []blameview.PersonMenu{}
	for _, line := range lines {
		for _, role := range []string{"author", "committer"} {
			key := blamestate.PersonKey(line.OID, role)
			if seen[key] {
				continue
			}
			seen[key] = true
			name, email := line.Author, line.Email
			if role == "committer" {
				name, email = line.Committer, line.CommitterEmail
			}
			missing := strings.TrimSpace(name+email) == ""
			items := []blameview.MenuItem{
				f.item(tr(c, "在当前页筛选此身份"), "identity.search", cmdexec.Args{Kind: role, Query: cmdexec.Text(identityQuery(name, email)), Name: name, Mode: "current"}, true),
				f.item(tr(c, "在新标签页搜索此身份"), "identity.search", cmdexec.Args{Kind: role, Query: cmdexec.Text(identityQuery(name, email)), Name: name, Mode: "new"}, missing),
				{Separator: true}, f.item(tr(c, "复制姓名"), "clipboard.copy", cmdexec.Args{Kind: role + "-name", Target: line.OID}, name == ""), f.item(tr(c, "复制邮箱"), "clipboard.copy", cmdexec.Args{Kind: role + "-email", Target: line.OID}, email == "")}
			menus = append(menus, blameview.PersonMenu{Key: key, Items: items})
		}
	}
	f.model = blameview.New(values, options, p.blame.Document(blameview.DocumentValues{ID: document, Path: p.currentPath, Revision: p.sourceRev}), reading, labels, menus)
	return f
}
func (f *blameFrame) item(label, id string, args cmdexec.Args, disabled bool) blameview.MenuItem {
	args.Repository, args.Page = f.owner.repo.Identity(), f.page.id
	request := UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: "menu"}
	key := id + ":" + cmdkernel.Key(request.Arguments)
	f.requests[key] = request
	return blameview.MenuItem{Key: key, Label: label, Disabled: disabled}
}
