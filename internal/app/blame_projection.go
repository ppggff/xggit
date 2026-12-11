package app

import (
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"strings"
	"xggit/internal/blameview"
)

type blameFrame struct {
	owner                  *session
	page                   *page
	guard                  commandKernelGuard
	scene, document, token string
	model                  blameview.Snapshot
	requests               map[string]UICommandRequest
}

func (a *App) blameScene(s *session, p *page) string {
	return a.pageMountScene("blame", s, p)
}
func (a *App) blameFrameToken(s *session, p *page) string {
	return preferenceKey([]any{a.blameScene(s, p), resultProjectionToken(p), resultSelectionToken(p), p.blameReadingVersion, a.tabLayouts[p.kind].revision, p.historyJob.busy, p.historyJob.err, p.loadingSnapshot, a.navigationMenuToken(s), a.prefs.Font, a.prefs.FontSize, a.prefs.Typefaces["blame"], a.prefs.TabSize, a.prefs.HashLength, a.effectiveReadingOptions(p).ShowWhitespace, a.prefs.BlameWrap})
}
func (a *App) blameFrameValid(f blameFrame) bool {
	return !a.closing && f.owner != nil && f.page != nil && a.current() == f.owner && f.owner.current() == f.page && f.guard.matches(a.liveOpenPageGuard(f.owner, f.page)) && f.document == resultProjectionToken(f.page) && f.token == a.blameFrameToken(f.owner, f.page)
}
func (a *App) projectBlame(c *ui.Context, s *session, p *page) blameFrame {
	// Initializing the existing result identity does not execute a user action.
	document := resultProjectionToken(p)
	f := blameFrame{owner: s, page: p, guard: a.historyOwnerGuard(s, p), scene: a.blameScene(s, p), document: document, requests: map[string]UICommandRequest{}}
	f.token = a.blameFrameToken(s, p)
	if p.blameDocument.Values().ID != document {
		rows := make([]blameview.Row, len(p.blame))
		for i, line := range p.blame {
			rows[i] = blameview.Row{Line: line.Line, OID: line.OID, Author: line.Author, Email: line.Email, Committer: line.Committer, CommitterEmail: line.CommitterEmail, Text: line.Text, Navigable: navigableBlameOID(line.OID), AuthorMenu: blamePersonKey(line.OID, "author"), CommitterMenu: blamePersonKey(line.OID, "committer")}
			if i < len(p.blameTokens) {
				rows[i].Tokens = p.blameTokens[i]
			}
		}
		p.blameDocument = blameview.NewDocument(blameview.DocumentValues{ID: document, Path: p.currentPath, Revision: p.sourceRev}, rows)
	}
	values := blameview.Values{NoRowHover: a.prefs.noListHover("blame"), Scene: f.scene, Token: f.token, ProjectionToken: document, SelectionToken: resultSelectionToken(p), Selected: p.blameRow, Disabled: p.loadingSnapshot || p.historyJob.busy || p.restoreIdentity != nil, Ready: primaryPageReady(p), PreviousDisabled: p.blameRow < 0 || blameGroupRow(p, -1) == p.blameRow, NextDisabled: len(p.blame) == 0 || blameGroupRow(p, 1) == p.blameRow, OpenDisabled: p.blameRow < 0 || p.blameRow >= len(p.blame)}
	if !values.OpenDisabled {
		values.OpenDisabled = !navigableBlameOID(p.blame[p.blameRow].OID)
	}
	if p.blameDelivery.Version == p.blameReadingVersion {
		values.Delivery = p.blameDelivery
	}
	font, size := a.prefs.regionFont("blame", a.prefs.Font, a.prefs.FontSize)
	options := blameview.Options{Wrap: a.prefs.BlameWrap, Font: font, FontSize: size, TabSize: a.prefs.TabSize, HashLength: hashLength(a.prefs.HashLength), ShowWhitespace: a.effectiveReadingOptions(p).ShowWhitespace, Theme: *a.customCodeTheme(c), UpIcon: appIcons["up"], DownIcon: appIcons["down"]}
	columns := historyColumnValues(a.tabLayouts[p.kind].Primary)
	reading := blameview.Reading{Version: p.blameReadingVersion, LayoutVersion: a.tabLayouts[p.kind].revision, Position: p.blamePosition, Order: columns.Order}
	for _, w := range columns.Widths {
		reading.Widths = append(reading.Widths, blameview.ColumnWidth{ID: w.ID, Width: w.Width})
	}
	labels := []blameview.Label{{Key: "basename", Text: filepath.Base(p.currentPath)}, {Key: "error", Text: jobErrorFor(c, &p.historyJob)}}
	for _, label := range []struct{ key, text string }{{"previous", "上一归因段"}, {"previous-tip", "上一归因段 · ⌥↑"}, {"next", "下一归因段"}, {"next-tip", "下一归因段 · ⌥↓"}, {"open", "定位归因"}, {"open-tip", "打开选中行的归因提交；也可双击或按回车"}, {"commit", "提交"}, {"author", "作者"}, {"line", "行"}, {"text", "内容"}, {"list", "Blame 列表"}, {"uncommitted", "未提交"}, {"open-commit", "定位到提交 · "}, {"search-author", "搜索作者"}, {"search-committer", "搜索提交者"}, {"author-prefix", "作者："}, {"committer-prefix", "\n提交者："}, {"missing", "未记录"}} {
		labels = append(labels, blameview.Label{Key: label.key, Text: tr(c, label.text)})
	}
	seen := map[string]bool{}
	menus := []blameview.PersonMenu{}
	for _, line := range p.blame {
		for _, role := range []string{"author", "committer"} {
			key := blamePersonKey(line.OID, role)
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
				f.item(tr(c, "在当前页筛选此身份"), "identity.search", uiCommandArgs{Kind: role, Query: uiText(identityQuery(name, email)), Name: name, Mode: "current"}, true),
				f.item(tr(c, "在新标签页搜索此身份"), "identity.search", uiCommandArgs{Kind: role, Query: uiText(identityQuery(name, email)), Name: name, Mode: "new"}, missing),
				{Separator: true}, f.item(tr(c, "复制姓名"), "clipboard.copy", uiCommandArgs{Kind: role + "-name", Target: line.OID}, name == ""), f.item(tr(c, "复制邮箱"), "clipboard.copy", uiCommandArgs{Kind: role + "-email", Target: line.OID}, email == "")}
			menus = append(menus, blameview.PersonMenu{Key: key, Items: items})
		}
	}
	f.model = blameview.New(values, options, p.blameDocument, reading, labels, menus)
	return f
}
func blamePersonKey(oid, role string) string { return oid + ":" + role }
func (f *blameFrame) item(label, id string, args uiCommandArgs, disabled bool) blameview.MenuItem {
	args.Repository, args.Page = f.owner.repo.Identity(), f.page.id
	request := UICommandRequest{Version: UICommandSchema, ID: id, Arguments: commandArguments(args), Source: "menu"}
	key := id + ":" + preferenceKey(request.Arguments)
	f.requests[key] = request
	return blameview.MenuItem{Key: key, Label: label, Disabled: disabled}
}
