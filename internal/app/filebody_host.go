package app

// Native mount. Mount the file body, consume validated reader reports and forward input to
// commands.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/feature/body"
	"xggit/internal/filebodyui"
	"xggit/internal/filebodyview"

	"github.com/egoist/mygo/ui"
)

func (a *App) consumeFileBodyReport(f fileBodyFrame, report filebodyui.Report) error {
	if report.Scene != f.scene || report.DocumentID != f.document || report.Token != f.token {
		return fmt.Errorf("文件正文报告目标已变化")
	}
	values := f.model.Values()
	feedback := body.Feedback{Actions: len(report.Actions), Comments: len(report.Comments), SplitPercent: report.DiffSplitPercent, Delivery: report.DeliveryConsumed}
	// A navigation command can finish while the previous native frame unwinds.
	// Discard only its passive report, before registering inputs or consuming
	// reading delivery. Explicit actions and provisional source folds still fail.
	loading := f.page != nil && f.page.loadingSnapshot && f.owner != nil && a.current() == f.owner && f.owner.current() != nil && renderedDetailPage(f.owner.current()) == f.page && f.scene == a.fileBodyScene(f.owner, f.page) && f.token == a.fileBodyFrameToken(f.owner, f.page)
	if (!loading && !a.fileBodyFrameValid(f)) || !f.page.bodySource.native.Owns(report.Mount) || report.ReadingVersion != f.page.bodyReadingVersion {
		if feedback.Passive(&values, f.model, report.Reading.Code.Folds) {
			return nil
		}
		return fmt.Errorf("文件正文来源已变化")
	}
	if report.Error != "" {
		return fmt.Errorf("%s", report.Error)
	}
	if f.page.loadingSnapshot {
		return nil
	}
	for _, input := range report.Inputs {
		if !body.RecognizedField(&values, input.Key) {
			return fmt.Errorf("文件正文输入身份无效")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	for _, overlay := range report.Overlays {
		_, registered := f.readers[overlay.Key]
		region, err := body.OverlayRegion(overlay.Key, registered, values.Disabled)
		if err != nil {
			return err
		}
		a.ensureKeyboardUI()
		a.keyboardUI.RegisterOverlay(pageFocusKey(f.page, region), overlay.Element)
	}
	if report.Kind != values.Kind || !f.page.acceptsBodyPose(report) {
		return fmt.Errorf("文件正文阅读位置已失效")
	}
	f.page.installBodyComponentPose(report)
	original := f.token
	// Native folding is a provisional component gesture. Only its finite ranges
	// enter the original formal reader action; the primitive pose port ignores it.
	if body.FoldsChanged(f.page.hasSource(), values.Kind, f.model, report.Reading.Code.Folds) {
		plan, ok := f.readers["source"]
		if !ok {
			return fmt.Errorf("折叠缺少原源码合同")
		}
		args := plan.args.FoldEdit(report.Reading.Code.Folds)
		result := a.invokeCommand("reader.control", "button", args)
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		f.token = a.fileBodyFrameToken(f.owner, f.page)
	}
	for _, action := range report.Actions {
		if action.Scene != f.scene || action.DocumentID != f.document || action.Token != original || !a.fileBodyFrameValid(f) {
			return fmt.Errorf("文件正文语义意图已失效")
		}
		event := body.ReaderEvent(action)
		step, err := event.Interpret(f.document, values.Kind, f.page.hasDiff())
		if err != nil {
			return err
		}
		var result cmdexec.Result
		switch step.Kind {
		case body.UseControl:
			request, ok := f.requests[action.Key]
			if !ok {
				return fmt.Errorf("文件控件缺少正式命令合同")
			}
			request.Source = action.Source
			result = a.ExecuteUICommand(request)
		case body.CommentRange:
			anchor, err := discussionContent(f.page).Line(action.Target, step.First, step.Last)
			if err != nil {
				return err
			}
			result = a.submitCollaboration("collaboration.view", collaboration.Request{Repository: a.repositoryCommandKey(f.owner), Page: f.page.ID(), Kind: "edit", Target: collaboration.AnchorEditor(anchor)})
		case body.CopySection:
			result = a.invokeCommand("clipboard.copy", action.Source, bodyMenuInput{Repository: f.owner.repo.Identity(), Page: f.page.ID(), Kind: step.CopyKind, Target: step.Target})
		case body.ExpandSection:
			result = a.invokeCommand("diff.expand", action.Source, diffInput{Repository: f.owner.repo.Identity(), Page: f.page.ID(), ProjectionToken: a.diffReadingToken(f.page), Region: action.Region, Direction: action.Direction, Edge: action.Edge})
		default:
			plan, ok := f.readers[action.Target]
			if !ok {
				return fmt.Errorf("未知文件阅读文本侧")
			}
			args, err := event.Edit(plan.args)
			if err != nil {
				return err
			}
			result = (readerBinding{app: a, args: args}).send(args.Mode, action.Source, nil)
		}
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		// Only another step from this report may advance this frame's token; all
		// original scene/document and per-reader identities remain frozen.
		f.token = a.fileBodyFrameToken(f.owner, f.page)
	}
	if len(report.Comments) > 0 {
		if !a.fileBodyFrameValid(f) {
			return fmt.Errorf("评论来源已变化")
		}
		for _, comments := range report.Comments {
			mount := commentMountForScene(f.comments, comments.Scene)
			if !mount.live(a) {
				return fmt.Errorf("行内评论挂载已变化")
			}
			a.consumeCollaborationActions(mount, comments.Actions)
		}
	}
	if !a.fileBodyFrameValid(f) {
		return nil
	}
	if feedback.Acknowledges(values.Delivery.Version, f.page.bodyDelivery.Version) {
		f.page.bodyDelivery = filebodyview.Delivery{}
	}
	a.consumeDocumentFocus(report.ReaderFocusConsumed, values.ReaderFocusSerial)
	if report.DiffSplitPercent != 0 {
		value, err := feedback.SplitValue(&values, f.model.Options().Layout)
		if err != nil {
			return err
		}
		r := a.invokeReadingPresentation(f.page, "layout.resize", "button", splitInput{Panel: "diff-sides", Value: value})
		if r.Error != nil {
			return fmt.Errorf("%s", r.Error.Message)
		}
	}
	return nil
}

func (a *App) fileView(c *ui.Context, s *session, p *page) {
	if s == nil || p == nil {
		return
	}
	a.bindClipboard(c)
	frame, err := a.projectFileBodySurface(c, s, p)
	if err != nil {
		a.reportError(err.Error())
		return
	}
	if a.fileBodyUI == nil {
		a.fileBodyUI = filebodyui.New()
	}
	a.fileBodyMount.show(p, frame.scene, (*page).captureBodyComponentPose, a.fileBodyUI.ReleaseScenes)
	a.installInlineComments(frame.comments)
	report := a.fileBodyUI.Render(c, frame.model)
	a.bindFileBodySource(frame)
	if report.ToolbarSlot.Valid() {
		report.ToolbarSlot.Children(func() { a.markdownTOCButton(c, p) })
	}
	if report.ContentSlot.Valid() {
		report.ContentSlot.Children(func() { a.markdownPreview(c, p) })
	}

	if err := a.consumeFileBodyReport(frame, report); err != nil {
		if p.bodySource.native.Owns(report.Mount) && a.fileBodyFrameValid(frame) {
			a.fileBodyUI.Reject(frame.scene)
		}
		a.reportError(err.Error())
	}
	if !p.loadingSnapshot && a.fileBodyFrameValid(frame) && (frame.model.Values().Kind == "source" && p.hasSource() || frame.model.Values().Kind == "diff" && p.hasDiff()) {
		region := "code"
		if frame.model.Values().Kind == "diff" {
			region = "diff"
		}
		a.registerNativeKeyboard(pageFocusKey(p, region), "filebody", frame.scene, "", frame.document, 0)
	}
}

func (a *App) bindFileBodySource(f fileBodyFrame) {
	p := f.page
	p.bodySource = pageSource[filebodyui.Source]{native: a.fileBodyUI.Source(f.scene), owner: p, scene: f.scene, document: f.document}
	p.bodySourceModel = p.fileBody.Model()
	p.bodyRepoLifetime, p.bodyPageLifetime = f.repoLifetime, f.pageLifetime
}

func (a *App) revealCommentLine(p *page, side string, number int) {
	if after, ok := p.fileBody.CommentReading(side, number, a.fileBodyDiffOptions(p)); ok {
		p.fileBody = p.fileBody.WithReading(after)
		p.bodyReadingVersion++
		p.bodyDelivery = filebodyview.Delivery{Kind: "reveal", Version: p.bodyReadingVersion}
	}
}

type splitInput struct {
	cmdexec.Empty
	Value      string `json:"value,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Panel      string `json:"panel,omitempty"`
}

func (v splitInput) WithOwner(owner cmdexec.Address) cmdexec.Payload {
	v.Repository, v.Page = owner.Repository, owner.Page
	return v
}

func (a *App) beginFileBodyMount() { a.fileBodyMount.rendered = false }

func (a *App) releaseHiddenFileBody() {
	if a.fileBodyUI != nil && a.fileBodyMount.releaseHidden((*page).captureBodyComponentPose, a.fileBodyUI.ReleaseScenes) {
		a.installInlineComments(nil)
	}
}
