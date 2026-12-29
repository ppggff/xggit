package presentation

import (
	"fmt"
	"strconv"
	"xggit/internal/feature"
	"xggit/internal/preferences"
)

// Editor is the effective display configuration of one page or the defaults.
// The application keeps the distinction between an inherited and explicit
// source wrap when no wrapping option has been submitted.
type Editor struct {
	Layout, TabSize                  int
	DiffContext                      string
	Wrap, SourceWrap, ShowWhitespace bool
}

func (p Editor) Summary() feature.PresentationSummary {
	columns := 2
	if p.Layout == 1 {
		columns = 1
	}
	return feature.PresentationSummary{Kind: "editor", Value: preferences.DiffContext(p.DiffContext), Wrap: p.Wrap, SourceWrap: p.SourceWrap, Whitespace: p.ShowWhitespace, Columns: columns, TabWidth: p.TabSize}
}

func (args EditorRequest) Edit(value Editor, pending bool) (Editor, error) {
	if args.WrapEditor != "" && args.Wrap == nil {
		return value, fmt.Errorf("请选择是否自动换行")
	}
	if args.Context == "" && args.TabWidth == "" && args.Whitespace == nil && args.Wrap == nil && args.Columns == "" {
		return value, fmt.Errorf("至少提供一个显示设置")
	}
	if args.Scope != "page" && args.Scope != "defaults" {
		return value, fmt.Errorf("请选择本页或新页默认值")
	}
	if args.Scope == "page" && pending {
		return value, fmt.Errorf("目标页面不可用或正在恢复")
	}
	if args.Scope == "page" && args.TabWidth != "" {
		return value, fmt.Errorf("Tab 宽度属于应用设置，请使用 defaults")
	}
	candidate := value
	if args.Context != "" {
		candidate.DiffContext = args.Context
	}
	if args.TabWidth != "" {
		candidate.TabSize, _ = strconv.Atoi(args.TabWidth)
	}
	if args.Whitespace != nil {
		candidate.ShowWhitespace = *args.Whitespace
	}
	if args.Wrap != nil {
		source := candidate.SourceWrap
		if args.WrapEditor != "source" {
			candidate.Wrap = *args.Wrap
		}
		if args.WrapEditor != "diff" {
			source = *args.Wrap
		}
		candidate.SourceWrap = source
	}
	if args.Columns != "" {
		candidate.Layout = 0
		if args.Columns == "1" {
			candidate.Layout = 1
		}
	}

	return candidate, nil
}

func (r EditorRequest) Defaults() bool { return r.Scope == "defaults" }

// PlanEditor merges only the fields owned by the requested scope. Keep the
// exact persisted source-wrap override when the user did not edit wrapping.
func (args EditorRequest) PlanEditor(candidate *preferences.Values, pending bool, current func() Editor) (before, after feature.PresentationSummary, err error) {
	if args.Scope == "page" && !pending {
		value := current()
		candidate.Layout, candidate.Wrap, candidate.ShowWhitespace, candidate.DiffContext = value.Layout, value.Wrap, value.ShowWhitespace, value.DiffContext
		candidate.SourceWrap = preferences.SourceWrap(value.Wrap, value.SourceWrap)
	}
	value := Editor{Layout: candidate.Layout, TabSize: candidate.TabSize, Wrap: candidate.Wrap, SourceWrap: preferences.SourceWraps(candidate.Wrap, candidate.SourceWrap), ShowWhitespace: candidate.ShowWhitespace, DiffContext: candidate.DiffContext}
	updated, e := args.Edit(value, pending)
	if e != nil {
		err = e
		return
	}
	before, after = value.Summary(), updated.Summary()
	candidate.Layout, candidate.TabSize, candidate.Wrap, candidate.ShowWhitespace, candidate.DiffContext = updated.Layout, updated.TabSize, updated.Wrap, updated.ShowWhitespace, updated.DiffContext
	if args.Wrap != nil {
		candidate.SourceWrap = preferences.SourceWrap(updated.Wrap, updated.SourceWrap)
	}
	return
}
