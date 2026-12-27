package app

// Native mount. Show and release native readers with their original page source and component
// lifetime.

// readingMount tracks which page owns a reading component's native scene.
// Only the UI thread uses it, and it is never saved.
type readingMount struct {
	page     *page
	rendered bool // Drawn during the current frame.
}

// show makes p the mounted page and drops the component's other scenes. The
// previous page's position is captured first: releasing a scene discards it.
func (m *readingMount) show(p *page, scene string, capture func(*page), release func([]string)) {
	if m.page != p {
		capture(m.page)
	}
	release([]string{scene})
	m.page, m.rendered = p, true
}

// releaseHidden unmounts a component that was not drawn this frame, and reports
// whether it did.
func (m *readingMount) releaseHidden(capture func(*page), release func([]string)) bool {
	if m.rendered {
		return false
	}
	capture(m.page)
	release(nil)
	m.page = nil
	return true
}

// pageSource is a page's read-only handle on its last rendered native scene.
// Readers compare owner with the page itself, so a copied page value cannot use
// the original's handle. History and the file tree leave document empty: they
// check their rows instead.
type pageSource[S any] struct {
	native          S
	owner           *page
	scene, document string
}
