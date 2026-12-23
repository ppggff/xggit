package app

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
	"xggit/internal/detailui"
	"xggit/internal/detailview"
	"xggit/internal/gitread"
	"xggit/internal/pageui"
	"xggit/internal/viewui"
)

type detailFrame struct {
	comments      collaborationview.Model
	owner         *session
	page, display *page
	guard         commandKernelGuard
	scene, token  string
	model         detailview.Snapshot
	workspace     detailview.Workspace
	requests      map[string]UICommandRequest
}

func (a *App) detailScene(s *session, p *page) string {
	return a.pageMountScene("detail", s, p)
}

func detailsPanelAvailable(p *page) bool {
	if p == nil || p.restore != nil || p.restoreDetail != nil || p.restoreIdentity != nil {
		return false
	}
	switch p.kind {
	case "working", "stash":
		return len(p.roots) > 0
	case "search":
		return len(p.matches) > 0
	case "todo":
		return p.collaboration.Editing == "" || p.detailsHidden
	case "compare":
		return p.comparisonInspection != nil || p.explicitCommitComparison()
	case "history", "file", "revision":
		return renderedDetailPage(p).commit.OID != ""
	}
	return false
}
func (a *App) detailFrameToken(s *session, p *page) string {
	d := renderedDetailPage(p)
	return preferenceKey([]any{a.detailScene(s, p), p.selected.revision, p.commit.OID, p.comparison, p.comparisonOnly, p.comparisonHistoryObservation(), p.scope, p.parent, p.stashPart, requestedDetailMode(p), p.currentPath, p.infoOpen, p.comparisonMetadata, p.collaboration.Open, p.filesHidden, p.detailsHidden, p.detailFocus, p.infoReadingVersion, p.restore != nil, p.restoreIdentity != nil, p.restoreDetail != nil, p.selectionPending, p.detailJob.seq, p.detailJob.busy, p.fileJob.seq, p.fileJob.busy, p.historyJob.seq, p.historyJob.busy, infoDocumentIdentity(d), d.loadingSnapshot, a.prefs.History, a.prefs.Files, a.layoutSize("commit-info", p), a.prefs.HashLength, bookmarkIndex(a.prefs.Stars[s.repo.Identity()], Bookmark{Kind: "commit", Target: d.commit.OID})})
}
func (a *App) parentShort(id string, parents []string) string {
	n := len(a.short(id))
	for _, other := range parents {
		if other == id {
			continue
		}
		for n < len(id) && strings.HasPrefix(other, id[:n]) {
			n++
		}
	}
	return id[:n]
}

func (p *page) visibleWorkingCounts() map[string]int {
	if p.kind != "working" || p.loadingSnapshot || p.detailJob.busy || p.detailJob.err != "" || p.externalDirty || p.refreshPending {
		return nil
	}
	return p.workingCounts
}

