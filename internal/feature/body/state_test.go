package body

import (
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/filebodyview"
	"xggit/internal/filecontent"
	"xggit/internal/filereading"
	"xggit/internal/gitread"
	"xggit/internal/readingcontrol"

	"github.com/egoist/mygo/ui/editor"
)

func markedState() State {
	v := &filecontent.Outline{Source: "a", Headings: []filecontent.Heading{{Start: 42}}, Diagrams: []filecontent.CodeBlock{{Index: 2, Key: "hash"}}}
	return New().WithOutline(NewOutline(v, 7))
}
func TestSnapshotsOwnTheirDocumentAndPose(t *testing.T) {
	raw := []byte("abc")
	module := &gitread.SubmoduleInfo{Path: "one"}
	outline := &filecontent.Outline{Source: "source", Headings: []filecontent.Heading{{Start: 2}}, Blocks: []filecontent.CodeBlock{{Index: 1}}, Diagrams: []filecontent.CodeBlock{{Index: 1, Key: "d"}}}
	modes := map[string]string{"1:d": "source"}
	var pose filebodyview.Reading
	pose.Diff.Revealed = [][2]int{{4, 7}}
	s := New().WithRaw(raw).WithNotice(module, true, 9, 11).WithReading(pose).WithOutline(NewOutline(outline, 17)).WithDiagrams(modes).WithArtifact("diff", "change").WithContext("full", true).At(2, 3).WithZoom(2, true)
	raw[0] = 'z'
	s.Raw()[1] = 'x'
	module.Path = "x"
	s.Module().Path = "y"
	outline.Headings[0].Start = 10
	outline.Blocks[0].Index = 20
	outline.Diagrams[0].Index = 30
	o := s.Outline()
	o.Headings()[0].Start = 40
	o.Blocks()[0].Index = 50
	o.Diagrams()[0].Index = 60
	pose.Diff.Revealed[0][0] = 1
	s.Reading().Diff.Revealed[0][0] = 2
	delete(modes, "1:d")
	delete(s.Diagrams(), "1:d")
	if s.Text() != "abc" || !s.Loaded() || string(s.Raw()) != "abc" || s.Module().Path != "one" || !s.Large() || s.Size() != 9 || s.DiffSize() != 11 || s.Reading().Diff.Revealed[0][0] != 4 || s.Diagram(1, "d") != "source" {
		t.Fatal("a borrowed value changed its owner")
	}
	if o.Source() != "source" || o.Headings()[0].Start != 2 || o.Blocks()[0].Index != 1 || o.Diagrams()[0].Index != 1 || o.Instance() != 17 || o.Target() != -1 {
		t.Fatal(o)
	}
	cleared := s.Cleared()
	if cleared.Raw() != nil || cleared.Loaded() || cleared.Module() != nil || cleared.Outline() != nil || cleared.Large() || cleared.Size() != 0 || cleared.Diagrams() != nil || cleared.DiffSize() != 0 || cleared.Zoom() != 2 || !cleared.Fit() || cleared.X() != 2 || cleared.Y() != 3 || cleared.Context() != "full" || !cleared.Full() || cleared.ArtifactName() != "change" || cleared.ArtifactKind() != "diff" {
		t.Fatal(cleared)
	}
	if empty := New().WithRaw([]byte{}); !empty.Loaded() || empty.Raw() == nil {
		t.Fatal("empty file became unread")
	}
}
func TestRestoredPanelRequiresTheSameDiagram(t *testing.T) {
	s := markedState()
	restored := s.RestoredPanel(true, "find", 8, 9, map[string]string{"2:hash": "source", "2:other": "source", "1:hash": "source"})
	o := restored.Outline()
	if o.Filter() != "find" || !o.Open() || o.X() != 8 || o.Y() != 9 || o.Version() != 1 || o.Scroll() != [2]float32{8, 9} || o.Target() != -1 || len(restored.Diagrams()) != 1 {
		t.Fatal(restored)
	}
	if s.Outline().Open() || s.Outline().Version() != 0 || s.Diagram(2, "hash") != "graph" {
		t.Fatal("old preview was edited")
	}
	target := restored.WithPanel(false, "", 42)
	if target.Scrolled(4, 8, false).Outline().Target() != 42 || target.Scrolled(8, 9, true).Outline().Target() != -1 || target.Outline().Target() != 42 {
		t.Fatal("target consumption")
	}
	preview := restored.Preview()
	saved := RestorePreview(preview)
	delete(preview.DiagramModes, "2:hash")
	delete(saved.Save().DiagramModes, "2:hash")
	if saved.Save().DiagramModes["2:hash"] != "source" || restored.Diagram(2, "hash") != "source" {
		t.Fatal("saved mode aliases its source")
	}
	src := Saved{DiffContext: "bogus", FullContext: true, ArtifactKind: "patch"}
	if Restore(src).Save() != src || s.Restored(src).Context() != "" || s.Restored(src).EffectiveContext("3") != "full" || s.EffectiveContext("3") != "3" {
		t.Fatal("save versus installation")
	}
	if !reflect.DeepEqual(New().RestoredPanel(true, "x", 1, 2, maps.Clone(preview.DiagramModes)), New()) || New().Scrolled(2, 3, true).Outline() != nil {
		t.Fatal("manufactured a document")
	}
}
func TestImageAndOutlineCommandsCalculateBeforeAndAfter(t *testing.T) {
	h := fileFixture()
	h.page = Page{State: New().WithContent(&filecontent.Content{ImageData: "png"}, 1).WithZoom(1, true), Preview: 2, Path: "pic.png", Revision: "r", FittedZoom: 2}
	c := h.commands()
	c.Run(t, "image.zoom", `{"direction":"in"}`)
	if h.before.Zoom != 1 || !h.before.ImageFit || h.after.Zoom != 2.5 || h.after.ImageFit || h.page.State.Zoom() != 2.5 {
		t.Fatal(h.before, h.after)
	}
	c.Run(t, "image.zoom", `{"direction":"fit"}`)
	if !h.page.State.Fit() {
		t.Fatal("not fit")
	}
	c.Run(t, "image.zoom", `{"direction":"out"}`)
	if h.page.State.Zoom() != 1.6 {
		t.Fatal(h.page.State.Zoom())
	}
	c.Run(t, "image.zoom", `{"direction":"reset"}`)
	c.Run(t, "image.zoom", `{"direction":"set","value":"4"}`)
	n := h.sent
	c.Run(t, "image.zoom", `{"direction":"in"}`)
	if h.sent != n || h.page.State.Zoom() != 4 {
		t.Fatal("clamped zoom published")
	}
	for _, value := range []string{"-1", "NaN", "Inf", "4.1", "bad"} {
		c.Refuses(t, "image.zoom", fmt.Sprintf(`{"direction":"set","value":"%s"}`, value), "0.25")
	}
	c.Refuses(t, "image.zoom", `{"direction":"in","value":"1"}`, "仅设置")
	h.page = Page{State: markedState(), Markdown: true, Path: "readme.MD", Preview: 2}
	c.Run(t, "markdown.toc", `{"visible":true,"query":"关键"}`)
	if !h.after.Visible || h.after.Bytes != 6 || h.page.State.Outline().Filter() != "关键" {
		t.Fatal(h.after)
	}
	c.Refuses(t, "markdown.toc", `{"visible":true,"target":"42"}`, "关闭")
	c.Refuses(t, "markdown.toc", `{"target":"0"}`, "标题已变化")
	c.Refuses(t, "markdown.toc", `{}`, "请指定")
	c.Run(t, "markdown.toc", `{"target":"42"}`)
	if h.page.State.Outline().Target() != 42 || h.page.State.Outline().Open() {
		t.Fatal(h.page.State.Outline())
	}
	c.Refuses(t, "markdown.diagram", `{"target":"2","mode":"source","revision":"old"}`, "已变化")
	c.Run(t, "markdown.diagram", `{"target":"2","mode":"source","revision":"hash"}`)
	if h.before.Value != "graph" || h.after.Value != "source" || h.page.State.Diagram(2, "hash") != "source" {
		t.Fatal(h.after)
	}
	c.Run(t, "markdown.diagram", `{"target":"2","mode":"graph"}`)
	if len(h.page.State.Diagrams()) != 0 {
		t.Fatal(h.page.State.Diagrams())
	}
	for i := range 128 {
		h.page.State = h.page.State.WithDiagram(fmt.Sprint(i), "source")
	}
	c.Refuses(t, "markdown.diagram", `{"target":"2","mode":"source"}`, "128")
}
func TestExtendedLoadOnlyWhenReady(t *testing.T) {
	h := fileFixture()
	h.page = Page{State: New().WithNotice(nil, true, extendedLimit, 0), Window: true, Path: "a"}
	c := h.commands()
	h.capture = fmt.Errorf("removed while reading")
	c.Refuses(t, "file.load", `{}`, "removed while reading")
	if h.loaded != 0 {
		t.Fatal("unmounted body started a read")
	}
	h.capture = nil
	c.Run(t, "file.load", `{}`)
	if h.loaded != 32<<20 {
		t.Fatal(h.loaded)
	}
	original := h.page
	for i, change := range []func(){func() { h.page.Unavailable = "closed" }, func() { h.page.Path = "" }, func() { h.page.Window = false }, func() { h.page.PrimaryBusy = true }, func() { h.page.Restoring = true }, func() { h.page.Busy = true }, func() { h.page.State = New() }, func() { h.page.State = h.page.State.WithNotice(nil, true, extendedLimit+1, 0) }} {
		h.page = original
		change()
		if _, err := c.Prepare("file.load", `{}`); err == nil {
			t.Error(i)
		}
	}
	h.page = original
	intent, err := c.Prepare("file.load", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	e := c.Start(t, "file.load", intent)
	h.file.Guard.PageIncarnation++
	if err := intent.Apply(h, e); err == nil {
		t.Error("replaced page")
	}
}
func textModel(t *testing.T) *filereading.Model {
	var lines, source []string
	for i := 1; i <= 50; i++ {
		text := fmt.Sprintf("line %d", i)
		if i == 10 || i == 40 {
			lines = append(lines, "-old "+text, "+new "+text)
			text = "new " + text
		} else {
			lines = append(lines, " "+text)
		}
		source = append(source, text)
	}
	patch := editor.FilePatch{OldName: "a", NewName: "a", Hunks: []editor.PatchHunk{{OldStart: 1, NewStart: 1, OldLines: 50, NewLines: 50, Lines: lines}}}
	document := filebodyview.NewDocument(filebodyview.DocumentValues{Source: strings.Join(source, "\n"), SourcePath: "a", HasPatch: true, FullPatch: true}, patch, []editor.PatchHunk{{OldStart: 10, OldLines: 1, NewStart: 10, NewLines: 1, Section: "first"}, {OldStart: 40, OldLines: 1, NewStart: 40, NewLines: 1, Section: "second"}})
	m, err := filereading.New(document, true)
	if err != nil {
		t.Fatal(err)
	}
	return m
}
func TestReadingPlansAndGuards(t *testing.T) {
	h := fileFixture()
	m := textModel(t)
	h.page = Page{State: New().WithModel(m), Path: "a", Revision: "r", DiffID: "first", DefaultContext: "3", Options: filereading.DiffOptions{Dynamic: true, ContextLines: 3}}
	c := h.commands()
	for _, side := range []int{0, 1} {
		status := ContentStatus{State: h.page.State, Path: "a", Preview: side}
		if !status.Ready() || status.Reason() != "" {
			t.Fatal(side)
		}
		status.Covered = true
		if status.Reason() != "请先关闭当前面板" || !status.Ready() {
			t.Fatal("panel changed content")
		}
		status.Pending = true
		if status.Ready() {
			t.Fatal("pending")
		}
	}
	c.Refuses(t, "diff.context", `{"context":"full","projectionToken":"old"}`, "已变化")
	v, err := c.Prepare("diff.context", `{"context":"full"}`)
	if err != nil {
		t.Fatal(err)
	}
	e := c.Start(t, "diff.context", v)
	h.page.DiffID = "replacement"
	if err := v.Apply(h, e); err == nil {
		t.Fatal("replaced diff")
	}
	c.Run(t, "diff.context", `{"context":"full"}`)
	if h.before.Value != "3" || h.after.Value != "full" || !h.page.State.Full() {
		t.Fatal(h.before, h.after)
	}
	c.Run(t, "file.view", `{"mode":"source"}`)
	if h.page.Preview != 1 {
		t.Fatal(h.page.Preview)
	}
	c.Refuses(t, "file.view", `{"mode":"preview"}`, "渲染预览")
	c.Run(t, "file.view", `{"mode":"diff"}`)
	if h.page.Preview != 0 {
		t.Fatal(h.page.Preview)
	}
	h.reader = Reader{}
	c.Refuses(t, "reader.control", `{"scope":"page","target":"source","mode":"find.open"}`, "缺少必要正文")
	h.reader = Reader{File: m, Address: ReaderRequest{Scope: "page", Target: "source"}, Identity: "one", Guard: h.file.Guard}
	c.Run(t, "content.find", `{"target":"source","query":"line"}`)
	if !h.installed || !h.edit.Pose.Code.FindOpen || h.edit.Pose.Code.Find != "line" {
		t.Fatal(h.edit)
	}
	v, err = c.Prepare("content.goto", `{"line":"3","target":"source"}`)
	if err != nil {
		t.Fatal(err)
	}
	e = c.Start(t, "content.goto", v)
	h.reader.File = m.Clone()
	if err := v.Apply(h, e); err == nil {
		t.Fatal("replaced document")
	}
	h.reader = Reader{Address: ReaderRequest{Scope: "diagnostic", Target: "source"}, Identity: "diag", Text: readingcontrol.NewText("hi here\nhi")}
	v, err = c.Prepare("diagnostics.find", `{"query":"hi"}`)
	if err != nil {
		t.Fatal(err)
	}
	e = c.Start(t, "diagnostics.find", v)
	h.reader.Reading.Find = "edited"
	if err := v.Apply(h, e); err == nil {
		t.Fatal("edited text")
	}
	c.Run(t, "diagnostics.find", `{"query":"hi"}`)
	if h.edit.Reading.Find != "hi" || !h.edit.Reading.FindOpen {
		t.Fatal(h.edit)
	}
}

func TestPlansRevalidateTheDisplayedDocument(t *testing.T) {
	h := fileFixture()
	c := h.commands()
	h.page = Page{State: New().WithContent(&filecontent.Content{ImageData: "image"}, 0), Path: "before.png", Revision: "original", Preview: 2}
	h.capture = fmt.Errorf("stale mount")
	c.Refuses(t, "image.zoom", `{"direction":"in"}`, "stale mount")
	h.capture = nil
	initial := h.page
	for name, change := range map[string]func(){
		"guard":    func() { h.file.Guard.SourceEpoch++ },
		"path":     func() { h.page.Path = "after.png" },
		"revision": func() { h.page.Revision = "replacement" },
		"preview":  func() { h.page.Preview = 1 },
		"loading":  func() { h.page.Busy = true },
		"restore":  func() { h.page.Restoring = true },
	} {
		t.Run(name, func(t *testing.T) {
			h.page = initial
			v, err := c.Prepare("image.zoom", `{"direction":"in"}`)
			if err != nil {
				t.Fatal(err)
			}
			e := c.Start(t, "image.zoom", v)
			change()
			if err := v.Apply(h, e); err == nil || h.sent != 0 {
				t.Error(name, err)
			}
		})
	}
	h.page = Page{State: markedState(), Markdown: true, Path: "doc.md", Preview: 2}
	c.Refuses(t, "markdown.diagram", `{"target":"7","mode":"source"}`, "已变化")
	c.Refuses(t, "markdown.diagram", `{"target":"2","mode":"other"}`, "未知")
	c.Refuses(t, "markdown.toc", `{"target":"42","visible":true}`, "关闭")
	c.Run(t, "markdown.toc", `{"target":"42","visible":false}`)
	h.page.Busy = true
	c.Refuses(t, "markdown.toc", `{"query":"a"}`, "预览")
	h.page = Page{}
	for _, mode := range []string{"source", "diff", "preview"} {
		c.Refuses(t, "file.view", fmt.Sprintf(`{"mode":"%s"}`, mode), "没有可用")
	}
}

func TestReaderDeliveryAndScopes(t *testing.T) {
	for scope, allow := range map[string]bool{"definition": true, "command-output": true, "page": true, "diagnostic": false} {
		for _, side := range []string{"source", "old", "new"} {
			v := ReaderRequest{Scope: scope, Target: side}
			if v.Control().AllowFolds != (allow && (scope != "page" || side == "source")) {
				t.Error(scope, side)
			}
		}
	}
	for _, tc := range []struct {
		mode, focus  string
		reveal, text bool
	}{
		{"find.selection", "find", true, false}, {"find", "find", true, false}, {"find.open", "find", false, false}, {"find.move", "", true, false}, {"find.edit", "", true, false},
		{"find.close", "", false, true}, {"find.all", "", true, true}, {"goto.apply", "", true, true}, {"goto.close", "", false, true}, {"goto", "goto", false, false},
	} {
		r := ReaderRequest{Mode: tc.mode}
		v := r.delivery(false)
		if v.Focus != tc.focus || v.Reveal != tc.reveal || v.FocusText != tc.text {
			t.Error(tc, v)
		}
		if failed := r.delivery(true); failed.Reveal || failed.FocusText {
			t.Error("delivered after failure", tc)
		}
	}
	empty := ""
	for _, r := range []ReaderRequest{{Mode: "goto", Line: &empty}, {Mode: "find", Query: &empty}, {Mode: "find.open", WholeWord: cmdexec.Bool(false)}, {Mode: "find", Regexp: cmdexec.Bool(true)}, {Mode: "find", InSelection: cmdexec.Bool(false)}, {Mode: "find", CaseSensitive: cmdexec.Bool(false)}} {
		if r.delivery(false).Focus != "" {
			t.Fatal("focus on edit", r)
		}
	}
	if (ReaderRequest{Line: &empty}).Control().HasLine == false || (ReaderRequest{}).Control().HasLine {
		t.Fatal("explicit empty line")
	}
}

func TestDiffRegionsAndNavigationRetainTheirSource(t *testing.T) {
	h := fileFixture()
	h.page = Page{State: New().WithModel(textModel(t)), Path: "a", Revision: "r", DiffID: "diff", DefaultContext: "3", Options: filereading.DiffOptions{Dynamic: true, ContextLines: 3, ExpansionLines: 20}}
	c := h.commands()
	var rule feature.Rule[Host]
	for _, v := range Feature().Rules {
		if v.ID == AvailableDiff {
			rule = v
		}
	}
	if rule.Unavailable(h, feature.Question{}) != "" {
		t.Fatal("hidden diff")
	}
	pose := h.page.State.Reading()
	report := h.page.State.DiffReport(pose, h.page.Options, h.page.DiffToken(), "3", nil)
	if report == nil || len(report.Regions) == 0 {
		t.Fatal("no foldable regions", report)
	}
	region := report.Regions[0]
	x, err := h.page.Expansion(ExpandRequest{Direction: "down", Region: fmt.Sprint(region.Start), Edge: "above", ProjectionToken: h.page.DiffToken()})
	if err != nil || len(x.update.State.Reading().Diff.Revealed) == 0 || x.update.Region != region.Start || x.update.Edge != "above" || x.update.Direction != "down" || !x.update.Configure {
		t.Fatal(x, err)
	}
	if len(h.page.State.Reading().Diff.Revealed) != 0 {
		t.Fatal("changed old document")
	}
	if _, err := h.page.Expansion(ExpandRequest{Direction: "up", Region: "999999"}); err == nil {
		t.Fatal("unknown region")
	}
	if _, err := h.page.ContextChange(ContextRequest{Context: "invalid"}); err == nil {
		t.Fatal("unknown context")
	}
	if plan, err := h.page.Hunk(HunkRequest{Direction: "next"}); err != nil || !plan.update.Reveal || plan.after.Target != plan.before.Target+1 {
		t.Fatal(plan, err)
	}
	if plan, err := h.page.Hunk(HunkRequest{Direction: "previous"}); err != nil || !plan.update.Reveal || plan.after.Target != max(0, plan.before.Target-1) {
		t.Fatal(plan, err)
	}
	base := h.page
	for _, mutate := range []func(){func() { h.page.Busy = true }, func() { h.page.Preview = 1 }, func() { h.page.State = New() }} {
		h.page = base
		v, err := c.Prepare("diff.context", `{"context":"full"}`)
		if err != nil {
			t.Fatal(err)
		}
		e := c.Start(t, "diff.context", v)
		mutate()
		if rule.Unavailable(h, feature.Question{}) == "" {
			t.Fatal("accepted unavailable")
		}
		if _, err := h.page.Hunk(HunkRequest{Direction: "next"}); err == nil {
			t.Fatal("accepted unavailable hunk")
		}
		if err := v.Apply(h, e); err == nil {
			t.Fatal("applied after replacement")
		}
		c.Refuses(t, "diff.context", `{"context":"full"}`, "等待读取完成")
	}
}

func TestPageContextChangesOnlyExpansionAndPreservesOwnedPose(t *testing.T) {
	if New().WithPageContext("full").pose != nil {
		t.Fatal("unloaded pose")
	}
	s := New().WithModel(textModel(t))
	pose := s.Reading()
	pose.Diff.OldActive = true
	pose.Diff.ExpandUnchanged = false
	s = s.WithReading(pose)
	if s.WithPageContext("3").pose != s.pose {
		t.Fatal("replaced equal reading")
	}
	next := s.WithPageContext("full")
	if next.pose == s.pose || !next.pose.Diff.ExpandUnchanged || !next.pose.Diff.OldActive || s.pose.Diff.ExpandUnchanged {
		t.Error("expansion or cursor changed")
	}
	if next.WithContext("3", false).WithPageContext("full").pose.Diff.ExpandUnchanged || !s.WithFull(true).WithPageContext("3").pose.Diff.ExpandUnchanged {
		t.Error("page precedence")
	}
}
