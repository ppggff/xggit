package body

import (
	"fmt"
	"math"
	"strconv"
	"xggit/internal/cmdexec"
	"xggit/internal/markdownui"
	"xggit/internal/markdownview"
)

type MarkdownInput struct {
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

// CheckMarkdown validates the complete report before even a native reading
// can be installed. A changed target may be observed but not consumed.
func (s State) CheckMarkdown(v markdownview.Values, report markdownui.Report) (bool, error) {
	if s.Outline() != nil && s.Outline().Version() != v.Reading.Version {
		return false, fmt.Errorf("Markdown阅读快照已替换")
	}
	if report.HasReading && (report.X < 0 || report.Y < 0 || math.IsNaN(float64(report.X)) || math.IsNaN(float64(report.Y)) || math.IsInf(float64(report.X), 0) || math.IsInf(float64(report.Y), 0)) {
		return false, fmt.Errorf("Markdown滚动位置无效")
	}
	for _, action := range report.Actions {
		if action.Kind < markdownui.OutlineVisible || action.Kind > markdownui.CopyCode {
			return false, fmt.Errorf("未知Markdown语义事件")
		}
	}

	return report.ConsumedTarget && report.Target == v.Target && s.outline != nil && s.outline.Target() == v.Target, nil
}

// MarkdownAction chooses the semantic command but cannot choose its page.
// The host supplies both address fields from the validated frame.
func MarkdownAction(action markdownui.Action) (string, MarkdownInput, bool) {
	var args MarkdownInput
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

	return id, args, action.Kind == markdownui.CopyCode || action.Kind == markdownui.CopyDiagram
}
