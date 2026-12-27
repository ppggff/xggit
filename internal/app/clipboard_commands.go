package app

// Cross-feature coordination. Bind application data to a native clipboard and recheck the
// owner before writing.

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"strconv"
	"time"
	"xggit/internal/agentguide"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/clipboard"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
)

// clipboardService is the window service that copies, once a view has been drawn.
type clipboardService struct {
	services ui.Services
	ready    bool
}

func (a *App) bindClipboard(c *ui.Context) {
	a.clipboard = clipboardService{services: c.Services(), ready: true}
}

type clipboardIntent struct {
	summary  gitread.Commit
	expected string
	owner    *session
	page     *page
	guard    cmdkernel.Guard
	target   cmdkernel.Target
	text     string
}

func clipboardOf(e *cmdexec.Execution) *clipboardIntent { return cmdexec.ValueOf[clipboardIntent](e) }

type clipboardHost struct {
	featureHost
	owner *session
	page  *page
	guard cmdkernel.Guard
}

func (h *clipboardHost) Ready() bool              { return h.a.clipboard.ready }
func (h *clipboardHost) Window() clipboard.Window { return h }
func (h *clipboardHost) Message() (gitread.Commit, bool) {
	return h.a.messagePanel.Commit(), h.a.messagePanel.Open()
}
func (h *clipboardHost) Usage() (string, error) {
	active, _ := h.a.automation.server.UsageState()
	feedback, _ := h.a.automation.server.FeedbackState()
	if !active && !feedback {
		return "", fmt.Errorf("%s", h.a.tr("CLI 使用记录未开启"))
	}
	raw, err := json.MarshalIndent(h.a.automation.server.UsageReport(), "", "  ")
	return string(raw), err
}
func (h *clipboardHost) Assistant() (string, error) {
	command, err := h.a.cliAgentCommand()
	if err != nil {
		return "", err
	}
	lang := preferences.Language(h.a.prefs.Language)
	text := agentguide.Prompt(command, lang)
	if h.a.prefs.CLIFeedback {
		text += agentguide.FeedbackNote(lang)
	}
	return text, nil
}
func (h *clipboardHost) Connection() (string, error) { return h.a.cliConnectionText() }
func (h *clipboardHost) Result() (string, string) {
	return h.a.commandPanel.result.RequestID, h.a.commandPanel.JSON()
}
func (h *clipboardHost) Operation(target string) (string, error) {
	v, ok := h.a.operations.Listed(target)
	if !ok {
		return "", fmt.Errorf("操作记录已不可用")
	}
	b, err := json.MarshalIndent(v, "", "  ")
	return string(b), err
}
func (h *clipboardHost) Notice(target string) string {
	a := h.a
	for i := range a.notices.Count() {
		v := a.notices.At(i)
		if v.ID == target {
			if text := noticeMessage(v, a.prefs.Language); text != "" {
				return text
			}
			break
		}
	}
	if active := a.notices.Active(time.Now()); target != "" && active.ID == target && active.Kind != "copied" {
		return noticeMessage(active, a.prefs.Language)
	}
	return ""
}
func (h *clipboardHost) Page(repository, id string) (clipboard.Page, error) {
	s, p, err := h.a.commandOwnerPage(cmdexec.Address{Repository: repository, Page: id}, func(p *page) bool { return p != nil })
	if err != nil {
		return nil, err
	}
	h.owner, h.page, h.guard = s, p, h.a.historyOwnerGuard(s, p)
	return clipboardPage{h.a, s, p}, nil
}
func (h *clipboardHost) intent(value clipboard.Value) *clipboardIntent {
	v := &clipboardIntent{summary: value.Pending, expected: value.Expected, owner: h.owner, page: h.page, guard: h.guard, text: value.Text}
	v.target = cmdkernel.Target{Owner: h.guard.Owner, Revision: value.Revision, Path: value.Path}
	feature.ClipboardFact.Set(&v.target, &value.Summary)
	h.owner, h.page, h.guard = nil, nil, cmdkernel.Guard{}
	return v
}
func (h *clipboardHost) Stage(value clipboard.Value) (feature.Intent[clipboard.Host], error) {
	return coordinateClipboard[clipboard.Host](h.a, h.intent(value)), nil
}
func (a *App) beginClipboard(v *clipboardIntent) (feature.Start, error) {
	return feature.Start{Guard: v.guard, Target: v.target, Release: func() {
		v.text = ""
		v.summary = gitread.Commit{}
		v.owner = nil
		v.page = nil
		v.target = cmdkernel.Target{}
	}}, nil
}
func clipboardKey(text string) string { return cmdkernel.Key(text) }
func (a *App) newClipboardExecution(result cmdexec.Result, v *clipboardIntent) (*cmdexec.Execution, error) {
	plan, err := a.beginClipboard(v)
	if err != nil {
		return nil, err
	}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Guard: plan.Guard, Target: plan.Target})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = plan.Release
	return e, nil
}
func (a *App) applyClipboard(e *cmdexec.Execution) error {
	v := clipboardOf(e)
	a.clipboardGeneration++
	generation := a.clipboardGeneration
	if v.summary.SummaryOnly {
		return a.readHistoryMetadata(e, historyMetadataRequest{owner: v.owner, page: v.page, row: v.summary}, func(co gitread.Commit) error {
			if generation != a.clipboardGeneration {
				e.Kernel.Cancel("superseded", "已有新的复制操作")
				return nil
			}
			kind := feature.ClipboardFact.In(v.target).Kind
			text := clipboard.CommitText(co, kind, a.short)
			key := clipboardKey(text)
			if text == "" && kind != "message" {
				return fmt.Errorf("复制内容为空")
			}
			if v.expected != "" && key != v.expected {
				return fmt.Errorf("复制内容已变化，请重新查询")
			}
			v.text = text
			feature.ClipboardFact.Set(&v.target, &feature.ClipboardSummary{Kind: kind, Target: co.OID, Bytes: len(text), Key: key})
			return a.writeClipboardIntent(e)
		})
	}
	return a.writeClipboardIntent(e)
}
func (a *App) writeClipboardIntent(e *cmdexec.Execution) error {
	v := clipboardOf(e)
	live := cmdkernel.Guard{}
	if v.owner != nil {
		live = a.liveHistoryGuard(v.owner, v.page)
	}
	before := cmdkernel.Target{Owner: v.guard.Owner}
	// MyGo exposes a void, UI-thread write. The receipt means submitted to that
	// window service, not an independent OS readback or an undoable clipboard.
	return e.Kernel.CommitGuard(v.guard, live, []cmdkernel.Effect{{Kind: "clipboard.written", Before: before, After: v.target}}, func() cmdkernel.StateToken {
		a.clipboard.services.WriteClipboard(v.text)
		a.feedback("copied", "")
		return a.uiStateToken()
	})
}

