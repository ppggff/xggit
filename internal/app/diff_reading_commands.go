package app

// Cross-feature coordination. Connect the visible diff identity and reading position to the
// presentation commands.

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
	return cmdkernel.Key([]any{a.commandRun(), p.ID(), p.CurrentPath(), p.SourceRevision(), p.Comparison(), p.bodyDocumentVersion, fmt.Sprintf("%p", p.fileBody.Model()), p.fileJob.Seq, p.detailJob.Seq, p.Mode(), p.Side()})
}

func (a *App) diffReadingPresentation(p *page, state diffreading.State) feature.PresentationSummary {
	return a.bodyDescription(p).DiffSummary(state)
}

func (a *App) diffReadingToken(p *page) string {
	return "diff:" + cmdkernel.Key(a.diffReadingPresentation(p, diffReadingState(p)))
}

func (a *App) invokeDiffReading(p *page, id, source string, args diffInput) cmdexec.Result {
	args.ProjectionToken = a.diffReadingToken(p)
	return a.invokeReadingPresentation(p, id, source, args)
}

type diffInput struct {
	cmdexec.Empty
	ProjectionToken string `json:"projectionToken,omitempty"`
	Context         string `json:"context,omitempty"`
	Region          string `json:"region,omitempty"`
	Edge            string `json:"edge,omitempty"`
	Direction       string `json:"direction,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
}

func (v diffInput) WithOwner(owner cmdexec.Address) cmdexec.Payload {
	v.Repository, v.Page = owner.Repository, owner.Page
	return v
}
