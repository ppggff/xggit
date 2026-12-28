package app

// Cross-feature coordination. Expose only the installed page and text snapshots.

import (
	"fmt"
	"xggit/internal/automation"
	"xggit/internal/feature/cli"
)

// Contexts are views over already-published UI payloads. This code has no Git,
// filesystem, renderer, clipboard or command-execution path.
func contextPageReady(p *page) bool {
	return p != nil && cli.ContextReady(p.detail.Next().Selected, p.loadingSnapshot, p.primaryJob.LoadStatus(), p.detailJob.LoadStatus(), p.fileJob.LoadStatus(), func() bool { return p.restoreUnfinished() || p.detail.PlacePending() })
}

func (p *page) cliReading() cli.Reading {
	return cli.Reading{Model: p.fileBody.Model(), Blocked: p.fileBody.Large() || p.fileBody.Module() != nil, Preview: p.Preview(), Path: p.SourcePath(), Revision: p.SourceRevision()}
}
func (a *App) readAutomationContext(req automation.Request) automation.Response {
	if failure := cli.CheckContext(req, a.commandRun); failure.Error != nil {
		return failure
	}
	var p *page
	for _, s := range a.sessions.All() {
		if s.repo != nil && s.repo.Identity() == req.Repository {
			for _, candidate := range s.pages.All() {
				if candidate.ID() == req.Page {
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
		Commit: p.Commit(), File: p.CurrentPath(), Revision: p.SourceRevision(), Path: p.SourcePath(),
		Old: cli.Side{Revision: oldRevision, Path: oldPath}, New: cli.Side{Revision: newRevision, Path: newPath},
		Comparison: p.Comparison(), Scope: p.Scope(), Version: p.bodyDocumentVersion,
		History: p.primaryJob.Seq, Detail: p.detailJob.Seq, FileGeneration: p.fileJob.Seq,
	}, func(kind string) cli.Text {
		if text, ok := p.cliReading().Snapshot(kind); ok {
			return text
		}
		return nil
	})
}

// Worktree endpoint names identify the loaded snapshot, never a fresh disk read.
// Diff deletion/addition empty sides retain the corresponding comparison side;
// detailread.FileSource intentionally falls back to the surviving side for source viewing.
func automationDiffSource(p *page, old bool) (string, string) {
	return p.ReadingTarget().LoadedDiffSource(p.File(), p.CurrentPath(), old)
}
