package body

import (
	"math"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/filecontent"
	"xggit/internal/markdownui"
	"xggit/internal/markdownview"
)

func TestMarkdownReportChecksWholeFrameBeforeEffects(t *testing.T) {
	owner := MarkdownOwner("page", 1, 13, "file.md", "rev")
	if owner.Body != "13" || owner.Instance != 1 {
		t.Fatal(owner)
	}
	text := func(s string) string { return s }
	s := State{raw: "file"}
	if v := s.MarkdownSnapshot(markdownview.Values{Owner: owner}, text).Values(); v.Source != "file" || v.Owner != owner || v.Target != -1 {
		t.Fatal(v)
	}
	toc := NewOutline(&filecontent.Outline{Source: "doc", Headings: []filecontent.Heading{{Title: "header", Start: 99}}, Blocks: []filecontent.CodeBlock{{Index: 1, Key: "block"}}}, 45)
	s.outline = toc
	toc.target = 99
	frame := s.MarkdownSnapshot(markdownview.Values{}, text)
	toc.source.Headings[0].Title = "changed"
	toc.source.Blocks[0].Key = "changed"
	if h, ok := frame.Heading(0); !ok || h.Position != 99 || h.Title != "header" {
		t.Fatal(h)
	}
	if b, ok := frame.CodeBlock(1); !ok || b.Key != "block" {
		t.Fatal(b)
	}
	v := frame.Values()
	r := markdownui.Report{HasReading: true, ConsumedTarget: true, Target: v.Target}
	if ok, err := s.CheckMarkdown(v, r); !ok || err != nil {
		t.Fatal(ok, err)
	}
	toc.target++
	if ok, err := s.CheckMarkdown(v, r); ok || err != nil {
		t.Fatal(ok, err)
	}
	for _, bad := range []markdownui.Report{
		{HasReading: true, X: float32(math.Inf(1))}, {HasReading: true, Y: float32(math.NaN())}, {HasReading: true, Y: -1},
		{Actions: []markdownui.Action{{Kind: markdownui.CopyDiagram}, {Kind: 255}}},
	} {
		if _, err := s.CheckMarkdown(v, bad); err == nil {
			t.Fatalf("invalid report accepted %+v", bad)
		}
	}
	toc.version++
	if _, err := s.CheckMarkdown(v, r); err == nil {
		t.Fatal("stale version")
	}
	for _, name := range []string{"macos-light", "accent-light"} {
		paint := colors.New(name, nil)
		if style := MarkdownStyle(paint); style.Decorated != paint.Decorated("input.border") {
			t.Fatal(name)
		}
	}
}

func TestMarkdownActionsCarryOnlyTheirOwnArguments(t *testing.T) {
	for _, tc := range []struct {
		kind    markdownui.ActionKind
		command string
		input   MarkdownInput
		copy    bool
	}{
		{markdownui.OutlineVisible, "markdown.toc", MarkdownInput{Visible: cmdexec.Bool(false)}, false},
		{markdownui.OutlineFilter, "markdown.toc", MarkdownInput{Query: cmdexec.Text("source")}, false},
		{markdownui.OutlineHeading, "markdown.toc", MarkdownInput{Target: "8"}, false},
		{markdownui.DiagramMode, "markdown.diagram", MarkdownInput{Target: "8", Revision: "key", Mode: "source"}, false},
		{markdownui.CopyDiagram, "clipboard.copy", MarkdownInput{Target: "8", Revision: "key", Kind: "diagram"}, true},
		{markdownui.CopyCode, "clipboard.copy", MarkdownInput{Target: "8", Revision: "key", Kind: "markdown-code"}, true},
	} {
		id, input, copying := MarkdownAction(markdownui.Action{Kind: tc.kind, Index: 8, Key: "key", Value: "source"})
		if id != tc.command || !reflect.DeepEqual(input, tc.input) || copying != tc.copy {
			t.Fatal(tc.kind, id, input, copying)
		}
	}
}