func (a *App) projectDetail(c *ui.Context, s *session, p *page, includeCommitInfo bool) detailFrame {
	d := renderedDetailPage(p)
	f := detailFrame{owner: s, page: p, display: d, guard: a.historyOwnerGuard(s, p), scene: a.detailScene(s, p), token: a.detailFrameToken(s, p), requests: map[string]UICommandRequest{}}
	control := func(label, icon, id string, args uiCommandArgs, disabled bool) detailview.Control {
		definition, _ := findCommand(id)
		for _, parameter := range definition.Parameters {
			if parameter.Name == "repository" && args.Repository == "" {
				args.Repository = a.repositoryCommandKey(s)
			}
			if parameter.Name == "page" && args.Page == "" {
				args.Page = p.id
			}
		}
		data, argumentKey := controlArguments(args)
		key := id + ":" + argumentKey
		if !disabled {
			f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: id, Arguments: data, Source: "button"}
		}
		color := paletteIcon(c, icon, a)
		if widgetDecorated(c, "icon", a) {
			color = paletteWidget(c, "icon", a)
		}
		return detailview.Control{Key: key, Label: tr(c, label), Tooltip: tr(c, label), Icon: icon, IconColor: color, Disabled: disabled}
	}
	w := detailview.Workspace{Scene: f.scene, Token: f.token, HasHistory: hasHistory(p) || p.kind == "compare" && (p.comparisonInspection != nil || p.explicitCommitComparison()), DetailsHidden: p.detailsHidden, DetailFocus: p.detailFocus, History: a.prefs.History}
	w.CompactHistory = p.kind == "compare" && p.comparisonCompact && !p.comparisonHistoryOpen && p.hasComparisonTable()
	if p.kind == "todo" {
		w.MarkLayers = a.cliTodoMarkLayers(s, p)
	}
	if p.notice != "" && !(p.kind == "revision" && p.notice == "此页显示目标提交及其祖先；原历史筛选条件已保留。") {
		w.Notice = tr(c, p.notice)
	}
	if p.restoreIdentity != nil {
		w.Restoring, w.RestorePath, w.RestoreError = true, tr(c, "恢复页面：")+p.restoreIdentity.Path, jobErrorFor(c, &p.historyJob)
	}
	disabled := detailTargetPending(p) || d.loadingSnapshot || p.restoreDetail != nil || p.restoreIdentity != nil || p.restore != nil
	v := detailview.Values{Scene: f.scene, Token: f.token, DocumentID: infoDocumentIdentity(d), ReadingVersion: d.infoReadingVersion, Reading: d.infoReadingValue(), HasHistory: w.HasHistory, Empty: hasHistory(d) && d.commit.OID == "", Disabled: disabled, Working: d.kind == "working", FilesHidden: p.filesHidden, InfoOpen: p.infoOpen, Files: a.prefs.Files, CommitInfoHeight: a.layoutSize("commit-info", p), Background: a.customThemeRegion(c.Theme(), "detail"), MenuBorder: paletteWidget(c, "action.border", a), MenuDecorated: widgetDecorated(c, "action.border", a), Comparison: comparisonLabel(a, d), ComparisonTooltip: comparisonIdentity(d), OID: d.commit.OID, Subject: d.commit.Subject(), Message: d.commit.Message, Author: d.commit.Author, AuthorEmail: d.commit.Identity().Email, Avatars: a.avatarProjection(c, p), AuthorTooltip: personTooltip(d.commit, c.Locale()), Date: time.Unix(d.commit.Time, 0).Format("2006-01-02"), DateTooltip: dateTooltip(d.commit, time.Now(), c.Locale()), Error: jobErrorFor(c, &p.detailJob)}
	v.Font, v.FontSize = a.prefs.regionFont("detail", "", 0)
	if detailTargetPending(p) && d == p && !p.detailJob.busy {
		v.BodyPlaceholder = tr(c, "当前目标尚未载入")
	}
	v.Frozen = d != p && d.loadingSnapshot
	// A missing start time is not evidence that the delay has elapsed.
	if v.Frozen && detailTargetPending(p) && p.detailJob.busy && !p.detailJob.started.IsZero() {
		if delay := 250*time.Millisecond - time.Since(p.detailJob.started); delay > 0 {
			c.After(delay)
		} else {
			target := p.commit.Subject()
			if p.explicitCommitComparison() {
				target = a.short(p.comparison.Old) + " → " + a.short(p.comparison.New)
			}
			if target == "" {
				target = a.short(p.commit.OID)
			}
			if target != "" {
				v.PendingLabel = fmt.Sprintf(tr(c, "暂显上次内容 · 正在读取 %s"), target)
			}
		}
	}
	if !disabled && !v.Working && d.commit.OID != "" && d.mode == 0 && requestedDetailMode(d) == 0 && len(d.files) == 0 && d.fileOptions.Filter() == "" && !d.filesHidden && !d.detailsHidden && d.message == "此范围没有文件改动" && d.detailJob.err == "" && !d.detailJob.busy && !d.fileJob.busy && d.fileJob.err == "" {
		v.EmptyChanges = tr(c, d.message)
		if hasHistory(d) && d.selected.Len() == 1 && len(d.commit.Parents) <= 1 && !(d.kind == "file" && d.onlyFile) && len(d.stashParts) == 0 {
			v.EmptyChanges = tr(c, "此提交没有文件变更")
		}
	}
	v.ListOnly = !w.HasHistory && p.detailsHidden && readingPage(p)
	if v.ListOnly {
		v.InfoOpen = false
	}
	if d.selected.Len() == 2 || d.kind == "compare" && d.comparisonInspection == nil {
		v.Subject = tr(c, "版本比较")
	}
	if d.explicitCommitComparison() {
		v.OID = d.comparison.New
		commits := d.comparisonCommitPair()
		for i, id := range [2]string{d.comparison.Old, d.comparison.New} {
			commit := commits[i]
			side := tr(c, [2]string{"旧侧", "新侧"}[i])
			row := detailview.ComparisonRow{Side: side, Hash: a.short(id), OID: id, Subject: commit.Subject()}
			if commit.OID == "" {
				row.Subject = tr(c, "提交信息暂不可用")
			}
			v.Compared[i] = row
			if includeCommitInfo && v.InfoOpen {
				info := a.projectCommitInfo(c, p, commit, id)
				if info.Combined && len(info.Author) > 0 {
					if p.query.Kind == "提交者" {
						info.Author = info.Committer
					}
					info.Author[0].Text = tr(c, "作者及提交者") + "  "
					info.Committer = nil
				}
				v.ComparedInfo[i] = detailview.ComparisonInfo{Author: commit.Author, Date: time.Unix(commit.Time, 0).Format("2006-01-02"), Title: side + " · " + row.Subject, Parents: commit.Parents, Info: info}
			}
		}
		v.Swap = control("交换比较方向", "", "comparison.swap", uiCommandArgs{}, disabled || comparisonSwapDisabled(p) != "")
		v.Swap.Label = "↔"
		if includeCommitInfo && v.InfoOpen {
			label := "展开完整记录"
			if p.comparisonMetadata {
				label = "收起完整记录"
			}
			v.Metadata = control(label, "", "layout.panel", uiCommandArgs{Panel: "comparison-metadata", Visible: uiBool(!p.comparisonMetadata)}, disabled)
			v.Metadata.Selected = p.comparisonMetadata
		}

	} else if includeCommitInfo && v.InfoOpen && v.OID != "" {
		v.CommitInfo = a.projectCommitInfo(c, p, d.commit, d.commit.OID)
	}
	f.workspace = w
	choices := []detailview.Choice{}
	addChoice := func(group, label, id string, args uiCommandArgs, selected bool) {
		item := control(label, "", id, args, disabled)
		item.Selected = selected
		choices = append(choices, detailview.Choice{Group: group, Control: item})
	}
	if v.Working {
		for _, scope := range []string{"staged", "unstaged", "untracked", "conflicts", "all"} {
			addChoice("working", worktreeCommentScopeLabel(scope), "comparison.configure", uiCommandArgs{Scope: scope}, d.scope == scope)
			if n, ok := d.visibleWorkingCounts()[scope]; ok {
				choices[len(choices)-1].Control.Count = strconv.Itoa(n)
			}
		}
	} else {
		for i, mode := range []string{"changes", "tree"} {
			addChoice("mode", []string{"变更", "文件树"}[i], "detail.mode", uiCommandArgs{Mode: mode}, requestedDetailMode(d) == i)
		}
		for i := range min(len(d.stashParts), 4) {
			addChoice("stash", []string{"整体", "已暂存", "未暂存", "未跟踪"}[i], "comparison.configure", uiCommandArgs{Part: stashPartNames[i]}, d.stashPart == i)
		}
	}
	menus := []detailview.MenuItem{}
	addMenu := func(menu, label, id string, args uiCommandArgs, off bool) {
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
	if !v.Working && len(d.stashParts) == 0 && len(d.commit.Parents) > 1 && d.selected.Len() != 2 && (d.kind != "compare" || d.comparisonInspection != nil) {
		v.ParentMenu = detailview.Control{Key: "parents", Label: fmt.Sprintf(tr(c, "父版本 %d"), d.parent+1)}
		for i, id := range d.commit.Parents {
			addMenu("parent", fmt.Sprintf(tr(c, "父 %d · %s"), i+1, a.parentShort(id, d.commit.Parents)), "comparison.configure", uiCommandArgs{Parent: strconv.Itoa(i + 1)}, false)
			menus[len(menus)-1].Control.Selected = d.parent == i
		}
	}
	infoLabel := "完整信息"
	if p.infoOpen {
		infoLabel = "收起信息"
	}
	v.Info = control(infoLabel, "info", "layout.panel", uiCommandArgs{Panel: "commit-info", Visible: uiBool(!p.infoOpen)}, disabled || v.OID == "")
	bodyMatch := !p.infoOpen && p.commitBodyMatches(d.commit)
	if bodyMatch {
		background, foreground := searchThemeColors(c.Theme().Dark)
		v.Info.Marker = a.themeColor("search.match.background", background)
		v.Info.IconColor = a.themeColor("search.match.text", foreground)
	}
	if (!disabled || v.Frozen) && (v.Working || fixedFileRevision(d.commit.OID) || fixedFileRevision(d.comparison.New)) {
		raw, _ := json.Marshal(collaboration.Request{Repository: a.repositoryCommandKey(s), Page: p.id, Kind: "toggle"})
		if !disabled {
			f.requests["collaboration-toggle"] = UICommandRequest{Version: UICommandSchema, ID: "collaboration.view", Arguments: raw, Source: "button"}
		}
		tip := "展开评论"
		if p.collaboration.Open {
			tip = "收起评论"
		}
		v.Comments = detailview.Control{Key: "collaboration-toggle", Label: tr(c, "评论"), Tooltip: tr(c, tip), IconColor: paletteIcon(c, "discussion", a), Selected: p.collaboration.Open}
		v.CommentsOpen = p.collaboration.Open && !v.ListOnly
		f.workspace.CommentsOpen = v.CommentsOpen
		if v.CommentsOpen && includeCommitInfo {
			f.comments = a.collaborationModel(s, p, true, nil, c.Locale())
			v.CommentsHeaderOnly, v.CommentsFit = f.comments.HeaderOnly(), f.comments.FitsContent()
		}
	}
	v.Info.Tooltip = tr(c, "展开/收起完整 commit message、作者、提交者和父版本")
	if bodyMatch {
		v.Info.Tooltip = tr(c, "提交正文有命中，展开查看")
	}
	if d.commit.OID != "" {
		v.CopyHash = control("复制默认短 hash", "hash", "clipboard.copy", uiCommandArgs{Kind: "short-hash", Target: d.commit.OID}, disabled)
		v.CopyHash.Tooltip = fmt.Sprintf(tr(c, "复制 hash · 默认 %d 位；完整 hash 见提交菜单"), hashLength(a.prefs.HashLength))
		v.CopyMessage = control("复制完整 message", "copy", "clipboard.copy", uiCommandArgs{Kind: "message", Target: d.commit.OID}, disabled)
		v.CopyMessage.Tooltip = tr(c, "复制完整 commit message")
	}
	if v.Working && v.Comments.Key != "" {
		menus = append(menus, detailview.MenuItem{Menu: "working-overflow", Control: v.Comments}, detailview.MenuItem{Menu: "working-overflow", Separator: true})
	}
	exportOff := d.fileJob.busy || d.detailJob.busy || d.comparison.Scope != "" || d.comparison.Old == "" || d.comparison.New == ""
	addMenu("commit", "生成 Diff…", "artifact.open", uiCommandArgs{Kind: "diff"}, exportOff)
	addMenu("commit", "生成 Patch…", "artifact.open", uiCommandArgs{Kind: "patch"}, exportOff)
	separator("commit")
	for i, kind := range []string{"message", "short-hash", "hash"} {
		addMenu("commit", []string{"复制完整 message", "复制默认短 hash", "复制完整 hash"}[i], "clipboard.copy", uiCommandArgs{Kind: kind, Target: d.commit.OID}, d.commit.OID == "")
	}
	b := Bookmark{Kind: "commit", Target: d.commit.OID, Label: a.short(d.commit.OID) + " " + d.commit.Subject()}
	addMenu("commit", "收藏 / 取消收藏", "favorite.set", uiCommandArgs{Kind: b.Kind, Target: b.Target, Name: b.Label, Enabled: uiBool(bookmarkIndex(a.prefs.Stars[s.repo.Identity()], b) < 0)}, d.commit.OID == "")
	addMenu("commit", "交换比较方向", "comparison.swap", uiCommandArgs{}, comparisonSwapDisabled(d) != "")
	if readingPage(p) && !v.ListOnly {
		label, icon := "最大化详情", "expand"
		if p.detailFocus {
			label, icon = "还原布局", "restore-detail"
		}
		v.Expand = control(label, icon, "layout.detail", uiCommandArgs{Expanded: uiBool(!p.detailFocus)}, disabled)
		v.Expand.Tooltip = tr(c, label)
	}
	metadata := d.commit.Identity()
	for _, role := range []string{"author", "committer"} {
		name, email := d.commit.Author, metadata.Email
		if role == "committer" {
			name, email = metadata.Committer, metadata.CommitterEmail
		}
		missing := strings.TrimSpace(name+email) == ""
		for i, mode := range []string{"current", "new"} {
			addMenu(role, []string{"在当前页筛选此身份", "在新标签页搜索此身份"}[i], "identity.search", uiCommandArgs{Kind: role, Query: uiText(identityQuery(name, email)), Name: name, Mode: mode}, missing || mode == "current" && !hasHistory(p))
		}
		separator(role)
		addMenu(role, "复制姓名", "clipboard.copy", uiCommandArgs{Kind: role + "-name", Target: d.commit.OID}, name == "")
		addMenu(role, "复制邮箱", "clipboard.copy", uiCommandArgs{Kind: role + "-email", Target: d.commit.OID}, email == "")
	}
	parents := []detailview.Parent{}
	for i, id := range d.commit.Parents {
		// Parent links keep the existing main-history destination, fixed here.
		item := control("", "", "history.locate", uiCommandArgs{Page: s.pages.At(0).id, Worktree: s.repo.Path, Target: id}, disabled)
		parent := detailview.Parent{Label: tr(c, "父提交 ") + id, Display: fmt.Sprintf(tr(c, "父 %d · %s"), i+1, a.parentShort(id, d.commit.Parents)), Tooltip: id + "\n" + tr(c, "点击定位父提交"), Key: item.Key, MenuKey: "parent-copy:" + id}
		if i == d.parent && v.ParentMenu.Key != "" {
			parent.Current = tr(c, "当前基准")
		}
		addMenu(parent.MenuKey, "复制完整 hash", "clipboard.copy", uiCommandArgs{Kind: "hash", Target: id}, false)
		parents = append(parents, parent)
	}
	icons := []detailview.Icon{}
	for _, name := range []string{"info", "hash", "copy", "expand", "restore-detail", "more", "discussion"} {
		icons = append(icons, detailview.Icon{Name: name, SVG: appIcons[name]})
	}
	empty := "选择一个或两个提交查看详情"
	if d.selected.Len() > 2 {
		empty = ""
	}
	labels := []detailview.Label{}
	for _, entry := range []struct{ key, text string }{{"empty", empty}, {"commit", "提交"}, {"info-body", "完整提交信息正文"}, {"separator", "提交信息分隔线"}, {"parent-prefix", "父提交 "}} {
		labels = append(labels, detailview.Label{Key: entry.key, Text: tr(c, entry.text)})
	}
	f.model = detailview.New(v, choices, menus, parents, icons, labels)
	return f
}

