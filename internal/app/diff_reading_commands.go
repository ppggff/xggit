package app

// Cross-feature coordination. Connect the visible diff identity and reading position to the
// presentation commands.

import (
	"xggit/internal/cmdexec"
)

func (a *App) diffReadingToken(p *page) string {
	return a.bodyDescription(p).DiffTokenAt(p.fileBodyReadingValue())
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
