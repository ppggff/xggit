package app

// Native mount. Bind tag text, scroll positions and actions to the mounted object and scene.

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/tag"
	"xggit/internal/pagekind"
	"xggit/internal/pageui"
	"xggit/internal/pageview"
	viewstate "xggit/internal/viewstate"

	"github.com/egoist/mygo/ui"
)

type tagFrame struct {
	owner                  *session
	page                   *page
	guard                  cmdkernel.Guard
	scene, document, token string
	model                  pageview.Tag
	requests               map[string]UICommandRequest
}

func (a *App) tagScene(s *session, p *page) string {
	return a.pageMountScene("tag", s, p)
}
func tagDocumentIdentity(p *page) string {
	return cmdkernel.Key([]any{p.SourceRevision(), p.tag.Name(), p.primaryJob.Seq})
}
func (a *App) tagFrameToken(s *session, p *page) string {
	return cmdkernel.Key([]any{a.tagScene(s, p), tagDocumentIdentity(p), p.tag.Moved(), p.tagContent.Loaded(), p.tagContent.Info(), p.primaryJob.Busy, p.primaryJob.Err})
}

// tagReadingValue is where the text is scrolled to: what the component shows, or
// what is recorded while it does not show this page.
func (p *page) tagReadingValue() pageview.Reading {
	if p != nil && p.Kind() == pagekind.Tag && p.tagSource.owner == p {
		pose, ok := p.tagSource.native.Read()
		if ok && pose.Ready && pose.Version == p.tag.Moved() && pose.Scene == p.tagSource.scene && pose.DocumentID == p.tagSource.document && pose.DocumentID == tagDocumentIdentity(p) && viewstate.ValidCoordinate(float64(pose.X)) && viewstate.ValidCoordinate(float64(pose.Y)) {
			return pageview.Reading{X: pose.X, Y: pose.Y}
		}
	}
	if p == nil {
		return pageview.Reading{}
	}
	return p.tag.Reading()
}
func (p *page) captureTagComponentPose() {
	if p != nil {
		p.tag = p.tag.WithReading(p.tagReadingValue())
	}
}
func (a *App) projectTag(c *ui.Context, s *session, p *page) tagFrame {
	f := tagFrame{owner: s, page: p, guard: a.historyOwnerGuard(s, p), scene: a.tagScene(s, p), document: tagDocumentIdentity(p), token: a.tagFrameToken(s, p), requests: map[string]UICommandRequest{}}
	paint := a.paint(c)
	model, actions := tag.View(p.tag.DocumentTarget(p.SourceRevision()), p.tagContent, tag.Frame{
		Repository: s.repo.Identity(), Page: p.ID(),
		Values: pageview.TagValues{ReadingVersion: p.tag.Moved(), Scene: f.scene, Token: f.token, DocumentID: f.document, Error: jobErrorFor(c, p.primaryReadSlot()), Reading: p.tagReadingValue()},
		Text:   func(text string) string { return tr(c, text) },
		Style: func(icon string) pageview.Control {
			return pageview.Control{IconColor: paint.Control(icon)}
		},
		Icons: []pageview.Icon{{Name: "hash", SVG: appIcons["hash"]}},
	})
	f.model = model
	for key, v := range actions {
		f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: v.Command, Arguments: v.Arguments, Source: "button"}
	}
	return f
}
func (a *App) consumeTagReport(frame tagFrame, report pageui.Report) error {
	if a.closing || a.current() != frame.owner || frame.owner.current() != frame.page || !frame.guard.Matches(a.liveOpenPageGuard(frame.owner, frame.page)) || report.Scene != frame.scene || report.DocumentID != frame.document || report.Token != frame.token || frame.token != a.tagFrameToken(frame.owner, frame.page) {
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
	a.bindClipboard(c)
	a.ensurePageUI()
	frame := a.projectTag(c, s, p)
	a.tagMount.show(p, frame.scene, (*page).captureTagComponentPose, a.pageUI.ReleaseTags)
	p.tagSource = pageSource[pageui.Source]{native: a.pageUI.TagSource(frame.scene), owner: p, scene: frame.scene, document: frame.document}
	report := a.pageUI.RenderTag(c, frame.model)
	if err := a.consumeTagReport(frame, report); err != nil {
		a.reportError(err.Error())
	}
}

func (a *App) beginTagMount() { a.tagMount.rendered = false }

func (a *App) releaseHiddenTag() {
	if a.pageUI != nil {
		a.tagMount.releaseHidden((*page).captureTagComponentPose, a.pageUI.ReleaseTags)
	}
}
