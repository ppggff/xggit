package app

// Cross-feature coordination. Manage preview resource reads across document changes, page
// switches and shutdown.

import (
	"xggit/internal/feature/body"
	"xggit/internal/gitread"
	"xggit/internal/markdownui"
	"xggit/internal/previewexec"
)

// Called only by an accepted file-content installation. The SDK loader receives
// a channel-only client, never App, Repo, Binding or the rendering executor.
func (a *App) installMarkdownRead(p *page, r *gitread.Repo, rev, document string, binding *gitread.Binding) {
	stopPreviewResources(p)
	p.previewResourceError = ""
	p.md = nil
	doc := previewexec.Document{Revision: rev, Path: document, HasSource: p.hasSource()}
	lifetime, err := previewexec.New(r, binding, doc, a.renderer)
	if err != nil {
		p.previewResourceError = err.Error()
	}
	p.previewResources = lifetime
	p.markdownInstance = historyCommandIdentity.Add(1)
	p.md = markdownui.New(body.MarkdownID(p.markdownInstance), p.previewResources.Client(), &a.diagramBudget)
}

// Accepted task completions may install a prepared page into the workspace.
// Start only lifetimes which actually belong to that installed workspace.
func (a *App) startPreviewResources() {
	if a.closing {
		return
	}
	live := previewexec.Mounted{}
	for _, s := range a.sessions.All() {
		for _, p := range s.pages.All() {
			if p != nil {
				live.Keep(p.previewResources)
			}
		}
		for _, p := range s.workPages {
			if p != nil {
				live.Keep(p.previewResources)
			}
		}
		// Navigation may retain an accepted main-page body outside pages/workPages.
		for _, visit := range s.navigation.All() {
			if p := visit.Page; p != nil {
				live.Keep(p.previewResources)
			}
		}
	}
	// Session merging can discard a main page while preserving other pages.
	// Reconcile after the complete installation/preserveMergedReading step.
	live.CloseRemoved(a.previewResources)
	a.previewResources = live
}

func (a *App) stopAllPreviewResources() {
	for lifetime := range a.previewResources {
		lifetime.Close()
	}
	a.previewResources = nil
}

func stopPreviewResources(p *page) {
	if p != nil && p.previewResources != nil {
		p.previewResources.Close()
		p.previewResources = nil
	}
}

func (p *page) dropMarkdownView() {
	p.md = nil
	p.previewResourceError = ""
}
