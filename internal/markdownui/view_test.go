package markdownui

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
	"xggit/internal/markdownview"
	"xggit/internal/previewresource"
)

func diagramFixture(source string) markdownview.Snapshot {
	d := parser.New(parser.Default)
	d.Set(source)
	var diagrams []markdownview.CodeBlock
	for i := 1; i < d.Len(); i++ {
		if d.Block(i).Kind == parser.CodeBlock {
			diagrams = append(diagrams, markdownview.CodeBlock{Index: i, Key: "fixed-domain-key", Mode: "graph", Open: d.Block(i).Open})
		}
	}
	return markdownview.New(markdownview.Values{Owner: markdownview.Owner{Body: "body"}, Source: source, Target: -1, Labels: markdownview.Labels{Graph: "图形", Source: "源码", Copy: "复制图表源码", Failed: "图表无法渲染，已显示源码", Loading: "正在绘制图表…", Image: "Mermaid 图表"}}, nil, diagrams)
}
func TestMermaidNativeUIOnlyReturnsFiniteSemanticActions(t *testing.T) {
	for _, failed := range []bool{false, true} {
		source := "```mermaid\ngraph LR\n A --> B\n```\n"
		frame := diagramFixture(source)
		v := frame.Values()
		v.Labels.Details, v.Labels.HideDetails, v.Labels.Copied = "详情", "收起详情", "已复制"
		block, _ := frame.CodeBlock(1)
		frame = markdownview.New(v, nil, []markdownview.CodeBlock{block})
		r := New("body", previewresource.Client{}, &DiagramBudget{})
		d := parser.New(parser.Default)
		d.Set(source)
		code := d.Lines(1)
		state := &diagramPreview{done: true, bitmap: ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 20, 10)))}
		if failed {
			state.bitmap = nil
			state.failure = "fixture error"
		}
		r.states[diagramKey{code, false}] = state
		var actions []Action
		tt := ui.NewTester(func(c *ui.Context) {
			th := *c.Theme()
			th.Dark = false
			c.SetTheme(&th)
			report := r.Document(c, frame, Style{})
			actions = append(actions, report.Actions...)
		}, 600, 400)
		if failed && !tt.HasText("图表无法渲染，已显示源码") {
			t.Fatal("failure did not fall back to source")
		}
		if _, ok := tt.Find("Copy code"); ok {
			t.Fatal("uncommanded duplicate source copy button")
		}
		if err := tt.Click("复制图表源码"); err != nil {
			t.Fatal(err)
		}
		if tt.Clipboard() != "" {
			t.Fatal("UI copied without a semantic command")
		}
		if len(actions) != 1 || actions[0].Kind != CopyDiagram || actions[0].Index != 1 || actions[0].Key != "fixed-domain-key" {
			t.Fatal("copy lost frozen block", actions)
		}
		r.CopyCompleted(1, block.Key)
		tt.Frame()
		if !tt.HasText("已复制") {
			t.Fatal("missing copy feedback", tt.Texts())
		}
		if failed {
			if tt.HasText("图形") {
				t.Fatal("graph appears selected in fallback")
			}
			if err := tt.Click("详情"); err != nil || !tt.HasText("fixture error") {
				t.Fatal(err, tt.Texts())
			}
			if len(actions) != 1 {
				t.Fatal("detail toggle changed document", actions)
			}
		}
		if err := tt.Click("源码"); err != nil {
			t.Fatal(err)
		}
		if len(actions) != 2 || actions[1].Kind != DiagramMode || actions[1].Value != "source" {
			t.Fatal("mode did not produce intent", actions)
		}
		if got, _ := frame.CodeBlock(1); got.Mode != "graph" {
			t.Fatal("UI changed the projection")
		}
	}
}
func TestForeignBodyCannotRenderOrConsumeReading(t *testing.T) {
	r := New("body", previewresource.Client{}, &DiagramBudget{})
	v := diagramFixture("# Wrong").Values()
	v.Owner.Body = "replacement"
	frame := markdownview.New(v, nil, nil)
	tt := ui.NewTester(func(c *ui.Context) {
		report := r.Document(c, frame, Style{})
		if report.HasReading || len(report.Actions) > 0 {
			t.Fatal("foreign body produced events")
		}
	}, 600, 400)
	if tt.HasText("Wrong") || r.mounted {
		t.Fatal("foreign body rendered")
	}
}

