package app

// Cross-feature coordination. Manage preview resource reads across document changes, page
// switches and shutdown.

import (
	"strconv"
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
		for _, visit := range s.navigation.All() {
			if p := visit.Page; p != nil && p.previewResources != nil {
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
