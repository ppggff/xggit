package app

// Cross-feature coordination. Adapt saved page reading options and their legacy wrapping
// defaults.

import (
	"xggit/internal/feature/pages"
)

func captureReadingOptionsRecord(p *page, v *savedPage) {
	v.ReadingOptions = pages.SaveReadingOptions(p.readingOptions)
}

func installReadingOptionsRecord(p *page, v *savedPage) {
	p.readingOptions = pages.RestoreReadingOptions(v.ReadingOptions)
}
