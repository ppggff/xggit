package app

// Cross-feature coordination. Open a generated artifact on a page and connect its file read
// to the document view.

import (
	"github.com/egoist/mygo/ui"

	"xggit/internal/feature/export"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// artifactOrigin describes the page that a Diff or Patch is made from.
func artifactOrigin(p *page, target string) export.Origin {
	return export.OriginFor(export.SourcePage{
		Repo: p.repo, Commit: p.Commit(), Comparison: p.Comparison(), Kind: p.Kind(),
		Loading: p.loadingSnapshot, FileBusy: p.fileJob.Busy, DetailBusy: p.detailJob.Busy,
		Selected: p.timeline.Selected().Len(),
	}, target, func(id string) (gitread.Commit, bool) { return p.timeline.Lookup(id) })
}

func (a *App) artifactPage(s *session, v *export.Artifact, kind string) {
	p := newPage(v.Repo, kind+" · "+a.short(v.Comparison.New), pagekind.Artifact)
	comparison := v.Comparison
	comparison.IgnoreSpace = false
	p.installPageState(p.WithComparison(comparison).WithCommit(v.Commit))
	p.installBodyState(p.fileBody.WithArtifact(v.Kind(kind), p.fileBody.ArtifactName()))
	p.installPageState(p.WithTitle(artifactTitle(a, p)))
	if !a.addReadingPage(s, p) {
		return
	}
	a.loadArtifact(p)
}

func (a *App) loadArtifact(p *page) {
	p.installDetailState(p.info.WithNotice(""))
	p.installPageState(p.WithTitle(artifactTitle(a, p)))
	a.prepareArtifactName(p)
	a.readCommandFileBody(p, "artifact", gitread.File{}, 0)
}

func (a *App) prepareArtifactName(p *page) {
	p.installBodyState(p.fileBody.WithArtifact(p.fileBody.ArtifactKind(), export.ArtifactName(p.fileBody.ArtifactKind(), a.short(p.Comparison().Old), a.short(p.Comparison().New))))
}

func (a *App) artifactView(c *ui.Context, p *page) {
	a.fileView(c, a.sessionForPage(p), p)
}

func artifactTitle(a *App, p *page) string {
	return export.ArtifactTitle(p.fileBody.ArtifactKind(), a.short(p.Comparison().Old), a.short(p.Comparison().New), a.tr)
}
