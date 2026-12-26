// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"xggit/internal/feature/tag"
	"xggit/internal/pagekind"
	"xggit/internal/workspacesnapshot"
)

func captureTagReading(p *page, v *pageReading) {
	p.captureTagComponentPose()
	v.savedTag = p.tag.Save()
}

func installTagReading(p *page, v *pageReading) {
	p.tag = p.tag.MovedTo(tag.Restore(v.savedTag).Reading())
}

func encodeTagReading(v *pageReading, out *workspacesnapshot.AppPageReading) {
	out.TagX = v.TagX
	out.TagY = v.TagY
}

func decodeTagReading(v *workspacesnapshot.AppPageReading, out *pageReading) {
	out.TagX = v.TagX
	out.TagY = v.TagY
}

func installLegacyTagName(p *page, v *savedPage) {
	if p.kind == pagekind.Tag {
		p.tag = p.tag.WithName(p.timeline.Draft().Text())
	}
}
