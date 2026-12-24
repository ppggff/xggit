package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/markdown/parser"

	"xggit/internal/agentguide"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// Metadata only: the result cache and operation history never retain copied text.
type clipboardSummary struct {
	Kind   string `json:"kind"`
	Target string `json:"target,omitempty"`
	Bytes  int    `json:"bytes"`
	Key    string `json:"key"`
}

var clipboardFact = cmdkernel.NewFact[clipboardSummary](230, "clipboard")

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

func clipboardCommand(id string) bool { return id == "clipboard.copy" || id == "diagnostics.copy" }

func (a *App) resolveClipboard(args cmdexec.Args) (*clipboardIntent, error) {
	if a.closing || !a.diagnostic.servicesReady {
		return nil, fmt.Errorf("剪贴板窗口不可用")
	}
	v := &clipboardIntent{}
	kind, target, text := args.Kind, args.Target, ""
	if args.Scope == "message-panel" {
		if !a.messageOpen || a.messageCommit.OID == "" || target != "" && target != a.messageCommit.OID || kind != "hash" && kind != "message" {
			return nil, fmt.Errorf("提交信息面板已变化")
		}
		target, text = a.messageCommit.OID, a.messageCommit.Message
		if kind == "hash" {
			text = target
		}
		v.target.Revision = target
	} else {
		switch kind {
		case "cli-usage":
			active, _ := a.automation.server.UsageState()
			feedback, _ := a.automation.server.FeedbackState()
			if !active && !feedback {
				return nil, fmt.Errorf("%s", a.tr("CLI 使用记录未开启"))
			}
			raw, err := json.MarshalIndent(a.automation.server.UsageReport(), "", "  ")
			if err != nil {
				return nil, err
			}
			text = string(raw)
		case "cli-ai":
			command, err := a.cliAgentCommand()
			if err != nil {
				return nil, err
			}
			text = agentguide.Prompt(command, language(a.prefs.Language))
			if a.prefs.CLIFeedback {
				text += agentguide.FeedbackNote(language(a.prefs.Language))
			}
		case "cli-connection":
			var err error
			text, err = a.cliConnectionText()
			if err != nil {
				return nil, err
			}
		case "command-result":
			p := &a.commands.panel
			if p.resultJSON == "" || target != "" && target != p.result.RequestID {
				return nil, fmt.Errorf("命令结果已变化，请重新选择")
			}
			text, target = p.resultJSON, p.result.RequestID
		case "operation":
			for _, r := range a.actionView.entries {
				if r.ID == target {
					b, err := json.MarshalIndent(r, "", "  ")
					if err != nil {
						return nil, err
					}
					text = string(b)
					break
				}
			}
			if text == "" {
				return nil, fmt.Errorf("操作记录已不可用")
			}
		case "notification":
			for _, entry := range a.notices.history {
				if entry.ID == target {
					text = noticeMessage(entry, a.prefs.Language)
					break
				}
			}
			if active := a.notices.active(time.Now()); text == "" && target != "" && active.ID == target && active.Kind != "copied" {
				text = noticeMessage(active, a.prefs.Language)
			}
			if text == "" {
				return nil, fmt.Errorf("原通知已变化")
			}
		default:
			s, p, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil })
			if err != nil {
				return nil, err
			}
			v.owner, v.page, v.guard = s, p, a.historyOwnerGuard(s, p)
			v.target.Owner = v.guard.Owner
			switch kind {
			case "todo-number", "thread-number", "comment-number":
				store := a.collaboration.store
				if store == nil {
					return nil, fmt.Errorf("协作存储不可用")
				}
				number := store.PublicNumber(a.collaborationSpace(s), strings.TrimSuffix(kind, "-number"), target)
				if number == 0 {
					return nil, fmt.Errorf("公开编号不可用")
				}
				text = fmt.Sprintf("#%d", number)
			case "hash", "short-hash", "message", "author-name", "author-email", "committer-name", "committer-email":
				co := p.commit
				if target != "" && co.OID != target {
					co = gitread.Commit{}
					for _, candidate := range p.commits {
						if candidate.OID == target {
							co = candidate
							break
						}
					}
					if co.OID == "" {
						co = p.comparisonCommit(target)
					}
					if co.OID == "" && kind == "hash" && slices.Contains(p.commit.Parents, target) {
						co.OID = target
					}
				}
				if p.kind == pagekind.Blame && target != "" {
					co = gitread.Commit{}
					for _, line := range p.blame.Lines() {
						if line.OID == target {
							co = gitread.Commit{OID: line.OID, Author: line.Author}.WithIdentity(gitread.CommitIdentity{Email: line.Email, Committer: line.Committer, CommitterEmail: line.CommitterEmail})
							break
						}
					}
					if kind == "message" {
						return nil, fmt.Errorf("Blame 行尚未读取完整提交信息")
					}
				}
				if co.OID == "" {
					return nil, fmt.Errorf("提交尚未读取或已不在该页面")
				}
				target = co.OID
				if co.SummaryOnly && kind != "hash" && kind != "short-hash" && kind != "author-name" {
					v.summary, v.expected = co, args.Revision
					v.target.Revision = co.OID
					clipboardFact.Set(&v.target, &clipboardSummary{Kind: kind, Target: co.OID})
					return v, nil
				}
				text = a.commitClipboardText(co, kind)
				v.target.Revision = co.OID
			case "diagram", "markdown-code":
				if p.toc == nil || p.md == nil {
					return nil, fmt.Errorf("Markdown 文件尚未读取")
				}
				index, err := strconv.Atoi(target)
				if err != nil {
					return nil, fmt.Errorf("请选择图表源码块")
				}
				doc := parser.New(parser.Default)
				doc.Set(string(p.raw))
				if index < 1 || index >= doc.Len() || doc.Block(index).Kind != parser.CodeBlock || doc.Block(index).Open || kind == "diagram" && doc.Block(index).Language() != "mermaid" {
					return nil, fmt.Errorf("图表源码块已变化")
				}
				text = doc.Lines(index)
				v.target.Path = p.currentPath
				v.target.Revision = p.sourceRev
			case "file-name", "file-path", "file-absolute", "file-old-path", "ref-name", "ref-full", "worktree-path", "hunk-header", "hunk-section":
				var err error
				text, err = a.copyMetadata(s, p, kind, target)
				if err != nil {
					return nil, err
				}
				switch kind {
				case "hunk-header", "hunk-section":
					v.target.Path, v.target.Revision = p.currentPath, p.sourceRev
				case "file-name", "file-path", "file-absolute":
					v.target.Path = target
				case "file-old-path":
					v.target.Path = text
				}
			case "path":
				if p.currentPath == "" || target != "" && target != p.currentPath {
					return nil, fmt.Errorf("文件路径已变化")
				}
				text, target = p.currentPath, p.currentPath
				v.target.Path = text
			case "condition":
				if target == "expression" || target == "locate-expression" {
					terms := p.query.Terms()
					if target == "locate-expression" {
						terms = findTerms(p.historyFind)
					}
					if len(terms) == 0 {
						return nil, fmt.Errorf("没有可复制的条件")
					}
					text = formatExpression(terms)
					break
				}
				for _, c := range historyConditions(s, p, a.prefs.Language) {
					if c.key == target {
						text = c.label
						if strings.HasPrefix(target, "include:") || strings.HasPrefix(target, "hide:") {
							_, text, _ = strings.Cut(target, ":")
						}
						break
					}
				}
				if text == "" {
					return nil, fmt.Errorf("历史条件已变化")
				}
			case "artifact":
				if p.kind != pagekind.Artifact || !p.hasSource() || p.fileJob.Busy {
					return nil, fmt.Errorf("Diff/Patch 尚未读取")
				}
				text, target = string(p.raw), p.id
			case "tag-object", "tag-target":
				if p.tag == nil {
					return nil, fmt.Errorf("标签尚未读取")
				}
				text, target = p.tag.Target, p.tag.Name
				if kind == "tag-object" {
					if !p.tag.Annotated {
						return nil, fmt.Errorf("轻量标签没有独立标签对象")
					}
					text = p.tag.OID
				}
			case "submodule-recorded", "submodule-head":
				if p.module == nil {
					return nil, fmt.Errorf("子模块尚未读取")
				}
				text, target = p.module.Recorded, p.module.Path
				if kind == "submodule-head" {
					text = p.module.LocalHead
				}
			default:
				return nil, fmt.Errorf("复制内容类型无效")
			}
		}
	}
	if text == "" && kind != "artifact" && kind != "message" && kind != "markdown-code" {
		return nil, fmt.Errorf("复制内容为空")
	}
	if args.Target != "" && args.Target != target {
		return nil, fmt.Errorf("复制目标已变化，请重新选择")
	}
	key := clipboardKey(text)
	if args.Revision != "" && args.Revision != key {
		return nil, fmt.Errorf("复制内容已变化，请重新查询")
	}
	v.text = text
	clipboardFact.Set(&v.target, &clipboardSummary{Kind: kind, Target: target, Bytes: len(text), Key: key})
	return v, nil
}

