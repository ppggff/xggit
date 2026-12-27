package app

// Cross-feature coordination. Expose only the installed page and text snapshots.

import (
	"fmt"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/automation"
	"xggit/internal/detailread"
	"xggit/internal/feature/cli"
	"xggit/internal/historyread"
)

// Contexts are views over already-published UI payloads. This code has no Git,
// filesystem, renderer, clipboard or command-execution path.
func contextPageReady(p *page) bool {
	return p != nil && !p.detail.next.selected && !p.loadingSnapshot && !p.primaryJob.Busy && !p.detailJob.Busy && !p.fileJob.Busy && p.primaryJob.Err == "" && p.detailJob.Err == "" && p.fileJob.Err == "" && !p.restoreUnfinished() && !p.placePending()
}
func contextBuffer(p *page, kind string) *editor.Buffer {
	if p.fileBody.Large() || p.fileBody.Module() != nil {
		return nil
	}
	target := map[string]string{"file": "source", "diff-old": "old", "diff-new": "new"}[kind]
	if target != "" && p.fileBody.Model() != nil {
		if text, err := p.fileBody.Model().Text(target); err == nil {
			return editor.NewBuffer(text)
		}
	}
	return nil
}
func (a *App) readAutomationContext(req automation.Request) automation.Response {
	if err := automation.Validate(req); err != nil {
		return cli.Error("invalid_arguments")
	}
	if req.Run != a.commandRun() {
		return cli.Error("stale_run")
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
		return cli.Error("unknown_page")
	}
	oldRevision, oldPath := automationDiffSource(p, true)
	newRevision, newPath := automationDiffSource(p, false)
	return cli.ProjectContext(req, cli.Context{
		Instance: fmt.Sprintf("%p", p), Ready: contextPageReady(p), ContentRead: a.prefs.AutomationContentRead,
		Commit: p.commit, File: p.currentPath, Revision: p.sourceRev, Path: p.sourcePath,
		Old: cli.Side{Revision: oldRevision, Path: oldPath}, New: cli.Side{Revision: newRevision, Path: newPath},
		Comparison: p.Comparison, Scope: p.Scope, Version: p.bodyDocumentVersion,
		History: p.primaryJob.Seq, Detail: p.detailJob.Seq, FileGeneration: p.fileJob.Seq,
	}, func(kind string) cli.Text {
		if text := contextBuffer(p, kind); text != nil {
			return text.Snapshot()
		}
		return nil
	})
}

// Worktree endpoint names identify the loaded snapshot, never a fresh disk read.
// Diff deletion/addition empty sides retain the corresponding comparison side;
// detailread.FileSource intentionally falls back to the surviving side for source viewing.
func automationDiffSource(p *page, old bool) (string, string) {
	f := p.file
	if f.Path == "" {
		f.Path = p.currentPath
	}
	revision, path := detailread.DiffSource(p.Comparison, f, p.Scope, old)
	if revision == "HEAD" && historyread.FixedRevision(p.Comparison.Old) {
		revision = p.Comparison.Old
	}
	return revision, path
}