// commitTextMatchers returns what the selected commit's text is marked with:
// the current locate query and the applied history query.
func (p *page) commitTextMatchers() (query gitread.Query, locate, filter *regexp.Regexp) {
	query = p.query
	if find := p.activeHistoryFind(); find.Enabled {
		locate = displaySearchMatcher(strings.TrimSpace(find.Query), false)
	}
	filter = displaySearchMatcher(query.Text, query.Regexp)
	if query.Kind == gitread.ExpressionKind {
		filter = historyHighlights(query.Terms())["subject"]
		query.Kind = "提交信息"
	}
	if find := p.activeHistoryFind(); find.Enabled && (find.Pinned != "" || find.Kind != "" || find.Regexp) {
		locate = historyHighlights(findTerms(*find))["subject"]
	}
	return query, locate, filter
}

// commitBodyMatches reports a match that the one-line subject does not show.
func (p *page) commitBodyMatches(commit gitread.Commit) bool {
	_, body, ok := strings.Cut(commit.Message, "\n")
	if !ok {
		return false
	}
	query, locate, filter := p.commitTextMatchers()
	if locate != nil && locate.MatchString(body) {
		return true
	}
	return filter != nil && query.Kind == "提交信息" && filter.MatchString(body)
}

func (a *App) projectCommitInfo(c *ui.Context, p *page, commit gitread.Commit, id string) detailview.CommitInfo {
	font, size := a.prefs.regionFont("detail", a.prefs.Font, a.prefs.FontSize)
	if commit.OID == "" {
		return detailview.CommitInfo{Font: font, FontSize: size, OID: []ui.Span{{Text: id}}}
	}
	highlightBG, highlightFG := searchThemeColors(c.Theme().Dark)
	background := a.themeColor("search.match.background", highlightBG)
	foreground := a.themeColor("search.match.text", highlightFG)
	query, locate, filter := p.commitTextMatchers()
	spans := func(text string, applied bool) []ui.Span {
		var ranges []viewui.TextRange
		for _, matcher := range []*regexp.Regexp{locate, filter} {
			if matcher == nil || matcher == filter && !applied {
				continue
			}
			for _, match := range matcher.FindAllStringIndex(text, -1) {
				if match[0] != match[1] {
					ranges = append(ranges, viewui.TextRange{Start: match[0], End: match[1]})
				}
			}
		}
		slices.SortFunc(ranges, func(a, b viewui.TextRange) int { return a.Start - b.Start })
		merged := ranges[:0]
		for _, match := range ranges {
			if last := len(merged) - 1; last >= 0 && match.Start < merged[last].End {
				merged[last].End = max(merged[last].End, match.End)
			} else {
				merged = append(merged, match)
			}
		}
		return viewui.HighlightedSpans(text, merged, background, foreground)
	}
	identity := func(label, name, email string, unix int64, filtered bool) []ui.Span {
		text := fmt.Sprintf("%s <%s>", name, email)
		values := []ui.Span{{Text: tr(c, label) + "  ", Color: c.Theme().TextMuted}}
		values = append(values, spans(text, filtered)...)
		values = append(values, ui.Span{Text: "  ·  ", Color: c.Theme().TextMuted})
		return append(values, spans(time.Unix(unix, 0).Format(time.RFC3339), query.Kind == "提交")...)
	}
	combined := query.Kind == "提交"
	metadata := commit.Identity()
	line := func(role, name, email string, unix int64, filtered bool) detailview.IdentityLine {
		stamp := time.Unix(unix, 0)
		date := spans(stamp.Format("2006-01-02 15:04"), combined)
		// Show the seconds and zone only when the search matches there.
		if full := spans(stamp.Format(time.RFC3339), combined); len(date) == 1 && len(full) > 1 {
			date = full
		}
		text := strings.TrimSpace(fmt.Sprintf("%s <%s>", name, email))
		plain, address := viewui.SplitSpans(spans(text, filtered), len(text)-len(email)-2)
		for i := range plain {
			plain[i].Weight = 600
		}
		for i := range address {
			address[i].Size = 11
			if address[i].Background.A == 0 {
				address[i].Color = c.Theme().TextMuted
			}
		}
		return detailview.IdentityLine{Role: tr(c, role), Name: name, Email: email, Full: text + " · " + stamp.Format(time.RFC3339), Text: append(plain, address...), Date: date}
	}
	compact := [2]detailview.IdentityLine{
		line("作者", commit.Author, metadata.Email, commit.Time, combined || query.Kind == "作者"),
		line("提交者", metadata.Committer, metadata.CommitterEmail, metadata.CommitTime, combined || query.Kind == "提交者"),
	}
	message := spans(commit.Message, combined || query.Kind == "提交信息")
	subject, body := viewui.SplitSpans(message, len(strings.SplitN(commit.Message, "\n", 2)[0]))
	for i := range subject {
		subject[i].Weight = 600
	}
	return detailview.CommitInfo{
		Compact: compact, Combined: commit.Author == metadata.Committer && metadata.Email == metadata.CommitterEmail && commit.Time == metadata.CommitTime,
		Font: font, FontSize: size,
		OID:       spans(commit.OID, combined),
		Author:    identity("作者", commit.Author, metadata.Email, commit.Time, combined || query.Kind == "作者"),
		Committer: identity("提交者", metadata.Committer, metadata.CommitterEmail, metadata.CommitTime, combined || query.Kind == "提交者"),
		Message:   append(subject, body...),
	}
}