func (a *App) commitClipboardText(co gitread.Commit, kind string) string {
	id := co.Identity()
	return map[string]string{"hash": co.OID, "short-hash": a.short(co.OID), "message": co.Message, "author-name": co.Author, "author-email": id.Email, "committer-name": id.Committer, "committer-email": id.CommitterEmail}[kind]
}

func clipboardKey(text string) string { return cmdkernel.Key(text) }
func (a *App) newClipboardExecution(result cmdexec.Result, v *clipboardIntent) (*cmdexec.Execution, error) {
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Guard: v.guard, Target: v.target})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = func() {
		v.text = ""
		v.summary = gitread.Commit{}
		v.owner = nil
		v.page = nil
		v.target = cmdkernel.Target{}
	}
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
			kind := clipboardFact.In(v.target).Kind
			text := a.commitClipboardText(co, kind)
			key := clipboardKey(text)
			if text == "" && kind != "message" {
				return fmt.Errorf("复制内容为空")
			}
			if v.expected != "" && key != v.expected {
				return fmt.Errorf("复制内容已变化，请重新查询")
			}
			v.text = text
			clipboardFact.Set(&v.target, &clipboardSummary{Kind: kind, Target: co.OID, Bytes: len(text), Key: key})
			return a.writeClipboardIntent(e)
		})
	}
	return a.writeClipboardIntent(e)
}
func (a *App) writeClipboardIntent(e *cmdexec.Execution) error {
	v := clipboardOf(e)
	live := cmdkernel.Guard{}
	if v.owner != nil {
		live = a.liveHistoryGuard(&historySelectionIntent{owner: v.owner, page: v.page})
	}
	before := cmdkernel.Target{Owner: v.guard.Owner}
	// MyGo exposes a void, UI-thread write. The receipt means submitted to that
	// window service, not an independent OS readback or an undoable clipboard.
	return e.Kernel.CommitGuard(v.guard, live, []cmdkernel.Effect{{Kind: "clipboard.written", Before: before, After: v.target}}, func() cmdkernel.StateToken {
		a.diagnostic.services.WriteClipboard(v.text)
		a.notices.feedback = a.notices.record("copied", "", time.Now())
		return a.uiStateToken()
	})
}

