package app

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"xggit/internal/gitread"
)

func TestUIStateDetachedContainersAndProbe(t *testing.T) {
	a, _, p := operationFixture(t)
	p.query = gitread.Query{Tips: []string{"tip"}, Exact: []string{"exact"}, Filters: []gitread.HistoryFilter{{Path: "src"}}}
	p.historyFilters = []gitread.HistoryFilter{{Path: "draft"}}
	a.commands.panel.values = map[string]string{"query": "draft"}
	a.sshProbeInfo = &gitread.Capabilities{GitVersion: "version"}
	a.git.probe = &gitread.Executor{Path: "/git"}
	original := a.UIState()
	mutated := a.UIState()
	q := &mutated.Repositories[0].Pages[0]
	q.Applied.Tips[0] = "changed"
	q.Applied.Exact[0] = "changed"
	q.Applied.Filters[0].Path = "changed"
	q.Draft.Filters[0].Path = "changed"
	mutated.Drafts.CommandArguments["query"] = "changed"
	mutated.SSHProbe.Info.GitVersion = "changed"
	mutated.Git.Probe.Path = "changed"
	for i := range mutated.Commands {
		for j := range mutated.Commands[i].Parameters {
			enum := mutated.Commands[i].Parameters[j].Enum
			if len(enum) > 0 {
				enum[0] = "changed"
			}
		}
	}
	got := a.UIState()
	before, _ := json.Marshal(original)
	after, _ := json.Marshal(got)
	if string(before) != string(after) {
		t.Fatal("returned snapshot aliases live state or shared command metadata")
	}
}

func TestLargeUIStateRemainsCompleteAndDetectsTailChanges(t *testing.T) {
	a := stateScaleFixture("exact", 10000)
	p := a.sessions.At(0).pages.At(0)
	before := a.UIState()
	q := before.Repositories[0].Pages[0]
	if len(q.Selected) != 10000 || len(q.Applied.Exact) != 10000 {
		t.Fatal("silently limited semantic state")
	}
	p.query.Exact[9999] = "tail changed"
	if a.UIState().Token == before.Token {
		t.Fatal("unseen tail escaped stale-state check")
	}
	a.setCommandPanelResult(a.ExecuteUICommand(a.pageCommandRequest("ui.state", "{}")))
	panel := &a.commands.panel
	if !panel.outputLimited || panel.output.index.Len() > commandPreviewBytes || !json.Valid([]byte(panel.resultJSON)) {
		t.Fatal("preview/copy contract")
	}
	if !strings.Contains(panel.resultJSON, "tail changed") {
		t.Fatal("full copy lost tail")
	}
}

func TestCommandJSONPreviewPreservesStringsAndUTF8(t *testing.T) {
	for _, raw := range []string{`{"a":[1,2],"b":"逗号,括号{}和引号\"反斜线\\"}`, `{"a":[],"b":{},"c":true}`} {
		var before, after any
		if json.Unmarshal([]byte(raw), &before) != nil || json.Unmarshal(commandJSONPreview([]byte(raw)), &after) != nil {
			t.Fatal("invalid pretty preview")
		}
		a, _ := json.Marshal(before)
		b, _ := json.Marshal(after)
		if string(a) != string(b) {
			t.Fatal("preview changed tokens")
		}
	}
	data, _ := json.Marshal(map[string]string{"text": strings.Repeat("中文字", commandPreviewBytes)})
	preview := commandJSONPreview(data)
	if len(preview) > commandPreviewBytes || !utf8.Valid(preview) {
		t.Fatal("preview cuts Unicode or exceeds bound")
	}
}

func TestCommandPreviewNoticeAndRestoreAreDerived(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.commands.panel.open = true
	a.selectPanelCommand("layout.panel")
	a.commands.panel.values["visible"] = "false"
	a.setCommandPanelResult(UICommandResult{Data: strings.Repeat("字", commandPreviewBytes)})
	tt := ui.NewTester(func(c *ui.Context) { a.bindDiagnosticServices(c); a.commandPanelView(c) }, 1000, 800)
	notice := false
	for _, text := range tt.Texts() {
		if strings.Contains(text, "仅预览前") {
			notice = true
		}
	}
	if !notice {
		t.Fatal("preview limit hidden from user")
	}
	if err := tt.Click("复制命令结果"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != a.commands.panel.resultJSON || !json.Valid([]byte(tt.Clipboard())) {
		t.Fatal("copy used preview instead of complete JSON")
	}
	if err := tt.Click("显示完整结果"); err != nil {
		t.Fatal(err)
	}
	if !a.commands.panel.outputExpanded {
		t.Fatal("full output button missed shared command")
	}
	if err := tt.Click("收起结果"); err != nil {
		t.Fatal(err)
	}
	saved := a.snapshotCommandPanel()
	b, _, _ := operationFixture(t)
	b.restoreCommandPanel(saved)
	if b.prefs.SidebarHidden || b.commands.panel.values["visible"] != "false" || b.commands.panel.result.CommandID != "ui.state" || strings.Contains(b.commands.panel.resultJSON, strings.Repeat("字", 10)) {
		t.Fatal("restored action or stale preview")
	}
}

func TestCommandOutputExpansionSharesCommandAndPreservesResult(t *testing.T) {
	a := stateScaleFixture("exact", 10000)
	a.setCommandPanelResult(a.ExecuteUICommand(a.pageCommandRequest("ui.state", "{}")))
	p := &a.commands.panel
	complete := p.resultJSON
	a.executePanelRequest(commandRequest("commands.output", `{"expanded":true}`))
	if !p.outputExpanded || p.resultJSON != complete || p.output.index.Len() <= commandPreviewBytes {
		t.Fatal("expand command replaced or clipped result")
	}
	if !a.UIState().CommandOutput.Expanded {
		t.Fatal("missing output state")
	}
	a.executePanelRequest(commandRequest("commands.output", `{"expanded":false}`))
	if p.outputExpanded || p.output.index.Len() > commandPreviewBytes || p.resultJSON != complete {
		t.Fatal("collapse lost complete result")
	}
	a.setCommandPanelResult(UICommandResult{Status: "completed"})
	if p.outputLimited || p.outputExpanded {
		t.Fatal("new result reused old presentation state")
	}
}

func TestExpandedCommandOutputRestoresWithoutReplayingCommand(t *testing.T) {
	a := stateScaleFixture("exact", 10000)
	a.commands.panel.open = true
	a.selectPanelCommand("layout.panel")
	a.commands.panel.values["visible"] = "false"
	a.setCommandPanelResult(a.ExecuteUICommand(a.pageCommandRequest("ui.state", "{}")))
	if r := a.invokeCommand("commands.output", "test", uiCommandArgs{Expanded: uiBool(true)}); r.Status != "completed" {
		t.Fatal(r)
	}
	saved := a.snapshotCommandPanel()
	b := stateScaleFixture("exact", 10000)
	b.restoreCommandPanel(saved)
	if !b.commands.panel.outputExpanded || b.prefs.SidebarHidden || b.commands.panel.id != "layout.panel" || b.commands.panel.values["visible"] != "false" {
		t.Fatal("expanded reading lost or action replayed")
	}
}
