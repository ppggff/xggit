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
	var rows []gitread.Commit
	if target != "" && hasHistory(p) {
		if c, ok := p.timeline.Lookup(target); ok {
			rows = []gitread.Commit{c}
		}
	}
	return export.Origin{Repo: p.repo, Commit: p.commit, Comparison: p.Comparison, Listed: hasHistory(p), Commits: rows,
		Reading: p.loadingSnapshot || p.fileJob.Busy || p.detailJob.Busy,
		Single:  !p.kind.Traits().MultipleRevisions && p.timeline.Selected().Len() <= 1}
}

func (a *App) artifactPage(s *session, v *export.Artifact, kind string) {
	p := newPage(v.Repo, kind+" · "+a.short(v.Comparison.New), pagekind.Artifact)
	comparison := v.Comparison
	comparison.IgnoreSpace = false
	p.installPageState(p.withComparison(comparison).withCommit(v.Commit))
	p.installBodyState(p.fileBody.WithArtifact(v.Kind(kind), p.fileBody.ArtifactName()))
	p.installPageState(p.withTitle(artifactTitle(a, p)))
	if !a.addReadingPage(s, p) {
		return
	}
	a.loadArtifact(p)
}

func (a *App) loadArtifact(p *page) {
	p.installDetailState(p.info.WithNotice(""))
	p.installPageState(p.withTitle(artifactTitle(a, p)))
	a.prepareArtifactName(p)
	a.readCommandFileBody(p, "artifact", gitread.File{}, 0)
}

func (a *App) prepareArtifactName(p *page) {
	p.installBodyState(p.fileBody.WithArtifact(p.fileBody.ArtifactKind(), export.ArtifactName(p.fileBody.ArtifactKind(), a.short(p.Comparison.Old), a.short(p.Comparison.New))))
}

func (a *App) artifactView(c *ui.Context, p *page) {
	a.fileView(c, a.sessionForPage(p), p)
}

func artifactTitle(a *App, p *page) string {
	return export.ArtifactTitle(p.fileBody.ArtifactKind(), a.short(p.Comparison.Old), a.short(p.Comparison.New), a.tr)
}
