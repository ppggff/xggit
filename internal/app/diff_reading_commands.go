package app

import (
	"fmt"

	"xggit/internal/diffreading"
	"xggit/internal/feature"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

func diffReadingState(p *page) diffreading.State {
	return diffreading.State{Context: p.fileBody.Context(), Full: p.fileBody.Full(), Revealed: p.fileBodyReadingValue().Diff.Revealed}
}

func (a *App) diffReadingIdentity(p *page) string {
	return cmdkernel.Key([]any{a.commandRun(), p.id, p.currentPath, p.sourceRev, p.Comparison, p.bodyDocumentVersion, fmt.Sprintf("%p", p.fileBody.Model()), p.fileJob.Seq, p.detailJob.Seq, p.mode, p.Side})
}

func (a *App) diffReadingPresentation(p *page, state diffreading.State) feature.PresentationSummary {
	return a.bodyDescription(p).DiffSummary(state)
}

func (a *App) diffReadingToken(p *page) string {
	return "diff:" + cmdkernel.Key(a.diffReadingPresentation(p, diffReadingState(p)))
}

func (a *App) invokeDiffReading(p *page, id, source string, args cmdexec.Args) cmdexec.Result {
	args.ProjectionToken = a.diffReadingToken(p)
	return a.invokeReadingPresentation(p, id, source, args)
}
