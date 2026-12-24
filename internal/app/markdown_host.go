package app

import (
	"fmt"
	"math"
	"strconv"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/markdownui"
	"xggit/internal/markdownview"
)

// This host adapter constructs detached values. No page, session, App method
// value or command callback crosses into the component package.
func (a *App) markdownProjection(p *page) markdownview.Snapshot {
	owner := a.markdownOwner(p)
	v := markdownview.Values{WrapCode: a.prefs.MarkdownCodeWrap, Target: -1, ReadOnly: p.loadingSnapshot, Owner: owner}
	if p.toc != nil {
		v.Source = p.toc.source
	} else {
		v.Source = string(p.raw)
	}
	v.InputKey = pageFocusKey(p, "toc")
	v.InputLifetime = a.textLifetime(v.InputKey)
	v.Labels = markdownview.Labels{Clear: a.tr("清除筛选"), Details: a.tr("详情"), HideDetails: a.tr("收起详情"), Outline: a.tr("文档目录"), Filter: a.tr("筛选标题"), FilterPlaceholder: a.tr("筛选标题…"), Heading: a.tr("目录："), NoHeadings: a.tr("没有匹配的标题"), Graph: a.tr("图形"), Source: a.tr("源码"), Copy: a.tr("复制图表源码"), Failed: a.tr("图表无法渲染，已显示源码"), Loading: a.tr("正在绘制图表…"), Waiting: a.tr("图形内存已满，可滚动后查看或切换到源码"), Image: a.tr("Mermaid 图表"), CodeCopy: a.tr("复制代码"), CopyLabel: a.tr("复制"), Copied: a.tr("已复制")}
	headings := []markdownview.Heading{}
	blocks := []markdownview.CodeBlock{}
	if toc := p.toc; toc != nil {
		v.Open, v.Filter, v.Target = toc.open, toc.filter, toc.target
		v.Reading = markdownview.Reading{X: toc.scroll.X, Y: toc.scroll.Y, Version: toc.restoreVersion}
		for _, h := range toc.headings {
			headings = append(headings, markdownview.Heading{Title: h.title, Level: h.level, Position: h.start})
		}
		for _, d := range toc.blocks {
			blocks = append(blocks, markdownview.CodeBlock{Index: d.Index, Key: d.Key, Mode: diagramMode(p, d.Index, d.Key), Language: d.Language, Open: d.Open})
		}
	}
	return markdownview.New(v, headings, blocks)
}
func (a *App) markdownOwner(p *page) markdownview.Owner {
	owner := markdownview.Owner{Page: p.id, Instance: p.commandInstance, Body: strconv.FormatUint(p.markdownInstance, 10), Path: p.currentPath, Revision: p.sourceRev}
	if s := a.sessionForPage(p); s != nil {
		owner.Repository = a.repositoryCommandKey(s)
		if a.foregroundPage(s, p) {
			owner.Scene = a.pageMountScene("markdown", s, p)
		}
	}
	return owner
}

func (a *App) markdownStyle(c *ui.Context) markdownui.Style {
	v := markdownui.Style{Outline: paletteIcon(c, "toc", a), Copy: paletteIcon(c, "copy", a), Decorated: widgetDecorated(c, "input.border", a)}
	if v.Decorated {
		v.InputBorder = paletteWidget(c, "input.border", a)
	}
	if widgetDecorated(c, "icon", a) {
		v.Outline, v.Copy = paletteWidget(c, "icon", a), paletteWidget(c, "icon", a)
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
	if p.toc != nil && p.toc.restoreVersion != v.Reading.Version {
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
	if report.HasReading && p.toc != nil {
		p.toc.scroll.X, p.toc.scroll.Y = report.X, report.Y
		if report.ConsumedTarget && report.Target == v.Target && p.toc.target == v.Target {
			p.toc.target = -1
		}
	}
	for _, action := range report.Actions {
		args := cmdexec.Args{Repository: v.Owner.Repository, Page: v.Owner.Page}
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
		a.error = err.Error()
	}
}
func (a *App) markdownPreview(c *ui.Context, p *page) {
	if p.md == nil {
		return
	}
	a.bindDiagnosticServices(c)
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
		a.error = err.Error()
	}
}