func (a *App) detailFrameValid(f detailFrame) bool {
	return !a.closing && a.current() == f.owner && f.owner.current() == f.page && f.display == renderedDetailPage(f.page) && f.guard.matches(a.liveOpenPageGuard(f.owner, f.page)) && f.token == a.detailFrameToken(f.owner, f.page)
}
func (a *App) consumeDetailReport(f detailFrame, report detailui.Report) error {
	scene := f.scene
	if report.Scene == f.model.Values().Scene {
		scene = f.model.Values().Scene
	}
	if !a.detailFrameValid(f) || report.Scene != scene || report.Token != f.token {
		return fmt.Errorf("详情场景已变化")
	}
	f.display.captureInfoComponentPose()
	for _, action := range report.Actions {
		if !a.detailFrameValid(f) || action.Scene != scene || action.Token != f.token || action.Source != "button" && action.Source != "menu" {
			return fmt.Errorf("原详情意图已失效")
		}
		var request UICommandRequest
		if action.Key == "resize" {
			if action.Source != "button" || action.Panel != "history" && action.Panel != "files" && action.Panel != "commit-info" || !validHistoryCoordinate(float64(action.Size)) || action.Size < 100 || action.Size > 10000 {
				return fmt.Errorf("无效详情布局候选")
			}
			args := uiCommandArgs{Panel: action.Panel, Value: strconv.FormatFloat(float64(action.Size), 'f', -1, 32)}
			if action.Panel == "commit-info" {
				values := f.model.Values()
				if !values.InfoOpen || values.Disabled || values.OID == "" || f.display != f.page {
					return fmt.Errorf("原提交详情已变化")
				}
				args.Repository, args.Page = a.repositoryCommandKey(f.owner), f.page.id
			}
			request = UICommandRequest{Version: UICommandSchema, ID: "layout.resize", Arguments: commandArguments(args), Source: "button"}
		} else {
			var ok bool
			request, ok = f.requests[action.Key]
			if !ok {
				return fmt.Errorf("详情控件缺少正式命令")
			}
			request.Source = action.Source
		}
		result := a.ExecuteUICommand(request)
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
	}
	return nil
}
func (a *App) workspace(c *ui.Context, s *session) {
	p := s.current()
	if p == nil {
		return
	}
	slots := detailui.Begin(c)
	var header pageHeaderFrame
	var headerReport pageui.Report
	slots.Header.Children(func() { header, headerReport = a.renderPageHeader(c, s) })
	if a.detailUI == nil {
		a.detailUI = detailui.New()
	}
	f := a.projectDetail(c, s, p, false)
	slots.Content.Children(func() {
		body, report := detailui.RenderWorkspace(c, f.workspace)
		body.History.Children(func() { a.historyView(c, s, p) })
		body.Detail.Children(func() {
			switch p.kind {
			case "todo":
				a.collaborationView(c, s, p, false)
			case "tag":
				a.tagView(c, s, p)
			case "blame":
				a.blameView(c, s, p)
			case "artifact":
				a.artifactView(c, p)
			case "search":
				a.matchesView(c, s, p)
			default:
				a.detailView(c, s, p)
			}
		})
		if len(report.Actions) > 0 {
			if err := a.consumeDetailReport(f, report); err != nil {
				a.error = err.Error()
			}
		}
	})
	if len(headerReport.Actions) > 0 {
		if err := a.consumePageHeaderReport(header, headerReport); err != nil {
			a.error = err.Error()
		}
	}
}
func (a *App) detailView(c *ui.Context, s *session, p *page) {
	a.bindDiagnosticServices(c)
	if a.detailUI == nil {
		a.detailUI = detailui.New()
	}
	p.archiveDisplayedInfoPose(p.detailSnapshot)
	f := a.projectDetail(c, s, p, true)
	if f.display != p && (a.fileBodyMount.page == p || a.fileTreeMount.page == p) {
		p.archiveDisplayedFilePose(f.display)
	}
	v := f.model.Values()
	a.detailMount.show(f.display, v.Scene, (*page).captureInfoComponentPose, a.detailUI.Release)
	f.display.infoSource = pageSource[detailui.Source]{native: a.detailUI.Source(v.Scene), owner: f.display, scene: v.Scene, document: v.DocumentID}
	slots, report := a.detailUI.RenderDetail(c, f.model)
	if v.CommentsOpen {
		slots.Comments.Children(func() { a.renderCollaborationModel(c, s, p, f.comments) })
	}
	if v.EmptyChanges == "" && (!detailTargetPending(p) || f.display.loadingSnapshot) {
		slots.Files.Children(func() { a.filesView(c, f.display) })
		slots.Body.Children(func() { a.fileView(c, s, f.display) })
	}
	if len(report.Actions) > 0 {
		if err := a.consumeDetailReport(f, report); err != nil {
			a.error = err.Error()
		}
	}
}
