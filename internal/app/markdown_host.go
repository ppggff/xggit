package app

// Native mount. Bind preview controls and outline reports to the document rendered in the
// current frame.

import (
	"fmt"
	"math"
	"strconv"

	"xggit/internal/cmdexec"
	"xggit/internal/markdownui"
	"xggit/internal/markdownview"

	"github.com/egoist/mygo/ui"
)

// This host adapter constructs detached values. No page, session, App method
// value or command callback crosses into the component package.
func (a *App) markdownProjection(p *page) markdownview.Snapshot {
	owner := a.markdownOwner(p)
	v := markdownview.Values{WrapCode: a.prefs.MarkdownCodeWrap, Target: -1, ReadOnly: p.loadingSnapshot, Owner: owner}
	if p.fileBody.Outline() != nil {
		v.Source = p.fileBody.Outline().Source()
	} else {
		v.Source = p.fileBody.Text()
	}
	v.InputKey = pageFocusKey(p, "toc")
	v.InputLifetime = a.textLifetime(v.InputKey)
	v.Labels = markdownview.Labels{Clear: a.tr("清除筛选"), Details: a.tr("详情"), HideDetails: a.tr("收起详情"), Outline: a.tr("文档目录"), Filter: a.tr("筛选标题"), FilterPlaceholder: a.tr("筛选标题…"), Heading: a.tr("目录："), NoHeadings: a.tr("没有匹配的标题"), Graph: a.tr("图形"), Source: a.tr("源码"), Copy: a.tr("复制图表源码"), Failed: a.tr("图表无法渲染，已显示源码"), Loading: a.tr("正在绘制图表…"), Waiting: a.tr("图形内存已满，可滚动后查看或切换到源码"), Image: a.tr("Mermaid 图表"), CodeCopy: a.tr("复制代码"), CopyLabel: a.tr("复制"), Copied: a.tr("已复制")}
	headings := []markdownview.Heading{}
	blocks := []markdownview.CodeBlock{}
	if toc := p.fileBody.Outline(); toc != nil {
		v.Open, v.Filter, v.Target = toc.Open(), toc.Filter(), toc.Target()
		v.Reading = markdownview.Reading{X: toc.X(), Y: toc.Y(), Version: toc.Version()}
		for _, h := range toc.Headings() {
			headings = append(headings, markdownview.Heading{Title: h.Title, Level: h.Level, Position: h.Start})
		}
		for _, d := range toc.Blocks() {
			blocks = append(blocks, markdownview.CodeBlock{Index: d.Index, Key: d.Key, Mode: p.fileBody.Diagram(d.Index, d.Key), Language: d.Language, Open: d.Open})
		}
	}
	return markdownview.New(v, headings, blocks)
}
func (a *App) markdownOwner(p *page) markdownview.Owner {
	owner := markdownview.Owner{Page: p.ID(), Instance: p.commandInstance, Body: strconv.FormatUint(p.markdownInstance, 10), Path: p.CurrentPath(), Revision: p.SourceRevision()}
	if s := a.sessionForPage(p); s != nil {
		owner.Repository = a.repositoryCommandKey(s)
		if a.foregroundPage(s, p) {
			owner.Scene = a.pageMountScene("markdown", s, p)
		}
	}
	return owner
}

func (a *App) markdownStyle(c *ui.Context) markdownui.Style {
	paint := a.paint(c)
	v := markdownui.Style{Outline: paint.Icon("toc"), Copy: paint.Icon("copy"), Decorated: paint.Decorated("input.border")}
	if v.Decorated {
		v.InputBorder = paint.Widget("input.border")
	}
	if paint.Decorated("icon") {
		v.Outline, v.Copy = paint.Widget("icon"), paint.Widget("icon")
	}
	return v
}

// Only the native reading report can be consumed without a user execution.
// All semantic events enter the existing stable command with the frozen target.
func (a *App) consumeMarkdownReport(p *page, frame markdownview.Snapshot, report markdownui.Report) error {
	v := frame.Values()
	if a.closing || p == nil || p.md == nil || v.Owner.Scene == "" || a.markdownOwner(p) != v.Owner {
		return fmt.Errorf("Markdown阅读目标已变化")
	}
	if p.fileBody.Outline() != nil && p.fileBody.Outline().Version() != v.Reading.Version {
		return fmt.Errorf("Markdown阅读快照已替换")
	}
	if report.HasReading && (report.X < 0 || report.Y < 0 || math.IsNaN(float64(report.X)) || math.IsNaN(float64(report.Y)) || math.IsInf(float64(report.X), 0) || math.IsInf(float64(report.Y), 0)) {
		return fmt.Errorf("Markdown滚动位置无效")
	}
	for _, action := range report.Actions {
		if action.Kind < markdownui.OutlineVisible || action.Kind > markdownui.CopyCode {
			return fmt.Errorf("未知Markdown语义事件")
		}
	}
	if report.Input.Valid() {
		a.registerNativeInput(v.InputKey, report.Input)
	}
	if report.HasReading && p.fileBody.Outline() != nil {
		p.fileBody = p.fileBody.Scrolled(report.X, report.Y, report.ConsumedTarget && report.Target == v.Target && p.fileBody.Outline().Target() == v.Target)
	}
	for _, action := range report.Actions {
		args := markdownInput{Repository: v.Owner.Repository, Page: v.Owner.Page}
		id := "markdown.toc"
		switch action.Kind {
		case markdownui.OutlineVisible:
			args.Visible = cmdexec.Bool(action.Visible)
		case markdownui.OutlineFilter:
			args.Query = cmdexec.Text(action.Value)
		case markdownui.OutlineHeading:
			args.Target = strconv.Itoa(action.Index)
		case markdownui.DiagramMode:
			id = "markdown.diagram"
			args.Target, args.Revision, args.Mode = strconv.Itoa(action.Index), action.Key, action.Value
		case markdownui.CopyCode:
			id = "clipboard.copy"
			args.Kind, args.Target, args.Revision = "markdown-code", strconv.Itoa(action.Index), action.Key
		case markdownui.CopyDiagram:
			id = "clipboard.copy"
			args.Kind, args.Target, args.Revision = "diagram", strconv.Itoa(action.Index), action.Key
		}
		r := a.invokeCommand(id, "button", args)
		if (action.Kind == markdownui.CopyCode || action.Kind == markdownui.CopyDiagram) && r.Status == "completed" {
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

type markdownInput struct {
	cmdexec.Empty
	Mode       string  `json:"mode,omitempty"`
	Repository string  `json:"repository,omitempty"`
	Page       string  `json:"page,omitempty"`
	Target     string  `json:"target,omitempty"`
	Revision   string  `json:"revision,omitempty"`
	Kind       string  `json:"kind,omitempty"`
	Query      *string `json:"query,omitempty"`
	Visible    *bool   `json:"visible,omitempty"`
}

func (a *App) beginMarkdownMount() { a.markdownRendered = false }

func (a *App) releaseHiddenMarkdown() {
	if !a.markdownRendered && a.visibleMarkdown != nil {
		a.visibleMarkdown.ReleaseDiagrams()
		a.visibleMarkdown = nil
	}
}