func TestOpenMermaidFenceUsesSourceWithoutResourceOrSemanticAction(t *testing.T) {
	ready, done := make(chan struct{}), make(chan struct{})
	close(ready)
	defer close(done)
	client, requests := previewresource.NewPipe(ready, done)
	r := New("body", client, &DiagramBudget{})
	frame := diagramFixture("```mermaid\ngraph LR\n A --> B\n")
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) {
		report := r.Document(c, frame, Style{})
		actions = append(actions, report.Actions...)
	}, 600, 400)
	if len(requests) != 0 || len(r.states) != 0 || len(actions) != 0 {
		t.Fatal("open fence started derived read")
	}
	if _, ok := tt.Find("图形"); ok {
		t.Fatal("open fence has mode command")
	}
}

func TestNativeReadingSnapshotIncludesPostLayoutClamp(t *testing.T) {
	frame := diagramFixture("# Header\n\n" + strings.Repeat("paragraph\n\n", 60))
	v := frame.Values()
	v.Reading = markdownview.Reading{Y: 100000, Version: 3}
	frame = markdownview.New(v, nil, nil)
	r := New("body", previewresource.Client{}, &DiagramBudget{})
	var first Report
	_ = ui.NewTester(func(c *ui.Context) {
		report := r.Document(c, frame, Style{})
		if !first.HasReading {
			first = report
		}
	}, 600, 400)
	body, reading, ok := r.SnapshotReading()
	if !ok || body != "body" || reading.Version != 3 || reading.Y <= 0 || reading.Y >= 100000 || first.Y != 100000 {
		t.Fatal("native layout clamp not reflected by bounded snapshot", first.Y, reading, ok)
	}
}

func TestRestoredMermaidSourceDefersBitmapUntilGraphIsShown(t *testing.T) {
	frame := diagramFixture("```mermaid\ngraph LR\n A --> B\n```\n")
	block, _ := frame.CodeBlock(1)
	block.Mode = "source"
	frame = markdownview.New(frame.Values(), nil, []markdownview.CodeBlock{block})
	r := New("body", previewresource.Client{}, &DiagramBudget{})
	tt := ui.NewTester(func(c *ui.Context) { r.Document(c, frame, Style{}) }, 600, 400)
	if len(r.states) != 0 || tt.HasText("图表无法渲染，已显示源码") {
		t.Fatal("source mode started a derived render")
	}
	block.Mode = "graph"
	frame = markdownview.New(frame.Values(), nil, []markdownview.CodeBlock{block})
	tt.Frame()
	if len(r.states) != 1 || !tt.HasText("图表无法渲染，已显示源码") {
		t.Fatal("graph did not request its image and show fallback")
	}
}

