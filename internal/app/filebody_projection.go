package app

// Native mount. Build a native document frame from the visible file, comparison and reading
// controls.

import (
	"fmt"
	"sort"
	"strings"
	"xggit/internal/feature/cli"

	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature/discussion"
	"xggit/internal/filebodyview"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
	"xggit/internal/typeface"
	"xggit/internal/workingcommentread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

// All writable owners and formal reader arguments remain in Core. The native
// component receives only model, which contains detached data and closed values.
type fileBodyReaderPlan struct {
	args     readerInput
	identity string
}
type fileBodyFrame struct {
	repoLifetime, pageLifetime workspacenav.Lifetime
	owner                      *session
	page                       *page
	guard                      cmdkernel.Guard
	preview                    int
	scene, document, token     string
	model                      filebodyview.Snapshot
	readers                    map[string]fileBodyReaderPlan
	requests                   map[string]UICommandRequest
	comments                   map[string]collaborationMount
}

func (a *App) fileBodyDocumentIdentity(p *page) string {
	return cmdkernel.Key([]any{a.commandRun(), p.commandInstance, p.bodyDocumentVersion, p.CurrentPath(), p.SourceRevision(), p.SourcePath(), p.Comparison(), p.Mode(), p.Side(), p.Scope()})
}
func (a *App) fileBodyScene(owner *session, p *page) string {
	return a.pageMountScene("file-body", owner, detailMountPage(p))
}
func (a *App) fileBodyFrameToken(owner *session, p *page) string {
	return cmdkernel.Key([]any{a.fileBodyScene(owner, p), a.fileBodyDocumentIdentity(p), p.bodyReadingVersion, p.Preview(), p.fileBody.Zoom(), p.fileBody.Fit(), p.loadingSnapshot, p.fileJob.Seq, p.fileJob.Busy, p.detailJob.Seq, p.detailJob.Busy, p.primaryJob.Seq, p.primaryJob.Busy, a.readerFocus, a.prefs.Font, a.prefs.FontSize, a.prefs.Typefaces["diff"], a.prefs.Typefaces["source"], a.prefs.TabSize, a.effectiveReadingOptions(p), a.tabLayouts[p.Kind()].DiffSplit, a.prefs.DiffMarkerPosition, a.pageDiffContext(p)})
}
func (a *App) fileBodyFrameValid(frame fileBodyFrame) bool {
	return !a.closing && frame.owner != nil && frame.page != nil && a.current() == frame.owner && frame.owner.current() == frame.page && frame.preview == frame.page.Preview() && frame.scene == a.fileBodyScene(frame.owner, frame.page) && frame.guard.Matches(a.liveHistoryGuard(frame.owner, frame.page)) && frame.document == a.fileBodyDocumentIdentity(frame.page) && frame.token == a.fileBodyFrameToken(frame.owner, frame.page)
}
func (a *App) projectFileBodyText(c *ui.Context, owner *session, p *page) (fileBodyFrame, error) {
	frame := fileBodyFrame{owner: owner, page: p, readers: map[string]fileBodyReaderPlan{}}
	if owner == nil || owner.repo == nil || p == nil || p.repo == nil || (p.hasSource() || p.hasDiff()) && p.bodyDocumentVersion == 0 {
		return frame, fmt.Errorf("文件正文缺少已安装的文档合同")
	}
	document := p.bodyDocumentValue()
	data := document.Values()
	if p.hasSource() && data.SourcePath == "" || p.hasDiff() && !data.HasPatch {
		return frame, fmt.Errorf("文件正文缺少已校验的源码或 Git patch")
	}
	frame.repoLifetime, frame.pageLifetime = a.readingLifetimes(owner)
	frame.preview = p.Preview()
	frame.guard = a.historyOwnerGuard(owner, p)
	frame.scene = a.fileBodyScene(owner, p)
	frame.document = a.fileBodyDocumentIdentity(p)
	frame.token = a.fileBodyFrameToken(owner, p)
	values := filebodyview.Values{Scene: frame.scene, Token: frame.token, DocumentID: frame.document, ReadingVersion: p.bodyReadingVersion, TextAvailable: p.hasSource(), Disabled: p.loadingSnapshot || !(contentAvailable(p) || p.Kind() == pagekind.Artifact && p.hasSource() && !p.fileJob.Busy)}
	if p.bodyDelivery.Version == p.bodyReadingVersion {
		values.Delivery = p.bodyDelivery
	}
	values.Kind = "source"
	targets := []string{"source"}
	if p.Preview() == 2 {
		values.Kind = "preview"
		targets = nil
	}
	if p.Preview() == 0 && p.Kind() != pagekind.Artifact {
		values.Kind = "diff"
		targets = []string{"new"}
		if a.effectiveReadingOptions(p).Layout == 0 {
			targets = []string{"old", "new"}
		}
	}
	pageOptions := a.effectiveReadingOptions(p)
	family, size := typeface.Of(a.prefs.Typefaces, values.Kind, a.prefs.Font, a.prefs.FontSize)
	options := filebodyview.Options{FontFamily: family, FontSize: size, TabSize: a.prefs.TabSize, Layout: pageOptions.Layout, Wrap: pageOptions.Wrap, SourceWrap: pageOptions.SourceWrap, ShowWhitespace: pageOptions.ShowWhitespace, NativeDiffMarkers: a.prefs.DiffMarkerPosition == preferences.MarkersNative, Theme: *a.colors.Code(c.Theme()), DynamicHunks: p.fileBody.Headers() != nil, ExpansionLines: 20, ContextLines: 3, UpIcon: appIcons["up"], DownIcon: appIcons["down"], CloseIcon: appIcons["close"]}
	options.DiffSplitPercent = a.layoutSize("diff-sides", p)
	if values.Kind == "diff" && p.hasDiff() {
		commits := p.comparison().Commits()
		for i, source := range p.diffSources() {
			role := tr(c, [2]string{"旧侧", "新侧"}[i])
			version, path := a.short(source.Revision), source.Path
			if source.Revision == p.repo.EmptyTree {
				version = tr(c, "空树")
			}
			if path == "" {
				path = tr(c, "此侧无文件")
			}
			tip := source.Revision + "\n" + path
			if title := commits[i].Subject(); title != "" {
				tip = title + "\n" + tip
			}
			options.DiffSources[i] = filebodyview.DiffSource{Label: role + " " + version, Tooltip: tip}
		}
	}
	if context := a.pageDiffContext(p); context == "full" {
		options.ContextLines = -1
	} else {
		var n int
		fmt.Sscanf(context, "%d", &n)
		if n == 0 {
			n = -1
		}
		options.ContextLines = n
	}

	options.DiffLabels = filebodyview.DiffLabels{CommentSelection: tr(c, "评论选中行"), Up: tr(c, "展开上方 20 行"), Down: tr(c, "展开下方 20 行"), AllAbove: tr(c, "展开上方全部隐藏行"), AllBelow: tr(c, "展开下方全部隐藏行"), All: tr(c, "展开此段"), Omitted: tr(c, "省略 %d 行")}
	options.ReaderLabels = filebodyview.ReaderLabels{InvalidPattern: tr(c, "正则无效"), MissingBracket: tr(c, "正则无效 · 缺少 ]"), NoMatches: tr(c, "没有匹配"), Position: tr(c, "当前 %d 行 · %d 列   共 %d 行"), InvalidPosition: tr(c, "请输入有效位置（1–%d 行）"), FindText: tr(c, "查找文本"), GoToText: tr(c, "跳转到行"), CloseFind: tr(c, "关闭文件内查找"), CloseGoTo: tr(c, "关闭文件跳行"), CaseSensitive: tr(c, "区分大小写"), WholeWord: tr(c, "全词匹配"), Regexp: tr(c, "正则表达式"), InSelection: tr(c, "仅选中范围"), Previous: tr(c, "上一个匹配"), Next: tr(c, "下一个匹配")}
	for _, target := range targets {
		args := readerInput{Scope: "page", Target: target, Repository: a.repositoryCommandKey(owner), Page: p.ID()}
		if !values.Disabled && p.hasDiff() || !values.Disabled && p.hasSource() {
			mount, err := a.readerMount(args)
			if err != nil {
				return frame, err
			}
			args = mount.args
			args.ProjectionToken = mount.identity
			frame.readers[target] = fileBodyReaderPlan{args: args, identity: mount.identity}
			binding := readerBinding{app: a, args: args}
			find, gotoKey := binding.fieldKey("find"), binding.fieldKey("goto")
			switch target {
			case "source":
				values.SourceFindKey, values.SourceGoToKey = find, gotoKey
			case "old":
				values.OldFindKey, values.OldGoToKey = find, gotoKey
			case "new":
				values.NewFindKey, values.NewGoToKey = find, gotoKey
			}
			if request := a.readerFocus; request.Token == mount.identity && request.Kind != "" {
				values.ReaderFocusTarget, values.ReaderFocusKind, values.ReaderFocusSerial = target, request.Kind, request.Serial
			}
		}
	}
	reading := p.fileBodyReadingValue()
	frame.model = filebodyview.New(values, options, reading, document).WithMarks(cli.BodyMarks(a.activeCLIMarks(owner, p), a.prefs.AutomationContentRead))
	if values.Kind == "diff" && !p.loadingSnapshot && (!values.Disabled || detailMatchesSnapshot(p) && p.CurrentPath() == p.detail.shown.CurrentPath()) && a.collaboration.store != nil {
		anchors := map[string]collaboration.Anchor{}
		locations := map[string]workingcommentread.Location{}
		published, _ := a.collaborationViewState(owner)
		var workingRows map[string]workingcommentread.Location
		if p.Kind() == pagekind.Working {
			workingRows = a.currentWorkingCommentRows(owner, p)
		}
		for id, anchor := range published.LineAnchors(a.collaborationSpace(owner)) {
			if row, ok := displayedWorkingCommentLine(p, anchor, workingRows[id]); ok {
				key := anchorEditor(anchor)
				anchors[key], locations[key] = anchor, row
				continue
			}
			if anchor.Path != p.CurrentPath() {
				continue
			}
			fresh, err := collaborationLineAnchor(p, anchor.Side, anchor.Line, anchor.EndLine)
			if err == nil && discussion.SameAnchor(anchor, fresh) {
				anchors[anchorEditor(fresh)] = fresh
			}
		}
		if strings.HasPrefix(p.notes.Editing(), "anchor:") {
			anchor, err := discussion.ParseAnchor(p.notes.Editing())
			if err == nil && anchor.Kind == "line" && anchor.Path == p.CurrentPath() {
				fresh, err := collaborationLineAnchor(p, anchor.Side, anchor.Line, anchor.EndLine)
				if err == nil && discussion.SameAnchor(anchor, fresh) || a.retainWorkingDraftAnchor(owner, p, anchor) {
					anchors[anchorEditor(anchor)] = anchor
				}
			}
		}
		reviews := []filebodyview.Review{}
		keys := []string{}
		for key := range anchors {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			anchor := anchors[key]
			m := a.collaborationModel(owner, p, true, &anchor, c.Locale())
			m.Scene += "/" + key
			m.TodayMillis = localDayMillis()
			mount := a.bindCollaborationMount(owner, p, &m, true)
			if frame.comments == nil {
				frame.comments = map[string]collaborationMount{}
			}
			frame.comments[mount.base] = mount
			if row, ok := locations[key]; ok {
				anchor.Line, anchor.EndLine = row.Line, row.End
			}
			sideLabel := tr(c, "新")
			if anchor.Side == "old" {
				sideLabel = tr(c, "旧")
			}
			m.Label = fmt.Sprintf("%s L%d", sideLabel, anchor.Line)
			if anchor.EndLine > anchor.Line {
				m.Label += fmt.Sprintf("–L%d", anchor.EndLine)
			}
			reviews = append(reviews, filebodyview.Review{Key: key, Side: anchor.Side, Line: anchor.EndLine, Model: m})
		}
		frame.model = frame.model.WithReviews(reviews)
	}
	return frame, nil
}
