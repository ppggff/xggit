package app

// Cross-feature coordination. Check source and author bindings before collaborating on a
// composite item.

import (
	"context"
	"xggit/internal/feature/cli"
	"xggit/internal/gitread"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
)

func (a *App) cliMarkPage(s *session, p *page) cli.MarkPage {
	groups := a.activeCLIMarks(s, p)
	if len(groups) == 0 {
		return cli.MarkPage{}
	}
	return cli.MarkPage{
		Groups: groups, Selected: func() string { return p.todoListValue().Selected },
		HasSource: p.hasSource(), Path: p.SourcePath(), Revision: p.SourceRevision(),
		Old: p.Comparison().Old, New: p.Comparison().New, CurrentPath: p.CurrentPath(),
		Worktree: func() (string, string) {
			digest, _ := p.bodyDocumentValue().ReadingDigests()
			return p.repo.Location(), digest
		},
	}
}

func (a *App) resolveNativeMarkSave(s *session, p *page, command string, r collaboration.Request) (collaboration.TodoItem, error) {
	return a.cliSources().NativeMark(command, r, func() string { return a.cliViewToken(s, p) }, func() cli.MarkPage { return a.cliMarkPage(s, p) })
}

func (port cliService) queryCLICompositeExcerpt(ctx context.Context, req automation.Request, r automation.TodoRequest) automation.Response {
	a := port.window
	var reads cli.Excerpts
	prepared := port.automationOnUI(ctx, func() automation.Response {
		if failure := a.cliSourceIdentity(req); failure.Error != nil {
			return failure
		}
		return reads.Prepare(a.cliTodos(), req, r, func(ex gitread.Executor) (*gitread.Binding, error) { return a.newExecutionBinding(ex) })
	})
	if prepared.Error != nil || len(prepared.Data) != 0 {
		return prepared
	}
	if failure := reads.Read(ctx); failure.Error != nil {
		return failure
	}
	return port.automationOnUI(ctx, func() automation.Response {
		if failure := a.cliSourceIdentity(req); failure.Error != nil {
			return failure
		}
		return reads.Publish(a.cliTodos(), req, r)
	})
}