// Suggestions inspect existing models only and never initialize command guards,
// read Git, or borrow candidates from an unrelated foreground owner.
func (a *App) clipboardSuggestions(field string) []string {
	if field == "revision" {
		return nil
	} // A content digest, never a Git revision.
	values := a.commandPanel.Values()
	if values["scope"] == "message-panel" {
		if a.messagePanel.Open() {
			return []string{a.messagePanel.Commit().OID}
		}
		return nil
	}
	switch values["kind"] {
	case "command-result":
		if a.commandPanel.result.RequestID != "" {
			return []string{a.commandPanel.result.RequestID}
		}
		return nil
	case "operation":
		return a.operations.Names(128)
	case "notification":
		out := make([]string, 0, a.notices.Count())
		for i := a.notices.Count() - 1; i >= 0; i-- {
			out = append(out, a.notices.At(i).ID)
		}
		return out
	}
	s, p, err := a.commandOwnerPage(cmdexec.Address{Repository: values["repository"], Page: values["page"]}, func(p *page) bool { return p != nil })
	if err != nil {
		return nil
	}
	out := []string{}
	seen := map[string]bool{}
	add := func(v string) {
		if v != "" && !seen[v] && len(out) < 128 {
			out = append(out, v)
			seen[v] = true
		}
	}
	if clipboard.MetadataKind(values["kind"]) {
		switch values["kind"] {
		case "ref-name", "ref-full":
			for _, ref := range s.refs {
				add(ref.Name)
			}
		case "worktree-path":
			add(p.repo.Path)
			for _, wt := range s.worktrees {
				add(wt.Path)
			}
		case "hunk-header", "hunk-section":
			for _, value := range a.copyHeaderValues(p) {
				if value.Kind == values["kind"] {
					add(value.Target)
				}
			}
		default:
			add(p.currentPath)
			for _, key := range p.files.Tree().Keys() {
				add(key)
			}
		}
		return out
	}
	if values["kind"] == "markdown-code" {
		if p.fileBody.Outline() != nil {
			for _, block := range p.fileBody.Outline().Blocks() {
				if !block.Open {
					add(strconv.Itoa(block.Index))
				}
			}
		}
		return out
	}
	if values["kind"] == "diagram" {
		if p.fileBody.Outline() != nil {
			for _, block := range p.fileBody.Outline().Diagrams() {
				add(strconv.Itoa(block.Index))
			}
		}
		return out
	}
	if values["kind"] == "condition" {
		for _, c := range historyConditions(p, a.prefs.Language) {
			add(c.Key)
		}
		return out
	}
	if p.kind == pagekind.Blame {
		for line := range p.blame.All() {
			add(line.OID)
		}
		return out
	}
	add(p.commit.OID)
	for _, co := range p.timeline.All() {
		add(co.OID)
	}
	return out
}
