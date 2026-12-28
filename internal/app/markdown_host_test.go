package app

import (
	"math"
	"strconv"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/markdownui"
	"xggit/internal/previewresource"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func installMarkdownViewFixture(p *page) {
	p.markdownInstance = historyCommandIdentity.Add(1)
	p.md = markdownui.New(strconv.FormatUint(p.markdownInstance, 10), previewresource.Client{}, &markdownui.DiagramBudget{})
}
func diagramSourceForTest(source string, index int) string {
	d := parser.New(parser.Default)
	d.Set(source)
	return d.Lines(index)
}

func TestMarkdownHostRejectsReplacedBodyAndRestoreReports(t *testing.T) {
	a, p, wait := readingFixture(t)
	frame := a.markdownProjection(p)
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	count := a.commands.Len()
	before := p.fileBody.Outline().Filter()
	report := markdownui.Report{Actions: []markdownui.Action{{Kind: markdownui.OutlineFilter, Value: "stale"}}, HasReading: true, Y: 99}
	if err := a.consumeMarkdownReport(p, frame, report); err == nil || p.fileBody.Outline().Filter() != before || a.commands.Len() != count || p.fileBody.Outline().Y() == 99 {
		t.Fatal("old body report changed replacement", err)
	}
	frame = a.markdownProjection(p)
	p.fileBody = p.fileBody.RestoredPanel(p.fileBody.Outline().Open(), p.fileBody.Outline().Filter(), p.fileBody.Outline().X(), p.fileBody.Outline().Y(), p.fileBody.Diagrams())
	if err := a.consumeMarkdownReport(p, frame, report); err == nil || a.commands.Len() != count {
		t.Fatal("old reading report overwrote snapshot installation", err)
	}
	frame = a.markdownProjection(p)
	if err := a.consumeMarkdownReport(p, frame, markdownui.Report{HasReading: true, Y: float32(math.NaN())}); err == nil {
		t.Fatal("invalid scroll report accepted")
	}
	if err := a.consumeMarkdownReport(p, frame, markdownui.Report{Actions: []markdownui.Action{{Kind: 255}}}); err == nil {
		t.Fatal("unknown event silently accepted")
	}
}
func TestMarkdownCodeCopyUsesActualCommandAndFrozenBlock(t *testing.T) {
	a, _, p := operationFixture(t)
	p.installPageState(p.WithPath("README.md").WithRevision(p.CommitID()))
	p.fileBody = p.fileBody.WithRaw([]byte("# Code\n\n```go\nfmt.Println(1)\n```\n"))
	p.fileBody = p.fileBody.WithOutline(parsedMarkdownTOC(p.fileBody.Text()))
	p.installPageState(p.WithPreview(2))
	installMarkdownViewFixture(p)
	tt := ui.NewTester(func(c *ui.Context) { a.markdownPreview(c, p) }, 600, 400)
	if err := tt.Click("复制代码"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != "fmt.Println(1)\n" {
		t.Fatal("wrong code", tt.Clipboard())
	}
	records := a.operationStore().Snapshot()
	r, ok := a.UICommandResult(records[len(records)-1].Command.RequestID)
	if !ok || r.CommandID != "clipboard.copy" || r.Status != "completed" || feature.ClipboardFact.In(*r.Target).Kind != "markdown-code" || r.Target.Path != p.CurrentPath() || len(r.Receipts) != 1 {
		t.Fatal("copy bypassed actual receipt", r)
	}
	if !tt.HasText("已复制") {
		t.Fatal("actual success not acknowledged to component")
	}
	block := p.fileBody.Outline().Blocks()[0]
	before := tt.Clipboard()
	p.fileBody = p.fileBody.WithRaw([]byte(strings.ReplaceAll(p.fileBody.Text(), "Println(1)", "Println(2)")))
	r = a.ExecuteUICommand(a.pageExportRequest("clipboard.copy", copyExample{Kind: "markdown-code", Target: strconv.Itoa(block.Index), Revision: block.Key}))
	if r.Status != "rejected" || tt.Clipboard() != before {
		t.Fatal("changed body copied using old digest", r)
	}
}
func TestMarkdownReadingRestoreInstallsWithoutSemanticEvents(t *testing.T) {
	a, _, p := operationFixture(t)
	p.installPageState(p.WithPath("README.md").WithRevision(p.CommitID()))
	p.fileBody = p.fileBody.WithRaw([]byte("# Header\n\n" + strings.Repeat("paragraph\n\n", 150) + "```mermaid\ngraph LR\n A --> B\n```\n"))
	setBodySourceFixture(p, textCode(p.CurrentPath(), p.fileBody.Raw()))
	p.fileBody = p.fileBody.WithOutline(parsedMarkdownTOC(p.fileBody.Text()))
	p.installPageState(p.WithPreview(2))
	installMarkdownViewFixture(p)
	d := p.fileBody.Outline().Diagrams()[0]
	p.fileBody = p.fileBody.WithDiagrams(map[string]string{diagramModeKey(d.Index, d.Key): "source"})
	p.fileBody = p.fileBody.WithPanel(true, "saved filter", p.fileBody.Outline().Target()).Scrolled(p.fileBody.Outline().X(), 450, false)
	saved := capturePage(p)
	count := a.commands.Len()
	p.fileBody = p.fileBody.WithOutline(parsedMarkdownTOC(p.fileBody.Text()))
	p.fileBody = p.fileBody.WithDiagrams(nil)
	installMarkdownViewFixture(p)
	copy := saved
	p.detail.PendingDetail = p.detail.KeepReading(&copy)
	restoreReadingPreview(p)
	if p.fileBody.Outline().Target() != -1 || p.fileBody.Outline().Filter() != "saved filter" || !p.fileBody.Outline().Open() || diagramMode(p, d.Index, d.Key) != "source" || p.fileBody.Outline().Y() != 450 {
		t.Fatal("reading snapshot lost")
	}
	_ = ui.NewTester(func(c *ui.Context) { a.markdownPreview(c, p) }, 600, 400)
	if p.fileBody.Outline().Y() != 450 || a.commands.Len() != count {
		t.Fatal("restore replayed intent or lost reading")
	}
}

func TestPendingMarkdownDetailSnapshotIsReadOnlyWithoutGlobalError(t *testing.T) {
	a, p, _ := readingFixture(t)
	p.installPageState(p.WithPreview(2))
	rememberDetail(p)
	p.detail.PendingDetail = p.detail.ExpectSelection(true)
	display := displayedDetailPage(p)
	if display == p || !display.loadingSnapshot {
		t.Fatal("fixture is not pending detail")
	}
	count := a.commands.Len()
	before := p.fileBody.Outline().Scroll()
	_ = ui.NewTester(func(c *ui.Context) { a.markdownPreview(c, display) }, 600, 400)
	if a.error != "" || a.commands.Len() != count || p.fileBody.Outline().Scroll() != before {
		t.Fatal("old detail consumed business report", a.error)
	}
	if a.markdownProjection(display).Values().Source != p.fileBody.Text() || !a.markdownProjection(display).Values().ReadOnly {
		t.Fatal("old detail lost read-only body")
	}
}

func TestEmptyClosedMarkdownCodeCopyPreservesNativeClipboardBehavior(t *testing.T) {
	a, _, p := operationFixture(t)
	p.installPageState(p.WithPath("README.md").WithRevision(p.CommitID()))
	p.fileBody = p.fileBody.WithRaw([]byte("```go\n```\n"))
	p.fileBody = p.fileBody.WithOutline(parsedMarkdownTOC(p.fileBody.Text()))
	p.installPageState(p.WithPreview(2))
	installMarkdownViewFixture(p)
	tt := ui.NewTester(func(c *ui.Context) { a.markdownPreview(c, p) }, 600, 400)
	a.clipboard.services.WriteClipboard("sentinel")
	if err := tt.Click("复制代码"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != "" {
		t.Fatal("empty native copy was rejected")
	}
	records := a.operationStore().Snapshot()
	r, _ := a.UICommandResult(records[len(records)-1].Command.RequestID)
	if r.Status != "completed" || feature.ClipboardFact.In(*r.Target) == nil || feature.ClipboardFact.In(*r.Target).Bytes != 0 || len(r.Receipts) != 1 {
		t.Fatal("empty copy lacked actual receipt", r)
	}
}
