package app

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/automation"
)

const automationContextBytes = 32 << 10
const automationContextLines = 200

// Contexts are views over already-published UI payloads. This code has no Git,
// filesystem, renderer, clipboard or command-execution path.
func contextPageReady(p *page) bool {
	return p != nil && !p.selectionPending && !p.loadingSnapshot && !p.historyJob.busy && !p.detailJob.busy && !p.fileJob.busy && p.historyJob.err == "" && p.detailJob.err == "" && p.fileJob.err == "" && p.restore == nil && p.restoreIdentity == nil && p.restoreDetail == nil && p.restoreReading == nil
}
func contextBuffer(p *page, kind string) *editor.Buffer {
	if p.largeFile || p.module != nil {
		return nil
	}
	target := map[string]string{"file": "source", "diff-old": "old", "diff-new": "new"}[kind]
	if target != "" && p.body != nil {
		if text, err := p.body.Text(target); err == nil {
			return editor.NewBuffer(text)
		}
	}
	return nil
}
func (a *App) readAutomationContext(req automation.Request) automation.Response {
	if err := automation.Validate(req); err != nil {
		return automationError("invalid_arguments")
	}
	if req.Run != a.commandRun() {
		return automationError("stale_run")
	}
	var p *page
	for _, s := range a.sessions.All() {
		if s.repo != nil && s.repo.Identity() == req.Repository {
			for _, candidate := range s.pages.All() {
				if candidate.id == req.Page {
					p = candidate
					break
				}
			}
			break
		}
	}
	if p == nil {
		return automationError("unknown_page")
	}
	available := []string{}
	ready := contextPageReady(p)
	buffers := []any{}
	if ready {
		if p.commit.OID != "" {
			available = append(available, "commit")
		}
		for _, kind := range []string{"file", "diff-old", "diff-new"} {
			if b := contextBuffer(p, kind); b != nil {
				available = append(available, kind)
				buffers = append(buffers, struct {
					Kind, Identity string
					Version        uint64
				}{kind, fmt.Sprintf("body:%d:%s", p.bodyDocumentVersion, kind), 0})
			}
		}
	}
	sources := map[string]any{"commit": map[string]string{"revision": p.commit.OID}, "file": map[string]string{"revision": p.sourceRev, "path": p.sourcePath}}
	for _, kind := range []string{"diff-old", "diff-new"} {
		rev, path := automationDiffSource(p, kind == "diff-old")
		sources[kind] = map[string]string{"revision": rev, "path": path}
	}
	key := preferenceKey(map[string]any{"run": req.Run, "repository": req.Repository, "page": req.Page, "pageInstance": fmt.Sprintf("%p", p), "commit": p.commit.OID, "file": p.currentPath, "sources": sources, "scope": p.scope, "comparison": p.comparison, "history": p.historyJob.seq, "detail": p.detailJob.seq, "fileGeneration": p.fileJob.seq, "ready": ready, "buffers": buffers})

	descriptor := map[string]any{"run": req.Run, "repository": req.Repository, "page": req.Page, "revision": key, "ready": ready, "commit": p.commit.OID, "file": p.currentPath, "sourceRevision": p.sourceRev, "sourcePath": p.sourcePath, "comparison": p.comparison, "textIsUntrusted": true, "sources": sources, "snapshotOnly": true, "available": available, "contentRead": a.prefs.AutomationContentRead, "maxLines": automationContextLines, "maxBytes": automationContextBytes, "readOnly": true}
	if req.Kind == "summary" {
		return automationResponse(descriptor, true)
	}
	if !a.prefs.AutomationContentRead {
		return automationError("context_disabled")
	}
	if !ready {
		return automationError("context_not_ready")
	}
	if req.Revision != key {
		return automationError("stale_context")
	}
	start, count := req.StartLine, req.LineCount
	if start == 0 {
		start = 1
	}
	if count == 0 {
		count = 80
	}
	descriptor["kind"] = req.Kind
	source := sources[req.Kind].(map[string]string)
	descriptor["sourceRevision"], descriptor["sourcePath"] = source["revision"], source["path"]
	if req.Kind == "commit" {
		if p.commit.OID == "" {
			return automationError("context_unavailable")
		}
		// The message is windowed too: no unbounded metadata copied into the result.
		text, total, last, limited := contextStringWindow(p.commit.Message, start, count)
		if start > total {
			return automationError("line_out_of_range")
		}
		id := p.commit.Identity()
		descriptor["commitInfo"] = map[string]any{"oid": p.commit.OID, "author": contextLabel(p.commit.Author), "email": contextLabel(id.Email), "committer": contextLabel(id.Committer), "committerEmail": contextLabel(id.CommitterEmail), "authorTime": p.commit.Time, "commitTime": id.CommitTime}
		descriptor["text"], descriptor["totalLines"], descriptor["startLine"], descriptor["endLine"], descriptor["truncated"] = text, total, start, last, limited
		descriptor["hasMore"] = last < total || limited
		return automationResponse(descriptor, true)
	}
	buffer := contextBuffer(p, req.Kind)
	if buffer == nil {
		return automationError("context_unavailable")
	}
	snapshot := buffer.Snapshot()
	total := snapshot.LineCount()
	if start > total {
		return automationError("line_out_of_range")
	}
	end := min(total, start+count-1)
	from := snapshot.LineStart(start - 1)
	to := snapshot.LineEnd(end - 1)
	limit := min(to, from+automationContextBytes)
	text := contextUTF8(snapshot.Slice(from, limit))
	truncated := limit < to
	last := start + strings.Count(text, "\n")
	descriptor["text"], descriptor["totalLines"], descriptor["startLine"], descriptor["endLine"], descriptor["truncated"] = text, total, start, last, truncated
	descriptor["hasMore"] = last < total || truncated
	descriptor["normalizedLineEndings"] = true
	return automationResponse(descriptor, true)
}
func contextUTF8(text string) string { return strings.ToValidUTF8(text, "?") }
func contextLabel(text string) string {
	if len(text) > 1024 {
		text = contextUTF8(text[:1024])
	}
	return text
}
func contextStringWindow(text string, start, count int) (string, int, int, bool) {
	total := 1
	from, to := -1, len(text)
	line := 1
	if start == 1 {
		from = 0
	}
	for i := 0; i < len(text); i++ {
		if text[i] != '\n' {
			continue
		}
		total++
		line++
		if line == start {
			from = i + 1
		}
		if line == start+count {
			to = i
		}
	}
	if from < 0 {
		return "", total, start - 1, false
	}
	limit := min(to, from+automationContextBytes)
	part := contextUTF8(text[from:limit])
	return part, total, start + strings.Count(part, "\n"), limit < to
}
func (a *App) commandAutomationContext(args uiCommandArgs) automation.Response {
	start, count := 0, 0
	var err error
	if args.Line != "" {
		start, err = strconv.Atoi(args.Line)
		if err != nil || start < 1 {
			return automationError("invalid_arguments")
		}
	}
	if args.Count != "" {
		count, err = strconv.Atoi(args.Count)
		if err != nil || count < 1 {
			return automationError("invalid_arguments")
		}
	}
	req := automation.Request{Method: "context", Run: args.Run, Repository: args.Repository, Page: args.Page, Kind: args.Mode, Revision: args.Revision, StartLine: start, LineCount: count}
	if err = automation.Validate(req); err != nil {
		return automationError("invalid_arguments")
	}
	return a.readAutomationContext(req)
}

// Worktree endpoint names identify the loaded snapshot, never a fresh disk read.
// Diff deletion/addition empty sides retain the corresponding comparison side;
// fileSource intentionally falls back to the surviving side for source viewing.
func automationDiffSource(p *page, old bool) (string, string) {
	rev, path := p.comparison.New, p.file.Path
	if path == "" {
		path = p.currentPath
	}
	if old {
		rev = p.comparison.Old
		if p.file.OldPath != "" {
			path = p.file.OldPath
		}
	}
	scope := p.comparison.Scope
	if scope == "" {
		scope = p.scope
	}
	if scope != "" {
		rev = "WORKTREE"
		if scope == "staged" {
			rev = "INDEX"
		}
		if old {
			rev = "HEAD"
			if scope == "unstaged" {
				rev = "INDEX"
			}
		}
	}
	return rev, path
}
