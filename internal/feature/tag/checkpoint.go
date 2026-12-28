package tag

import (
	"xggit/internal/pagekind"
	"xggit/internal/workspacesnapshot"
)

func EncodeTagReading(v *Saved, out *workspacesnapshot.AppPageReading) {
	out.TagX = v.TagX
	out.TagY = v.TagY
}

func DecodeTagReading(v *workspacesnapshot.AppPageReading, out *Saved) {
	out.TagX = v.TagX
	out.TagY = v.TagY
}

func (s State) WithLegacyName(kind pagekind.Kind, text string) State {
	if kind == pagekind.Tag {
		return s.WithName(text)
	}
	return s
}
