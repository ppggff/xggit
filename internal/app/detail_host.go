package app

// Native mount. Bind the selected commit and message to a details frame and validate its
// reports.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/detail"
	"xggit/internal/feature/discussion"

	"github.com/egoist/mygo/ui"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
	"xggit/internal/detailui"
	"xggit/internal/detailview"
	"xggit/internal/feature/compare"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
	"xggit/internal/searchterm"
	"xggit/internal/typeface"
	viewstate "xggit/internal/viewstate"
	"xggit/internal/viewui"
)

type detailFrame struct {
	comments      collaborationview.Model
	owner         *session
	page, display *page
	guard         cmdkernel.Guard
	scene, token  string
	model         detailview.Snapshot
	workspace     detailview.Workspace
	requests      map[string]UICommandRequest
}

func (a *App) detailScene(s *session, p *page) string {
	return a.pageMountScene("detail", s, p)
}

func detailsPanelAvailable(p *page) bool {
	if p == nil || p.restoreUnfinished() {
		return false
	}
	details := p.behavior().details
	return details != nil && details(p)
}
func (a *App) detailFrameToken(s *session, p *page) string {
	d := renderedDetailPage(p)
	return cmdkernel.Key([]any{a.detailScene(s, p), p.timeline.Selected().Revision(), p.CommitID(), p.Comparison(), p.compare.Only(), p.comparison().Observe(), p.Scope(), p.info.Parent(), p.info.Part(), requestedDetailMode(p), p.CurrentPath(), p.info.Info(), p.compare.Metadata(), p.notes.Open(), p.files.Hidden(), p.info.Hidden(), p.info.Focused(), p.infoReadingVersion, p.restoreParked(), p.restoring(), p.listTarget() != nil, p.detail.Next().Selected, p.detailJob.Seq, p.detailJob.Busy, p.fileJob.Seq, p.fileJob.Busy, p.primaryJob.Seq, p.primaryJob.Busy, infoDocumentIdentity(d), d.loadingSnapshot, a.prefs.History, a.prefs.Files, a.layoutSize("commit-info", p), a.prefs.HashLength, bookmark.Index(a.prefs.Stars[s.repo.Identity()], bookmark.Bookmark{Kind: "commit", Target: d.CommitID()})})
}

