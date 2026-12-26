package app

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
	"xggit/internal/feature/palette"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func TestUIStateDetachedContainersAndProbe(t *testing.T) {
	a, _, p := operationFixture(t)
	p.timeline = p.timeline.WithQuery(gitread.Query{Tips: []string{"tip"}, Exact: []string{"exact"}, Filters: []gitread.HistoryFilter{{Path: "src"}}})
	a.commands.panel.State = a.commands.panel.WithForm(a.commands.panel.ID(), map[string]string{"query": "draft"})
	t.Cleanup(func() { a.sshTransport.Close() })
	useFakeSSH(t)
	_, wait := gitSettingQueue(t, a)
	for _, request := range []UICommandRequest{a.pageCommandRequest("repo.ssh.probe", `{"host":"host-a"}`), a.pageCommandRequest("git.probe", `{"executable":"git"}`)} {
		if done := wait(a.ExecuteUICommand(request).RequestID); done.Status != "completed" {
			t.Fatal(done.Status, done.Error)
		}
	}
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
	{
		nextQuery := p.timeline.Query()
		nextQuery.Exact[9999] = "tail changed"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	if a.UIState().Token == before.Token {
		t.Fatal("unseen tail escaped stale-state check")
	}
	a.setCommandPanelResult(a.ExecuteUICommand(a.pageCommandRequest("ui.state", "{}")))
	panel := &a.commands.panel
	if !panel.Limited() || panel.output.index.Len() > palette.PreviewBytes || !json.Valid([]byte(panel.JSON())) {
		t.Fatal("preview/copy contract")
	}
	if !strings.Contains(panel.JSON(), "tail changed") {
		t.Fatal("full copy lost tail")
	}
}

func TestCommandJSONPreviewPreservesStringsAndUTF8(t *testing.T) {
	for _, raw := range []string{`{"a":[1,2],"b":"逗号,括号{}和引号\"反斜线\\"}`, `{"a":[],"b":{},"c":true}`} {
		var before, after any
		if json.Unmarshal([]byte(raw), &before) != nil || json.Unmarshal(palette.Preview([]byte(raw)), &after) != nil {
			t.Fatal("invalid pretty preview")
		}
		a, _ := json.Marshal(before)
		b, _ := json.Marshal(after)
		if string(a) != string(b) {
			t.Fatal("preview changed tokens")
		}
	}
	data, _ := json.Marshal(map[string]string{"text": strings.Repeat("中文字", palette.PreviewBytes)})
	preview := palette.Preview(data)
	if len(preview) > palette.PreviewBytes || !utf8.Valid(preview) {
		t.Fatal("preview cuts Unicode or exceeds bound")
	}
}

func TestCommandPreviewNoticeAndRestoreAreDerived(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session())
	a.selectPanelCommand("layout.panel")
	a.commands.panel.State = a.commands.panel.WithField("visible", "false")
	a.setCommandPanelResult(cmdexec.Result{Data: strings.Repeat("字", palette.PreviewBytes)})
	tt := ui.NewTester(func(c *ui.Context) { a.bindClipboard(c); a.commandPanelView(c) }, 1000, 800)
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
	if tt.Clipboard() != a.commands.panel.JSON() || !json.Valid([]byte(tt.Clipboard())) {
		t.Fatal("copy used preview instead of complete JSON")
	}
	if err := tt.Click("显示完整结果"); err != nil {
		t.Fatal(err)
	}
	if !a.commands.panel.Expanded() {
		t.Fatal("full output button missed shared command")
	}
	if err := tt.Click("收起结果"); err != nil {
		t.Fatal(err)
	}
	saved := a.snapshotCommandPanel()
	b, _, _ := operationFixture(t)
	b.restoreCommandPanel(saved)
	if b.prefs.SidebarHidden || b.commands.panel.Value("visible") != "false" || b.commands.panel.result.CommandID != "ui.state" || strings.Contains(b.commands.panel.JSON(), strings.Repeat("字", 10)) {
		t.Fatal("restored action or stale preview")
	}
}

func TestCommandOutputExpansionSharesCommandAndPreservesResult(t *testing.T) {
	a := stateScaleFixture("exact", 10000)
	a.setCommandPanelResult(a.ExecuteUICommand(a.pageCommandRequest("ui.state", "{}")))
	p := &a.commands.panel
	complete := p.JSON()
	a.executePanelRequest(commandRequest("commands.output", `{"expanded":true}`))
	if !p.Expanded() || p.JSON() != complete || p.output.index.Len() <= palette.PreviewBytes {
		t.Fatal("expand command replaced or clipped result")
	}
	if !a.UIState().CommandOutput.Expanded {
		t.Fatal("missing output state")
	}
	a.executePanelRequest(commandRequest("commands.output", `{"expanded":false}`))
	if p.Expanded() || p.output.index.Len() > palette.PreviewBytes || p.JSON() != complete {
		t.Fatal("collapse lost complete result")
	}
	a.setCommandPanelResult(cmdexec.Result{Status: "completed"})
	if p.Limited() || p.Expanded() {
		t.Fatal("new result reused old presentation state")
	}
}

func TestExpandedCommandOutputRestoresWithoutReplayingCommand(t *testing.T) {
	a := stateScaleFixture("exact", 10000)
	a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session())
	a.selectPanelCommand("layout.panel")
	a.commands.panel.State = a.commands.panel.WithField("visible", "false")
	a.setCommandPanelResult(a.ExecuteUICommand(a.pageCommandRequest("ui.state", "{}")))
	if r := a.invokeCommand("commands.output", "test", cmdexec.Args{Expanded: cmdexec.Bool(true)}); r.Status != "completed" {
		t.Fatal(r)
	}
	saved := a.snapshotCommandPanel()
	b := stateScaleFixture("exact", 10000)
	b.restoreCommandPanel(saved)
	if !b.commands.panel.Expanded() || b.prefs.SidebarHidden || b.commands.panel.ID() != "layout.panel" || b.commands.panel.Value("visible") != "false" {
		t.Fatal("expanded reading lost or action replayed")
	}
}
