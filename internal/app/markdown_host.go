package app

// Native mount. Bind preview controls and outline reports to the document rendered in the
// current frame.

import (
	"fmt"

	"xggit/internal/feature/body"
	"xggit/internal/markdownui"
	"xggit/internal/markdownview"

	"github.com/egoist/mygo/ui"
)

// This host adapter constructs detached values. No page, session, App method
// value or command callback crosses into the component package.
func (a *App) markdownProjection(p *page) markdownview.Snapshot {
	owner := a.markdownOwner(p)
	key := pageFocusKey(p, "toc")
	return p.fileBody.MarkdownSnapshot(markdownview.Values{WrapCode: a.prefs.MarkdownCodeWrap, ReadOnly: p.loadingSnapshot, Owner: owner, InputKey: key, InputLifetime: a.textLifetime(key)}, a.tr)
}
func (a *App) markdownOwner(p *page) markdownview.Owner {
	owner := body.MarkdownOwner(p.ID(), p.commandInstance, p.markdownInstance, p.CurrentPath(), p.SourceRevision())
	if s := a.sessionForPage(p); s != nil {
		owner.Repository = a.repositoryCommandKey(s)
		if a.foregroundPage(s, p) {
			owner.Scene = a.pageMountScene("markdown", s, p)
		}
	}
	return owner
}

func (a *App) markdownStyle(c *ui.Context) markdownui.Style { return body.MarkdownStyle(a.paint(c)) }

// Only the native reading report can be consumed without a user execution.
// All semantic events enter the existing stable command with the frozen target.
func (a *App) consumeMarkdownReport(p *page, frame markdownview.Snapshot, report markdownui.Report) error {
	v := frame.Values()
	if a.closing || p == nil || p.md == nil || v.Owner.Scene == "" || a.markdownOwner(p) != v.Owner {
		return fmt.Errorf("Markdown阅读目标已变化")
	}
	consume, err := p.fileBody.CheckMarkdown(v, report)
	if err != nil {
		return err
	}
	if report.Input.Valid() {
		a.registerNativeInput(v.InputKey, report.Input)
	}
	if report.HasReading && p.fileBody.Outline() != nil {
		p.fileBody = p.fileBody.Scrolled(report.X, report.Y, consume)
	}
	for _, action := range report.Actions {
		id, args, copied := body.MarkdownAction(action)
		args.Repository, args.Page = v.Owner.Repository, v.Owner.Page
		r := a.invokeCommand(id, "button", args)
		if copied && r.Status == "completed" {
			p.md.CopyCompleted(action.Index, action.Key)
		}
		if r.Status == "rejected" || r.Status == "failed" {
			return fmt.Errorf("%s", r.Error)
		}
	}
	return nil
}

// The two rendering assembly points are restricted to projection, component
// invocation and bounded report consumption. UI construction lives in markdownui.
func (a *App) markdownTOCButton(c *ui.Context, p *page) {
	if p.md == nil {
		return
	}
	frame := a.markdownProjection(p)
	report := p.md.Outline(c, frame, a.markdownStyle(c))
	if p.loadingSnapshot {
		return
	}
	if err := a.consumeMarkdownReport(p, frame, report); err != nil {
		a.reportError(err.Error())
	}
}
func (a *App) markdownPreview(c *ui.Context, p *page) {
	if p.md == nil {
		return
	}
	a.bindClipboard(c)
	frame := a.markdownProjection(p)
	if a.visibleMarkdown != nil && a.visibleMarkdown != p.md {
		a.visibleMarkdown.ReleaseDiagrams()
	}
	a.visibleMarkdown, a.markdownRendered = p.md, true
	report := p.md.Document(c, frame, a.markdownStyle(c))
	if p.loadingSnapshot {
		return
	}
	if err := a.consumeMarkdownReport(p, frame, report); err != nil {
		a.reportError(err.Error())
	}
}

type markdownInput = body.MarkdownInput

func (a *App) beginMarkdownMount() { a.markdownRendered = false }

func (a *App) releaseHiddenMarkdown() {
	if !a.markdownRendered && a.visibleMarkdown != nil {
		a.visibleMarkdown.ReleaseDiagrams()
		a.visibleMarkdown = nil
	}
}