func TestDiagramsScheduleOnlyNearViewportAndReleaseLateImages(t *testing.T) {
	ready, done := make(chan struct{}), make(chan struct{})
	close(ready)
	defer close(done)
	client, requests := previewresource.NewPipe(ready, done)
	r := New("body", client, &DiagramBudget{})
	var source strings.Builder
	for i := range 60 {
		fmt.Fprintf(&source, "```mermaid\ngraph LR\n A --> B%d\n```\n\n", i)
	}
	frame := diagramFixture(source.String())
	tt := ui.NewTester(func(c *ui.Context) { r.Document(c, frame, Style{}) }, 420, 300)
	take := func() previewresource.Request {
		select {
		case req := <-requests:
			return req
		case <-time.After(time.Second):
			t.Fatal("missing diagram request")
			return previewresource.Request{}
		}
	}
	first := take()
	if len(r.states) >= 60 {
		t.Fatal("offscreen blocks eagerly scheduled", len(r.states))
	}
	tt.Frame()
	if len(requests) != 0 {
		t.Fatal("started another request while the first was still decoding")
	}
	imageValue := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 220, 160)))
	first.Reply <- previewresource.Response{Bitmap: imageValue}
	waitForNext := time.Now().Add(time.Second)
	for len(requests) == 0 && time.Now().Before(waitForNext) {
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	second := take()
	if second.Source == first.Source {
		t.Fatal("duplicate decode")
	}
	second.Reply <- previewresource.Response{Bitmap: imageValue}
	deadline := time.Now().Add(time.Second)
	for {
		tt.Frame()
		installed := 0
		for _, s := range r.states {
			s.mu.Lock()
			if s.bitmap != nil && s.width == 220 {
				installed++
			}
			s.mu.Unlock()
		}
		if installed == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("images did not install")
		}
		time.Sleep(time.Millisecond)
	}
	tt.Scroll(120, 170, 0, 1300)
	tt.Frame()
	for _, req := range []previewresource.Request{first, second} {
		entry := r.states[diagramKey{req.Source, req.Dark}]
		entry.mu.Lock()
		released := entry.bitmap == nil && entry.width == 220 && entry.height == 160
		entry.mu.Unlock()
		if !released {
			t.Fatal("scrolled-off image or placeholder has wrong lifetime")
		}
	}
	r.ReleaseDiagrams()
	for len(requests) > 0 {
		req := take()
		req.Reply <- previewresource.Response{Bitmap: imageValue}
	}
	for _, s := range r.states {
		s.mu.Lock()
		if s.bitmap != nil {
			t.Fatal("unmounted document retained decoded pixels")
		}
		s.mu.Unlock()
	}
}

func TestLateDiagramCannotRepopulateReleasedTab(t *testing.T) {
	ready, done := make(chan struct{}), make(chan struct{})
	close(ready)
	defer close(done)
	client, requests := previewresource.NewPipe(ready, done)
	r := New("body", client, &DiagramBudget{})
	frame := diagramFixture("```mermaid\ngraph LR\n A --> B\n```\n")
	tt := ui.NewTester(func(c *ui.Context) { r.Document(c, frame, Style{}) }, 420, 300)
	tt.Frame()
	var req previewresource.Request
	select {
	case req = <-requests:
	case <-time.After(time.Second):
		t.Fatal("reader did not start")
	}
	r.ReleaseDiagrams()
	req.Reply <- previewresource.Response{Bitmap: ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 20, 10)))}
	state := r.states[diagramKey{req.Source, req.Dark}]
	end := time.Now().Add(time.Second)
	for {
		state.mu.Lock()
		done, got := state.done, state.bitmap
		state.mu.Unlock()
		if got != nil {
			t.Fatal("late result retained by hidden tab")
		}
		if done {
			break
		}
		if time.Now().After(end) {
			t.Fatal("request did not finish")
		}
		time.Sleep(time.Millisecond)
	}
	tt.Frame()
	select {
	case <-requests:
	case <-time.After(time.Second):
		t.Fatal("returning tab did not request a fresh result")
	}
}

