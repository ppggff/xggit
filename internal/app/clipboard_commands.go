package app

// Cross-feature coordination. Bind application data to a native clipboard and recheck the
// owner before writing.

import (
	"encoding/json"
	"fmt"
	"iter"
	"time"
	"xggit/internal/agentguide"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/clipboard"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/panels"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"

	"github.com/egoist/mygo/ui"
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
	report automation.ReportVersion
	owner  *session
	page   *page
	guard  cmdkernel.Guard
}

func (h *clipboardHost) Ready() bool              { return h.a.clipboard.ready }
func (h *clipboardHost) Window() clipboard.Window { return h }
func (h *clipboardHost) Message() (gitread.Commit, bool) {
	return h.a.messagePanel.Commit(), h.a.messagePanel.Open()
}
func (h *clipboardHost) Usage() (string, error) {
	s := h.a.automation.server
	if current := s.ReportState(); !current.Usage && !current.Feedback {
		return "", fmt.Errorf("%s", h.a.tr("CLI 使用记录未开启"))
	}
	report, err := s.UsageReportAt(h.report)
	if err != nil {
		return "", h.a.reportErrorFor(err)
	}
	raw, err := json.MarshalIndent(report, "", "  ")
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
	return panels.NoticeText(a.notices, target, time.Now, func(key string) string { return localize(a.prefs.Language, key) })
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
func (a *App) newClipboardExecution(result cmdexec.Result, v *clipboardIntent) (*cmdexec.Execution, error) {
	plan, err := a.beginClipboard(v)
	if err != nil {
		return nil, err
	}
	k, err := cmdexec.StartKernel(result, cmdkernel.Start{Guard: plan.Guard, Target: plan.Target})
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
			key := clipboard.TextKey(text)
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
func (a *App) clipboardSuggestions(_ string, field string) palette.Candidates {
	var out palette.Candidates
	source := clipboard.SuggestionSource{
		Message: func() (string, bool) {
			if !a.messagePanel.Open() {
				return "", false
			}
			return a.messagePanel.Commit().OID, true
		},
		Result:     func() string { return a.commandPanel.result.RequestID },
		Operations: func(limit int) []string { return a.operations.Names(limit) },
		Notices:    a.notices.Count(), Notice: func(i int) string { return a.notices.At(i).ID },
		Page: func(repo, page string) (clipboard.PageChoices, bool) {
			return a.clipboardChoices(repo, page, &out)
		},
	}
	out.IDs = source.Suggestions(field, a.commandPanel.Value)
	return out
}
func (a *App) clipboardChoices(repository, id string, out *palette.Candidates) (clipboard.PageChoices, bool) {
	s, p, err := a.commandOwnerPage(cmdexec.Address{Repository: repository, Page: id}, func(p *page) bool { return p != nil })
	if err != nil {
		return clipboard.PageChoices{}, false
	}
	return clipboard.PageChoices{
		Numbers: func(kind, query string, limit int) []string {
			if a.collaboration.store == nil {
				return nil
			}
			rows := a.collaboration.store.NumberTargets(a.collaborationSpace(s), kind, query, limit)
			ids := make([]string, len(rows))
			out.Labels = make(map[string]string, len(rows))
			for i, row := range rows {
				ids[i], out.Labels[row.ID] = row.ID, fmt.Sprintf("#%d", row.Number)
			}
			return ids
		},
		Refs: s.refs, Worktrees: s.worktrees, Worktree: func() string { return p.repo.Path }, Path: p.CurrentPath(), Commit: p.CommitID(),
		Paths:   func() []string { return p.files.Tree().Keys() },
		Headers: func() []copyValue { return a.copyHeaderValues(p) },
		Blocks: func(diagram bool) []filecontent.CodeBlock {
			outline := p.fileBody.Outline()
			if outline == nil {
				return nil
			}
			if diagram {
				return outline.Diagrams()
			}
			return outline.Blocks()
		},
		Conditions: func(add func(string)) {
			for _, c := range p.timeline.PageFilters(p.Kind(), english.Text([]string{a.prefs.Language})) {
				add(c.Key)
			}
		},
		Blame: p.Kind() == pagekind.Blame, Lines: func() iter.Seq[gitread.BlameLine] { return p.blame.All() },
		History: p.timeline.Len(), ID: func(i int) string { return p.timeline.ID(i) },
	}, true
}
