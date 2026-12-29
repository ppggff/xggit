package body

import (
	"strconv"
	"xggit/internal/colors"
	"xggit/internal/markdownui"
	"xggit/internal/markdownview"
)

// MarkdownID is shared by the frame owner and its native document.
func MarkdownID(instance uint64) string { return strconv.FormatUint(instance, 10) }

func MarkdownOwner(page string, instance, document uint64, path, revision string) markdownview.Owner {
	return markdownview.Owner{Page: page, Instance: instance, Body: MarkdownID(document), Path: path, Revision: revision}
}

// MarkdownSnapshot reads the immutable outline directly. Only the detached
// projection leaves the feature; never pass the live document to the UI.
func (s State) MarkdownSnapshot(v markdownview.Values, t func(string) string) markdownview.Snapshot {
	v.Target = -1
	v.Labels = markdownview.Labels{Clear: t("清除筛选"), Details: t("详情"), HideDetails: t("收起详情"), Outline: t("文档目录"), Filter: t("筛选标题"), FilterPlaceholder: t("筛选标题…"), Heading: t("目录："), NoHeadings: t("没有匹配的标题"), Graph: t("图形"), Source: t("源码"), Copy: t("复制图表源码"), Failed: t("图表无法渲染，已显示源码"), Loading: t("正在绘制图表…"), Waiting: t("图形内存已满，可滚动后查看或切换到源码"), Image: t("Mermaid 图表"), CodeCopy: t("复制代码"), CopyLabel: t("复制"), Copied: t("已复制")}
	var headings []markdownview.Heading
	var blocks []markdownview.CodeBlock
	if toc := s.Outline(); toc != nil {
		v.Source = toc.Source()
		v.Open, v.Filter, v.Target = toc.Open(), toc.Filter(), toc.Target()
		v.Reading = markdownview.Reading{X: toc.X(), Y: toc.Y(), Version: toc.Version()}
		headings = make([]markdownview.Heading, 0, len(toc.source.Headings))
		for _, h := range toc.source.Headings {
			headings = append(headings, markdownview.Heading{Title: h.Title, Level: h.Level, Position: h.Start})
		}
		blocks = make([]markdownview.CodeBlock, 0, len(toc.source.Blocks))
		for _, d := range toc.source.Blocks {
			blocks = append(blocks, markdownview.CodeBlock{Index: d.Index, Key: d.Key, Mode: s.Diagram(d.Index, d.Key), Language: d.Language, Open: d.Open})
		}
	} else {
		v.Source = s.Text()
	}
	return markdownview.New(v, headings, blocks)
}

func MarkdownStyle(paint colors.Palette) markdownui.Style {
	v := markdownui.Style{Outline: paint.Icon("toc"), Copy: paint.Icon("copy"), Decorated: paint.Decorated("input.border")}
	if v.Decorated {
		v.InputBorder = paint.Widget("input.border")
	}
	if paint.Decorated("icon") {
		v.Outline, v.Copy = paint.Widget("icon"), paint.Widget("icon")
	}
	return v
}