func TestDiagramBudgetReservesForDecodeAndRetriesAfterEviction(t *testing.T) {
	ready, done := make(chan struct{}), make(chan struct{})
	close(ready)
	defer close(done)
	client, requests := previewresource.NewPipe(ready, done)
	r := New("body", client, &DiagramBudget{})
	r.diagramFrame = 1
	// The scheduler accounts for each document entry. Reusing the fixture
	// pixels here exercises the 128 MiB threshold without allocating it.
	bitmap := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 512, 512)))
	keys := make([]diagramKey, 0, 65)
	for i := 0; i < 65; i++ {
		key := diagramKey{source: fmt.Sprint(i)}
		keys = append(keys, key)
		r.states[key] = &diagramPreview{bitmap: bitmap, done: true, visible: r.diagramFrame}
		r.budget.entries = append(r.budget.entries, r.states[key])
	}
	next := diagramKey{source: "next"}
	r.states[next] = &diagramPreview{visible: r.diagramFrame}
	r.queue = []diagramKey{next}
	tt := ui.NewTester(func(c *ui.Context) { r.scheduleDiagrams(c) }, 320, 200)
	if !r.states[next].limited || r.states[next].pending {
		t.Fatal("started decode without a full reservation")
	}
	r.states[keys[0]].visible = 0
	tt.Frame()
	select {
	case req := <-requests:
		if req.Source != "next" || r.states[next].limited {
			t.Fatal("eviction did not admit the waiting diagram")
		}
		req.Reply <- previewresource.Response{Bitmap: bitmap}
	case <-time.After(time.Second):
		t.Fatal("decode starved after space became available")
	}
}

func TestCodeWrapReflowsOnlyFencedCodeOnSameMount(t *testing.T) {
	r := New("body", previewresource.Client{}, &DiagramBudget{})
	frame := diagramFixture("```text\n" + strings.Repeat("abc_xyz_字", 16) + "\n```\n\nAfterCode")
	v := frame.Values()
	tt := ui.NewTester(func(c *ui.Context) {
		r.Document(c, markdownview.New(v, nil, nil), Style{})
	}, 300, 400)
	y := func() float32 {
		t.Helper()
		tt.Frame()
		rect, ok := tt.Find("AfterCode")
		if !ok {
			t.Fatal("missing paragraph after fence")
		}
		return rect.Y
	}
	before := y()
	v.WrapCode = true
	if after := y(); after <= before+10 {
		t.Fatal("code fence did not grow", before, after)
	}
	v.WrapCode = false
	if after := y(); after != before {
		t.Fatal("code fence did not shrink", before, after)
	}
}

func TestSwitchingDocumentsSharesMermaidReservations(t *testing.T) {
	ready, done := make(chan struct{}), make(chan struct{})
	close(ready)
	defer close(done)
	client, requests := previewresource.NewPipe(ready, done)
	budget := &DiagramBudget{}
	request := func() previewresource.Request {
		t.Helper()
		select {
		case req := <-requests:
			return req
		case <-time.After(time.Second):
			t.Fatal("missing diagram request")
			return previewresource.Request{}
		}
	}
	active := New("body", client, budget)
	makeFrame := func(label string) markdownview.Snapshot {
		return diagramFixture("```mermaid\nflowchart LR\n A-->" + label + "1\n```\n\n```mermaid\nflowchart LR\n A-->" + label + "2\n```\n")
	}
	frame := makeFrame("A")
	tt := ui.NewTester(func(c *ui.Context) { active.Document(c, frame, Style{}) }, 500, 800)
	oldRequest := request()
	for _, tab := range []string{"B", "C", "D"} {
		active.ReleaseDiagrams()
		active = New("body", client, budget)
		frame = makeFrame(tab)
		tt.Frame()
		if pending, bytes := budget.usage(); pending != 1 || bytes != diagramMaxBytes {
			t.Fatal("lost retiring tab reservations", pending, bytes)
		}
	}
	bitmap := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 10, 10)))
	select {
	case <-oldRequest.Hidden:
	default:
		t.Fatal("hidden work was not canceled")
	}
	oldRequest.Reply <- previewresource.Response{Bitmap: bitmap}
	end := time.Now().Add(time.Second)
	for pending, _ := budget.usage(); pending != 0; pending, _ = budget.usage() {
		if time.Now().After(end) {
			t.Fatal("retired diagrams still charged")
		}
		time.Sleep(time.Millisecond)
	}
	tt.Frame()
	{
		r := request()
		if !strings.Contains(r.Source, "D") {
			t.Fatal("dispatched hidden diagram")
		}
		r.Reply <- previewresource.Response{Bitmap: bitmap}
	}
}