func (a *App) projectDetail(c *ui.Context, s *session, p *page, includeCommitInfo bool) detailFrame {
	d := renderedDetailPage(p)
	f := detailFrame{owner: s, page: p, display: d, guard: a.historyOwnerGuard(s, p), scene: a.detailScene(s, p), token: a.detailFrameToken(s, p), requests: map[string]UICommandRequest{}}
	paint := a.paint(c)
	control := func(label, icon, id string, args detailControlInput, disabled bool) detailview.Control {
		definition, _ := findCommand(id)
		for _, parameter := range definition.Parameters {
			if parameter.Name == "repository" && args.Repository == "" {
				args.Repository = a.repositoryCommandKey(s)
			}
			if parameter.Name == "page" && args.Page == "" {
				args.Page = p.ID()
			}
		}
		data, argumentKey := cmdexec.EncodeControlArgs(args)
		key := id + ":" + argumentKey
		if !disabled {
			f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: id, Arguments: data, Source: "button"}
		}
		color := paint.Control(icon)
		return detailview.Control{Key: key, Label: tr(c, label), Tooltip: tr(c, label), Icon: icon, IconColor: color, Disabled: disabled}
	}
	w := detailview.Workspace{Scene: f.scene, Token: f.token, HasHistory: hasHistory(p) || p.Kind() == pagekind.Compare && (p.compare.Visiting() || p.comparison().Explicit()), DetailsHidden: p.info.Hidden(), DetailFocus: p.info.Focused(), History: a.prefs.History}
	w.CompactHistory = p.Kind() == pagekind.Compare && p.compare.Compact() && !p.compare.Listed() && p.hasComparisonTable()
	if p.Kind() == pagekind.Todo {
		w.MarkLayers = cli.TodoMarkLayers(a.activeCLIMarks(s, p))
	}
	if p.Notice() != "" && !(p.Kind() == pagekind.Revision && p.Notice() == "此页显示目标提交及其祖先；原历史筛选条件已保留。") {
		w.Notice = tr(c, p.Notice())
	}
	if p.restoring() {
		w.Restoring, w.RestorePath, w.RestoreError = true, tr(c, "恢复页面：")+p.restoreLocation(), jobErrorFor(c, p.primaryReadSlot())
	}
	disabled := detailTargetPending(p) || d.loadingSnapshot || p.restoreUnfinished()
	v := detailview.Values{Scene: f.scene, Token: f.token, DocumentID: infoDocumentIdentity(d), ReadingVersion: d.infoReadingVersion, Reading: d.infoReadingValue(), HasHistory: w.HasHistory, Empty: hasHistory(d) && d.CommitID() == "", Disabled: disabled, Working: d.Kind() == pagekind.Working, FilesHidden: p.files.Hidden(), InfoOpen: p.info.Info(), Files: a.prefs.Files, CommitInfoHeight: a.layoutSize("commit-info", p), Background: a.colors.Region(c.Theme(), "detail"), MenuBorder: paint.Widget("action.border"), MenuDecorated: paint.Decorated("action.border"), Comparison: comparisonLabel(a, d), ComparisonTooltip: comparisonIdentity(d), OID: d.CommitID(), Subject: d.CommitSubject(), Message: d.Commit().Message, Author: d.Commit().Author, AuthorEmail: d.Commit().Identity().Email, Avatars: a.avatarProjection(c, p), AuthorTooltip: personTooltip(d.Commit(), c.Locale()), Date: time.Unix(d.Commit().Time, 0).Format("2006-01-02"), DateTooltip: dateTooltip(d.Commit(), time.Now(), c.Locale()), Error: jobErrorFor(c, &p.detailJob)}
	v.Font, v.FontSize = typeface.Of(a.prefs.Typefaces, "detail", "", 0)
	if detailTargetPending(p) && d == p && !p.detailJob.Busy {
		v.BodyPlaceholder = tr(c, "当前目标尚未载入")
	}
	v.Frozen = d != p && d.loadingSnapshot
	// A missing start time is not evidence that the delay has elapsed.
	if v.Frozen && detailTargetPending(p) && p.detailJob.Busy && !p.detailJob.Started.IsZero() {
		if delay := 250*time.Millisecond - time.Since(p.detailJob.Started); delay > 0 {
			c.After(delay)
		} else {
			target := p.CommitSubject()
			if p.comparison().Explicit() {
				target = a.short(p.Comparison().Old) + " → " + a.short(p.Comparison().New)
			}
			if target == "" {
				target = a.short(p.CommitID())
			}
			if target != "" {
				v.PendingLabel = fmt.Sprintf(tr(c, "暂显上次内容 · 正在读取 %s"), target)
			}
		}
	}
	if !disabled && !v.Working && d.CommitID() != "" && d.Mode() == 0 && requestedDetailMode(d) == 0 && d.files.Len() == 0 && d.files.Options().Filter() == "" && !d.files.Hidden() && !d.info.Hidden() && d.info.Notice() == "此范围没有文件改动" && d.detailJob.Err == "" && !d.detailJob.Busy && !d.fileJob.Busy && d.fileJob.Err == "" {
		v.EmptyChanges = tr(c, d.info.Notice())
		if hasHistory(d) && d.timeline.Selected().Len() == 1 && d.ParentCount() <= 1 && !(d.Kind() == pagekind.File && d.OnlyFile()) && len(d.info.Parts()) == 0 {
			v.EmptyChanges = tr(c, "此提交没有文件变更")
		}
	}
	v.ListOnly = !w.HasHistory && p.info.Hidden() && readingPage(p)
	if v.ListOnly {
		v.InfoOpen = false
	}
	if d.timeline.Selected().Len() == 2 || d.Kind() == pagekind.Compare && !d.compare.Visiting() {
		v.Subject = tr(c, "版本比较")
	}
	if d.comparison().Explicit() {
		v.OID = d.Comparison().New
		commits := d.comparison().Commits()
		for i, id := range [2]string{d.Comparison().Old, d.Comparison().New} {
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
					if p.timeline.Criteria().Kind == "提交者" {
						info.Author = info.Committer
					}
					info.Author[0].Text = tr(c, "作者及提交者") + "  "
					info.Committer = nil
				}
				v.ComparedInfo[i] = detailview.ComparisonInfo{Author: commit.Author, Date: time.Unix(commit.Time, 0).Format("2006-01-02"), Title: side + " · " + row.Subject, Parents: commit.Parents, Info: info}
			}
		}
		v.Swap = control("交换比较方向", "", "comparison.swap", detailControlInput{}, disabled || p.comparisonReading().SwapBlocked() != "")
		v.Swap.Label = "↔"
		if includeCommitInfo && v.InfoOpen {
			label := "展开完整记录"
			if p.compare.Metadata() {
				label = "收起完整记录"
			}
			v.Metadata = control(label, "", "layout.panel", detailControlInput{Panel: compare.Metadata, Visible: cmdexec.Bool(!p.compare.Metadata())}, disabled)
			v.Metadata.Selected = p.compare.Metadata()
		}

	} else if includeCommitInfo && v.InfoOpen && v.OID != "" {
		v.CommitInfo = a.projectCommitInfo(c, p, d.Commit(), d.CommitID())
	}
	f.workspace = w
	choices := []detailview.Choice{}
	addChoice := func(group, label, id string, args detailControlInput, selected bool) {
		item := control(label, "", id, args, disabled)
		item.Selected = selected
		choices = append(choices, detailview.Choice{Group: group, Control: item})
	}
	if v.Working {
		for _, scope := range []string{"staged", "unstaged", "untracked", "conflicts", "all"} {
			addChoice("working", discussion.ScopeLabel(scope), "comparison.configure", detailControlInput{Scope: scope}, d.Scope() == scope)
			if n, ok := d.visibleWorkingCounts()[scope]; ok {
				choices[len(choices)-1].Control.Count = strconv.Itoa(n)
			}
		}
	} else {
		for i, mode := range []string{"changes", "tree"} {
			addChoice("mode", []string{"变更", "文件树"}[i], "detail.mode", detailControlInput{Mode: mode}, requestedDetailMode(d) == i)
		}
		for i := range min(len(d.info.Parts()), 4) {
			addChoice("stash", []string{"整体", "已暂存", "未暂存", "未跟踪"}[i], "comparison.configure", detailControlInput{Part: compare.Parts[i]}, d.info.Part() == i)
		}
	}
	menus := []detailview.MenuItem{}
	addMenu := func(menu, label, id string, args detailControlInput, off bool) {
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
	if !v.Working && len(d.info.Parts()) == 0 && d.ParentCount() > 1 && d.timeline.Selected().Len() != 2 && (d.Kind() != pagekind.Compare || d.compare.Visiting()) {
		v.ParentMenu = detailview.Control{Key: "parents", Label: fmt.Sprintf(tr(c, "父版本 %d"), d.info.Parent()+1)}
		parentIDs := d.Commit().Parents
		for i, id := range parentIDs {
			addMenu("parent", fmt.Sprintf(tr(c, "父 %d · %s"), i+1, detail.ParentID(id, parentIDs, preferences.HashLength(a.prefs.HashLength))), "comparison.configure", detailControlInput{Parent: strconv.Itoa(i + 1)}, false)
			menus[len(menus)-1].Control.Selected = d.info.Parent() == i
		}
	}
	infoLabel := "完整信息"
	if p.info.Info() {
		infoLabel = "收起信息"
	}
	v.Info = control(infoLabel, "info", "layout.panel", detailControlInput{Panel: "commit-info", Visible: cmdexec.Bool(!p.info.Info())}, disabled || v.OID == "")
	bodyMatch := !p.info.Info() && p.commitBodyMatches(d.Commit())
	if bodyMatch {
		v.Info.Marker, v.Info.IconColor = a.colors.Match(c.Theme().Dark)
	}
	if (!disabled || v.Frozen) && (v.Working || historyread.FixedRevision(d.CommitID()) || historyread.FixedRevision(d.Comparison().New)) {
		raw, _ := json.Marshal(collaboration.Request{Repository: a.repositoryCommandKey(s), Page: p.ID(), Kind: "toggle"})
		if !disabled {
			f.requests["collaboration-toggle"] = UICommandRequest{Version: UICommandSchema, ID: "collaboration.view", Arguments: raw, Source: "button"}
		}
		tip := "展开评论"
		if p.notes.Open() {
			tip = "收起评论"
		}
		v.Comments = detailview.Control{Key: "collaboration-toggle", Label: tr(c, "评论"), Tooltip: tr(c, tip), IconColor: paint.Icon("discussion"), Selected: p.notes.Open()}
		v.CommentsOpen = p.notes.Open() && !v.ListOnly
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
	if d.CommitID() != "" {
		v.CopyHash = control("复制默认短 hash", "hash", "clipboard.copy", detailControlInput{Kind: "short-hash", Target: d.CommitID()}, disabled)
		v.CopyHash.Tooltip = fmt.Sprintf(tr(c, "复制 hash · 默认 %d 位；完整 hash 见提交菜单"), preferences.HashLength(a.prefs.HashLength))
		v.CopyMessage = control("复制完整 message", "copy", "clipboard.copy", detailControlInput{Kind: "message", Target: d.CommitID()}, disabled)
		v.CopyMessage.Tooltip = tr(c, "复制完整 commit message")
	}
	if v.Working && v.Comments.Key != "" {
		menus = append(menus, detailview.MenuItem{Menu: "working-overflow", Control: v.Comments}, detailview.MenuItem{Menu: "working-overflow", Separator: true})
	}
	exportOff := d.fileJob.Busy || d.detailJob.Busy || d.Comparison().Scope != "" || d.Comparison().Old == "" || d.Comparison().New == ""
	addMenu("commit", "生成 Diff…", "artifact.open", detailControlInput{Kind: "diff"}, exportOff)
	addMenu("commit", "生成 Patch…", "artifact.open", detailControlInput{Kind: "patch"}, exportOff)
	separator("commit")
	for i, kind := range []string{"message", "short-hash", "hash"} {
		addMenu("commit", []string{"复制完整 message", "复制默认短 hash", "复制完整 hash"}[i], "clipboard.copy", detailControlInput{Kind: kind, Target: d.CommitID()}, d.CommitID() == "")
	}
	b := bookmark.Bookmark{Kind: "commit", Target: d.CommitID(), Label: a.short(d.CommitID()) + " " + d.CommitSubject()}
	addMenu("commit", "收藏 / 取消收藏", "favorite.set", detailControlInput{Kind: b.Kind, Target: b.Target, Name: b.Label, Enabled: cmdexec.Bool(bookmark.Index(a.prefs.Stars[s.repo.Identity()], b) < 0)}, d.CommitID() == "")
	addMenu("commit", "交换比较方向", "comparison.swap", detailControlInput{}, d.comparisonReading().SwapBlocked() != "")
	if readingPage(p) && !v.ListOnly {
		label, icon := "最大化详情", "expand"
		if p.info.Focused() {
			label, icon = "还原布局", "restore-detail"
		}
		v.Expand = control(label, icon, "layout.detail", detailControlInput{Expanded: cmdexec.Bool(!p.info.Focused())}, disabled)
		v.Expand.Tooltip = tr(c, label)
	}
	metadata := d.Commit().Identity()
	for _, role := range []string{"author", "committer"} {
		name, email := d.Commit().Author, metadata.Email
		if role == "committer" {
			name, email = metadata.Committer, metadata.CommitterEmail
		}
		missing := strings.TrimSpace(name+email) == ""
		for i, mode := range []string{"current", "new"} {
			addMenu(role, []string{"在当前页筛选此身份", "在新标签页搜索此身份"}[i], "identity.search", detailControlInput{Kind: role, Query: cmdexec.Text(searchterm.Identity(name, email)), Name: name, Mode: mode}, missing || mode == "current" && !hasHistory(p))
		}
		separator(role)
		addMenu(role, "复制姓名", "clipboard.copy", detailControlInput{Kind: role + "-name", Target: d.CommitID()}, name == "")
		addMenu(role, "复制邮箱", "clipboard.copy", detailControlInput{Kind: role + "-email", Target: d.CommitID()}, email == "")
	}
	parents := []detailview.Parent{}
	parentIDs := d.Commit().Parents
	for i, id := range parentIDs {
		// Parent links keep the existing main-history destination, fixed here.
		item := control("", "", "history.locate", detailControlInput{Page: s.pages.At(0).ID(), Worktree: s.repo.Path, Target: id}, disabled)
		parent := detailview.Parent{Label: tr(c, "父提交 ") + id, Display: fmt.Sprintf(tr(c, "父 %d · %s"), i+1, detail.ParentID(id, parentIDs, preferences.HashLength(a.prefs.HashLength))), Tooltip: id + "\n" + tr(c, "点击定位父提交"), Key: item.Key, MenuKey: "parent-copy:" + id}
		if i == d.info.Parent() && v.ParentMenu.Key != "" {
			parent.Current = tr(c, "当前基准")
		}
		addMenu(parent.MenuKey, "复制完整 hash", "clipboard.copy", detailControlInput{Kind: "hash", Target: id}, false)
		parents = append(parents, parent)
	}
	icons := []detailview.Icon{}
	for _, name := range []string{"info", "hash", "copy", "expand", "restore-detail", "more", "discussion"} {
		icons = append(icons, detailview.Icon{Name: name, SVG: appIcons[name]})
	}
	empty := "选择一个或两个提交查看详情"
	if d.timeline.Selected().Len() > 2 {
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
	query = p.timeline.Query()
	if find := p.activeHistoryFind(); find.Enabled {
		locate = searchterm.Matcher(strings.TrimSpace(find.Query), false)
	}
	filter = searchterm.Matcher(query.Text, query.Regexp)
	if query.Kind == gitread.ExpressionKind {
		filter = searchterm.Highlights(query.Terms())["subject"]
		query.Kind = "提交信息"
	}
	if find := p.activeHistoryFind(); find.Enabled && (find.Pinned != "" || find.Kind != "" || find.Regexp) {
		locate = searchterm.Highlights(searchterm.Of(find))["subject"]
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
	font, size := typeface.Of(a.prefs.Typefaces, "detail", a.prefs.Font, a.prefs.FontSize)
	if commit.OID == "" {
		return detailview.CommitInfo{Font: font, FontSize: size, OID: []ui.Span{{Text: id}}}
	}
	background, foreground := a.colors.Match(c.Theme().Dark)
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
	return !a.closing && a.current() == f.owner && f.owner.current() == f.page && f.display == renderedDetailPage(f.page) && f.guard.Matches(a.liveOpenPageGuard(f.owner, f.page)) && f.token == a.detailFrameToken(f.owner, f.page)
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
			if action.Source != "button" || action.Panel != "history" && action.Panel != "files" && action.Panel != "commit-info" || !viewstate.ValidCoordinate(float64(action.Size)) || action.Size < 100 || action.Size > 10000 {
				return fmt.Errorf("无效详情布局候选")
			}
			args := detailControlInput{Panel: action.Panel, Value: strconv.FormatFloat(float64(action.Size), 'f', -1, 32)}
			if action.Panel == "commit-info" {
				values := f.model.Values()
				if !values.InfoOpen || values.Disabled || values.OID == "" || f.display != f.page {
					return fmt.Errorf("原提交详情已变化")
				}
				args.Repository, args.Page = a.repositoryCommandKey(f.owner), f.page.ID()
			}
			request = UICommandRequest{Version: UICommandSchema, ID: "layout.resize", Arguments: cmdexec.EncodeArgs(args), Source: "button"}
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

type detailControlInput struct {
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

func (a *App) beginDetailMount() { a.detailMount.rendered = false }

func (a *App) releaseHiddenDetail() {
	if a.detailUI != nil {
		a.detailMount.releaseHidden((*page).captureInfoComponentPose, a.detailUI.Release)
	}
}