func clipboardFormField(id, field string, values map[string]string) bool {
	if id != "clipboard.copy" {
		return true
	}
	kind := values["kind"]
	if kind == "notification" {
		return field != "repository" && field != "page" && field != "scope"
	}
	if field == "repository" || field == "page" {
		if values["scope"] == "message-panel" {
			return false
		}
		return kind != "command-result" && kind != "operation"
	}
	if field == "target" {
		return copyMetadataKind(kind) || kind == "diagram" || kind == "markdown-code" || kind == "condition" || kind == "operation" || kind == "command-result" || kind == "hash" || kind == "short-hash" || kind == "message" || strings.HasPrefix(kind, "author-") || strings.HasPrefix(kind, "committer-")
	}
	return true
}

// Suggestions inspect existing models only and never initialize command guards,
// read Git, or borrow candidates from an unrelated foreground owner.
func (a *App) clipboardSuggestions(field string) []string {
	if field == "revision" {
		return nil
	} // A content digest, never a Git revision.
	values := a.commands.panel.values
	if values["scope"] == "message-panel" {
		if a.messageOpen {
			return []string{a.messageCommit.OID}
		}
		return nil
	}
	switch values["kind"] {
	case "command-result":
		if a.commands.panel.result.RequestID != "" {
			return []string{a.commands.panel.result.RequestID}
		}
		return nil
	case "operation":
		out := []string{}
		for _, r := range a.actionView.entries {
			out = append(out, r.ID)
			if len(out) == 128 {
				break
			}
		}
		return out
	case "notification":
		out := make([]string, 0, len(a.notices.history))
		for i := len(a.notices.history) - 1; i >= 0; i-- {
			out = append(out, a.notices.history[i].ID)
		}
		return out
	}
	s, p, err := a.commandOwnerPage(cmdexec.Args{Repository: values["repository"], Page: values["page"]}, func(p *page) bool { return p != nil })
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
	if copyMetadataKind(values["kind"]) {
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
				if value.kind == values["kind"] {
					add(value.target)
				}
			}
		default:
			add(p.currentPath)
			for _, key := range fileTreeNodeKeys(p) {
				add(key)
			}
		}
		return out
	}
	if values["kind"] == "markdown-code" {
		if p.toc != nil {
			for _, block := range p.toc.blocks {
				if !block.Open {
					add(strconv.Itoa(block.Index))
				}
			}
		}
		return out
	}
	if values["kind"] == "diagram" {
		if p.toc != nil {
			for _, block := range p.toc.diagrams {
				add(strconv.Itoa(block.Index))
			}
		}
		return out
	}
	if values["kind"] == "condition" {
		for _, c := range historyConditions(s, p, a.prefs.Language) {
			add(c.key)
		}
		return out
	}
	if p.kind == pagekind.Blame {
		for _, line := range p.blame.Lines() {
			add(line.OID)
		}
		return out
	}
	add(p.commit.OID)
	for _, co := range p.commits {
		add(co.OID)
	}
	return out
}
