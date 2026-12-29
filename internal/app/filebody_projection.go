package app

// Native mount. Build a native document frame from the visible file, comparison and reading
// controls.

import (
	"fmt"
	"time"
	"xggit/internal/feature/body"

	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature/cli"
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
	return a.bodyKey(p).Native(p.commandInstance, p.SourcePath(), p.Scope())
}
func (a *App) fileBodyScene(owner *session, p *page) string {
	return a.pageMountScene("file-body", owner, detailMountPage(p))
}
func (a *App) fileBodyFrameToken(owner *session, p *page) string {
	return cmdkernel.Key([]any{a.fileBodyScene(owner, p), a.fileBodyDocumentIdentity(p), p.bodyViewport.Version(), p.Preview(), p.fileBody.Zoom(), p.fileBody.Fit(), p.loadingSnapshot, p.fileJob.Seq, p.fileJob.Busy, p.detailJob.Seq, p.detailJob.Busy, p.primaryJob.Seq, p.primaryJob.Busy, a.readerFocus, a.prefs.Font, a.prefs.FontSize, a.prefs.Typefaces["diff"], a.prefs.Typefaces["source"], a.prefs.TabSize, a.effectiveReadingOptions(p), a.tabLayouts[p.Kind()].DiffSplit, a.prefs.DiffMarkerPosition, a.pageDiffContext(p)})
}
func (a *App) fileBodyFrameValid(frame fileBodyFrame) bool {
	return !a.closing && frame.owner != nil && frame.page != nil && a.current() == frame.owner && frame.owner.current() == frame.page && frame.preview == frame.page.Preview() && frame.scene == a.fileBodyScene(frame.owner, frame.page) && frame.guard.Matches(a.liveHistoryGuard(frame.owner, frame.page)) && frame.document == a.fileBodyDocumentIdentity(frame.page) && frame.token == a.fileBodyFrameToken(frame.owner, frame.page)
}
func (a *App) projectFileBodyText(c *ui.Context, owner *session, p *page) (fileBodyFrame, error) {
	frame := fileBodyFrame{owner: owner, page: p, readers: map[string]fileBodyReaderPlan{}}
	if owner == nil || owner.repo == nil || p == nil || p.repo == nil {
		return frame, fmt.Errorf("文件正文缺少已安装的文档合同")
	}
	document, err := p.fileBody.InstalledDocument(p.bodyDocumentVersion)
	if err != nil {
		return frame, err
	}
	frame.repoLifetime, frame.pageLifetime = a.readingLifetimes(owner)
	frame.preview = p.Preview()
	frame.guard = a.historyOwnerGuard(owner, p)
	frame.scene = a.fileBodyScene(owner, p)
	frame.document = a.fileBodyDocumentIdentity(p)
	frame.token = a.fileBodyFrameToken(owner, p)
	pageOptions := a.effectiveReadingOptions(p)
	in := body.TextInput{Kind: p.Kind(), Scene: frame.scene, Token: frame.token, Document: frame.document,
		Version: p.bodyViewport.Version(), Delivery: p.bodyViewport.Delivery(), Loading: p.loadingSnapshot,
		FileBusy: p.fileJob.Busy, Ready: !p.loadingSnapshot && contentAvailable(p), Preview: p.Preview(), Layout: pageOptions.Layout}
	textFrame := p.fileBody.TextFrame(in)
	text := english.Text([]string{c.Locale()})
	family, size := typeface.Of(a.prefs.Typefaces, textFrame.Values.Kind, a.prefs.Font, a.prefs.FontSize)
	options := filebodyview.Options{
		FontFamily:        family,
		FontSize:          size,
		TabSize:           a.prefs.TabSize,
		Layout:            pageOptions.Layout,
		Wrap:              pageOptions.Wrap,
		SourceWrap:        pageOptions.SourceWrap,
		ShowWhitespace:    pageOptions.ShowWhitespace,
		NativeDiffMarkers: a.prefs.DiffMarkerPosition == preferences.MarkersNative,
		Theme:             *a.colors.Code(c.Theme()),
		DynamicHunks:      p.fileBody.Headers() != nil,
		ExpansionLines:    20,
		ContextLines:      3,
		UpIcon:            appIcons["up"],
		DownIcon:          appIcons["down"],
		CloseIcon:         appIcons["close"],
	}
	options.DiffSplitPercent = a.layoutSize("diff-sides", p)
	if textFrame.Values.Kind == "diff" && p.hasDiff() {
		body.SourceLabels(&options, p.diffSources(), p.comparison().Commits(), p.repo.EmptyTree, text, a.short)
	}
	body.TextLabels(&options, p.fileBody.EffectiveContext(pageOptions.Context), text)
	for _, target := range textFrame.Targets {
		if target == "" {
			continue
		}
		args := readerInput{Scope: "page", Target: target, Repository: a.repositoryCommandKey(owner), Page: p.ID()}
		mount, err := a.readerMount(args)
		if err != nil {
			return frame, err
		}
		args = mount.args
		args.ProjectionToken = mount.identity
		frame.readers[target] = fileBodyReaderPlan{args: args, identity: mount.identity}
		binding := readerBinding{app: a, args: args}
		request := a.readerFocus
		textFrame.ReaderKeys(target, binding.fieldKey("find"), binding.fieldKey("goto"), mount.identity, request.Token, request.Kind, request.Serial)
	}
	reading := p.fileBodyReadingValue()
	frame.model = filebodyview.New(textFrame.Values, options, reading, document).WithMarks(cli.BodyMarks(a.activeCLIMarks(owner, p), a.prefs.AutomationContentRead))
	if textFrame.ShowReviews(p.loadingSnapshot, func() bool { return detailMatchesSnapshot(p) && p.CurrentPath() == p.detail.shown.CurrentPath() }) && a.collaboration.store != nil {
		a.mountBodyReviews(&frame, c.Locale(), text)
	}
	return frame, nil
}

func (a *App) mountBodyReviews(frame *fileBodyFrame, locale string, text func(string) string) {
	owner, p := frame.owner, frame.page
	published, _ := a.collaborationViewState(owner)
	in := discussion.LineReviews{Space: a.collaborationSpace(owner), Path: p.CurrentPath(), Editing: p.notes.Editing(),
		Displayed: func(anchor collaboration.Anchor, location workingcommentread.Location) (workingcommentread.Location, bool) {
			return discussion.DisplayedWorkingLine(anchor, location, func() discussion.Content { return discussionContent(p) })
		},
		Fresh: func(side string, start, end int) (collaboration.Anchor, error) {
			return discussionContent(p).Line(side, start, end)
		},
		Retain: func(anchor collaboration.Anchor) bool { return a.retainWorkingDraftAnchor(owner, p, anchor) },
	}
	if p.Kind() == pagekind.Working {
		in.Working = a.currentWorkingCommentRows(owner, p)
	}
	rows := published.ReviewLines(in)
	reviews := make([]filebodyview.Review, 0, len(rows))
	for _, row := range rows {
		m := a.collaborationModel(owner, p, true, &row.Anchor, locale)
		m.Scene += "/" + row.Key
		m.TodayMillis = discussion.LocalDayMillis(time.Now())
		mount := a.bindCollaborationMount(owner, p, &m, true)
		if frame.comments == nil {
			frame.comments = map[string]collaborationMount{}
		}
		frame.comments[mount.editor.Base] = mount
		reviews = append(reviews, row.View(m, text))
	}
	frame.model = frame.model.WithReviews(reviews)
}
