package app

import (
	"context"
	"strconv"
	"xggit/internal/diagnostic"
	"xggit/internal/gitread"
	"xggit/internal/markdownui"
	"xggit/internal/previewexec"
)

func (reader fileContentReader) previewImage(ctx context.Context, name string, data []byte, density ...int) (encoded string, result error) {
	if previewexec.ImageExtension(name) {
		var done func(string, int)
		ctx, done = diagnostic.Default.Begin(ctx, "", "app", "preview-image")
		defer func() { r, c := gitread.ClassifyDiagnosticError(result); done(r, c) }()
	}
	ratio := 1
	if len(density) > 0 {
		ratio = density[0]
	}
	return previewexec.RenderImageData(ctx, reader.renderer, name, data, ratio)
}

// Called only by an accepted file-content installation. The SDK loader receives
// a channel-only client, never App, Repo, Binding or the rendering executor.
func (a *App) installMarkdownRead(p *page, r *gitread.Repo, rev, document string, binding *gitread.Binding, toc *markdownTOC) {
	stopPreviewResources(p)
	p.previewResourceError = ""
	p.md = nil
	if p.hasSource() {
		lifetime, err := previewexec.New(r, binding, rev, document, a.renderer)
		if err != nil {
			p.previewResourceError = err.Error()
		}
		p.previewResources = lifetime
	}
	p.markdownInstance = historyCommandIdentity.Add(1)
	p.md = markdownui.New(strconv.FormatUint(p.markdownInstance, 10), p.previewResources.Client(), &a.diagramBudget)
}

func stopPreviewResources(p *page) {
	if p != nil && p.previewResources != nil {
		p.previewResources.Close()
		p.previewResources = nil
	}
}

// Accepted task completions may install a prepared page into the workspace.
// Start only lifetimes which actually belong to that installed workspace.
func (a *App) startPreviewResources() {
	if a.closing {
		return
	}
	live := map[*previewexec.Lifetime]struct{}{}
	for _, s := range a.sessions.All() {
		for _, p := range s.pages.All() {
			if p != nil && p.previewResources != nil {
				live[p.previewResources] = struct{}{}
				p.previewResources.Start()
			}
		}
		for _, p := range s.workPages {
			if p != nil && p.previewResources != nil {
				live[p.previewResources] = struct{}{}
				p.previewResources.Start()
			}
		}
		// Navigation may retain an accepted main-page body outside pages/workPages.
		for _, visit := range s.navigation.visits {
			if p := visit.page; p != nil && p.previewResources != nil {
				live[p.previewResources] = struct{}{}
				p.previewResources.Start()
			}
		}
	}
	// Session merging can discard a main page while preserving other pages.
	// Reconcile after the complete installation/preserveMergedReading step.
	for lifetime := range a.previewResources {
		if _, retained := live[lifetime]; !retained {
			lifetime.Close()
		}
	}
	a.previewResources = live
}

func (a *App) stopAllPreviewResources() {
	for lifetime := range a.previewResources {
		lifetime.Close()
	}
	a.previewResources = nil
}
