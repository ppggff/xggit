package app

// Cross-feature coordination. Reconnect the saved tag reading to the object, including legacy
// names.

import (
	"xggit/internal/feature/tag"
)

func captureTagReading(p *page, v *pageReading) {
	p.captureTagComponentPose()
	v.savedTag = p.tag.Save()
}

func installTagReading(p *page, v *pageReading) {
	p.tag = p.tag.MovedTo(tag.Restore(v.savedTag).Reading())
}

func installLegacyTagName(p *page, v *savedPage) {
	p.tag = p.tag.WithLegacyName(p.Kind(), p.timeline.Draft().Text())
}
