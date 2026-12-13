package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"xggit/internal/pageui"
	"xggit/internal/pageview"
)

type tagFrame struct {
	owner                  *session
	page                   *page
	guard                  commandKernelGuard
	scene, document, token string
	model                  pageview.Tag
	requests               map[string]UICommandRequest
}

func (a *App) tagScene(s *session, p *page) string {
	return a.pageMountScene("tag", s, p)
}
func (a *App) tagFrameToken(s *session, p *page) string {
	return preferenceKey([]any{a.tagScene(s, p), tagDocumentIdentity(p), p.tagReadingVersion, p.tag, p.historyJob.busy, p.historyJob.err})
}
func (a *App) projectTag(c *ui.Context, s *session, p *page) tagFrame {
	f := tagFrame{owner: s, page: p, guard: a.historyOwnerGuard(s, p), scene: a.tagScene(s, p), document: tagDocumentIdentity(p), requests: map[string]UICommandRequest{}}
	f.token = a.tagFrameToken(s, p)
	control := func(label, icon, id string, args uiCommandArgs) pageview.Control {
		args.Repository, args.Page = s.repo.Identity(), p.id
		key := id + ":" + preferenceKey(args)
		f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: id, Arguments: commandArguments(args), Source: "button"}
		color := paletteIcon(c, icon, a)
		if widgetDecorated(c, "icon", a) {
			color = paletteWidget(c, "icon", a)
		}
		return pageview.Control{IconColor: color, Key: key, Label: tr(c, label), Tooltip: tr(c, label), Icon: icon}
	}
	v := pageview.TagValues{ReadingVersion: p.tagReadingVersion, Scene: f.scene, Token: f.token, DocumentID: f.document, Error: jobErrorFor(c, &p.historyJob), Reading: p.tagReadingValue()}
	if tagPayloadReady(p) {
		info := p.tag
		v.Ready = true
		v.Info = pageview.TagInfo{Name: strings.TrimPrefix(info.Name, "refs/tags/"), OID: info.OID, Target: info.Target, TargetType: info.TargetType, Tagger: taggerLabel(info.Tagger), Message: info.Message, Annotated: info.Annotated}
		if p.rawGitObject() {
			v.Info.Raw = true
			v.Info.Name = tr(c, p.objectLabel())
		}
		v.CopyObject = control("复制标签对象", "hash", "clipboard.copy", uiCommandArgs{Kind: "tag-object", Target: info.Name})
		v.CopyTarget = control("复制目标对象", "hash", "clipboard.copy", uiCommandArgs{Kind: "tag-target", Target: info.Name})
		if v.Info.Raw {
			v.CopyTarget.Label = tr(c, "复制对象 ID")
		}
		v.CopyObject.Tooltip, v.CopyTarget.Tooltip = v.CopyObject.Label, v.CopyTarget.Label
		if info.TargetType == "commit" {
			v.Locate = control("定位到提交", "", "history.locate", uiCommandArgs{Target: info.Target})
		}
	}
	labels := []pageview.Label{}
	for _, entry := range []struct{ key, text string }{{"lightweight", "轻量标签"}, {"annotated", "附注标签"}, {"object", "标签对象："}, {"target", "目标："}, {"not-commit", "此标签不指向提交"}, {"raw-object", "此对象没有可直接定位的提交"}} {
		labels = append(labels, pageview.Label{Key: entry.key, Text: tr(c, entry.text)})
	}
	f.model = pageview.NewTag(v, labels, []pageview.Icon{{Name: "hash", SVG: appIcons["hash"]}})
	return f
}
func (a *App) consumeTagReport(frame tagFrame, report pageui.Report) error {
	if a.closing || a.current() != frame.owner || frame.owner.current() != frame.page || !frame.guard.matches(a.liveOpenPageGuard(frame.owner, frame.page)) || report.Scene != frame.scene || report.DocumentID != frame.document || report.Token != frame.token || frame.token != a.tagFrameToken(frame.owner, frame.page) {
		return fmt.Errorf("Tag场景已变化")
	}
	frame.page.captureTagComponentPose()
	for _, action := range report.Actions {
		if action.Scene != frame.scene || action.Token != frame.token || action.Source != "button" || frame.token != a.tagFrameToken(frame.owner, frame.page) {
			return fmt.Errorf("原Tag意图已失效")
		}
		request, ok := frame.requests[action.Key]
		if !ok {
			return fmt.Errorf("Tag控件缺少正式命令")
		}
		result := a.ExecuteUICommand(request)
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
	}
	return nil
}
func (a *App) tagView(c *ui.Context, s *session, p *page) {
	a.bindDiagnosticServices(c)
	if a.pageUI == nil {
		a.pageUI = pageui.New()
	}
	frame := a.projectTag(c, s, p)
	if a.tagMounted != p {
		a.tagMounted.captureTagComponentPose()
	}
	a.pageUI.ReleaseTags([]string{frame.scene})
	a.tagMounted, a.tagRendered = p, true
	p.tagSource = a.pageUI.TagSource(frame.scene)
	p.tagSourceOwner, p.tagSourceScene, p.tagSourceDocument = p, frame.scene, frame.document
	report := a.pageUI.RenderTag(c, frame.model)
	if err := a.consumeTagReport(frame, report); err != nil {
		a.error = err.Error()
	}
}
