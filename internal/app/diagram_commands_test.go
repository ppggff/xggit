package app

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"xggit/internal/cmdkernel"

	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/feature"

	"github.com/egoist/mygo/ui"
)

func TestDiagramClipboardNestedRenderIndicesAndCommandButton(t *testing.T) {
	for name, source := range map[string]string{
		"root":       "# Header\n\n```mermaid\ngraph LR\n A --> B\n```\n",
		"blockquote": "> ```mermaid\n> graph LR\n>  A --> B\n> ```\n",
		"list":       "- item\n\n  ```mermaid\n  graph LR\n   A --> B\n  ```\n",
	} {
		t.Run(name, func(t *testing.T) {
			a, p, _ := clipboardFixture(t)
			p.installPageState(p.WithPath("README.md"))
			p.fileBody = p.fileBody.WithRaw([]byte(source))
			p.installPageState(p.WithRevision(p.CommitID()))
			p.fileBody = p.fileBody.WithOutline(parsedMarkdownTOC(source))
			p.installPageState(p.WithPreview(2))
			if len(p.fileBody.Outline().Diagrams()) != 1 {
				t.Fatal("nested Mermaid absent", p.fileBody.Outline().Diagrams())
			}
			block := p.fileBody.Outline().Diagrams()[0]
			want := "graph LR\n A --> B\n"
			// Nested blocks may retain parser-specific indentation. The domain
			// clipboard read determines the actual finite block, not a UI label.
			want = diagramSourceForTest(source, block.Index)
			installMarkdownViewFixture(p)
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(colors.Theme("gitweb")); a.markdownPreview(c, p) }, 600, 400)
			if err := tt.Click("复制图表源码"); err != nil {
				t.Fatal(err)
			}
			if tt.Clipboard() != want {
				t.Fatal("wrong diagram copied")
			}
			mode := a.invokeReadingPresentation(p, "markdown.diagram", "test", focusExample{Target: strconv.Itoa(block.Index), Revision: block.Key, Mode: "source"})
			if mode.Status != "completed" {
				t.Fatal(mode)
			}
			settleKeyboard(tt)
			if _, found := tt.Find("Copy code"); found {
				t.Fatal("source mode mounted an uncommanded duplicate copy button")
			}
			if err := tt.Click("复制图表源码"); err != nil {
				t.Fatal(err)
			}
			if tt.Clipboard() != want {
				t.Fatal("source mode command copied different code")
			}
			mode = a.invokeReadingPresentation(p, "markdown.diagram", "test", focusExample{Target: strconv.Itoa(block.Index), Revision: block.Key, Mode: "graph"})
			if mode.Status != "completed" {
				t.Fatal(mode)
			}
			settleKeyboard(tt)
			if _, found := tt.Find("Copy code"); found {
				t.Fatal("render failure mounted an uncommanded duplicate copy button")
			}
			if err := tt.Click("复制图表源码"); err != nil {
				t.Fatal(err)
			}
			records := a.operationStore().Snapshot()
			if records[len(records)-1].Command.ID != "clipboard.copy" {
				t.Fatal("button bypassed command")
			}
			r, _ := a.UICommandResult(records[len(records)-1].Command.RequestID)
			if r.Target.Path != p.CurrentPath() || r.Target.Revision != p.SourceRevision() || feature.ClipboardFact.In(*r.Target).Kind != "diagram" {
				t.Fatal("source identity", r)
			}
			state := markdownUIState(p)
			if state.DiagramCount != 1 || len(state.Diagrams) != 1 || state.Diagrams[0].Key != cmdkernel.Key(want) {
				t.Fatal("undiscoverable block", state)
			}
			state.Diagrams[0].Index = 123
			if markdownUIState(p).Diagrams[0].Index != block.Index {
				t.Fatal("query aliases cache")
			}
			a.selectPanelCommand("clipboard.copy")
			a.commandPanel.State = a.commandPanel.WithField("kind", "diagram")
			if got := a.commandSuggestions("clipboard.copy", "target").IDs; !reflect.DeepEqual(got, []string{strconv.Itoa(block.Index)}) {
				t.Fatal("diagram candidates", got)
			}
			snapshot := a.snapshotCommandPanel()
			b := &App{}
			b.restoreCommandPanel(snapshot)
			if b.commandPanel.Value("kind") != "diagram" || b.commands.Count() != 0 {
				t.Fatal("diagram draft replayed")
			}
			before := tt.Clipboard()
			p.fileBody = p.fileBody.WithRaw([]byte(strings.ReplaceAll(source, "A --> B", "A --> C")))
			r = a.ExecuteUICommand(a.pageCommandRequest("clipboard.copy", string(cmdexec.EncodeArgs(markdownInput{Kind: "diagram", Target: strconv.Itoa(block.Index), Revision: block.Key}))))
			if r.Status != "rejected" || tt.Clipboard() != before {
				t.Fatal("stale diagram copied", r)
			}
		})
	}
}
func TestDiagramSummaryBoundAndTransientOwnerNotSaved(t *testing.T) {
	source := strings.Repeat("```mermaid\ngraph LR\n A --> B\n```\n\n", 140)
	toc := parsedMarkdownTOC(source)
	p := &page{}
	p.fileBody = p.fileBody.WithOutline(toc)
	state := markdownUIState(p)
	if state.DiagramCount != 140 || state.DiagramsOmitted != 12 || len(state.Diagrams) != 128 {
		t.Fatal("unbounded summaries", state)
	}
	raw, err := json.Marshal(captureReading(p))
	if err != nil || strings.Contains(string(raw), "diagrams") || strings.Contains(string(raw), "page") {
		t.Fatal("runtime owner/diagram cache persisted", err)
	}
}
