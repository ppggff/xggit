// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"xggit/internal/preferences"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureReadingOptionsRecord(p *page, v *savedPage) {
	v.ReadingOptions = encodePageReadingOptions(p.readingOptions)
}

func installReadingOptionsRecord(p *page, v *savedPage) {
	p.readingOptions = decodePageReadingOptions(v.ReadingOptions)
}

func encodeReadingOptionsRecord(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.ReadingOptions = workspacecodec.CloneSavedPageReadingOptions(v.ReadingOptions)
}

func decodeReadingOptionsRecord(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.ReadingOptions = workspacecodec.CloneSavedPageReadingOptions(v.ReadingOptions)
}

func encodePageReadingOptions(v *pageReadingOptions) *workspacesnapshot.AppPageReadingOptions {
	if v == nil {
		return nil
	}
	return &workspacesnapshot.AppPageReadingOptions{SourceWrap: preferences.SourceWrap(v.Wrap, v.SourceWrap), Layout: v.Layout, Wrap: v.Wrap, ShowWhitespace: v.ShowWhitespace, Context: v.Context}
}

func decodePageReadingOptions(v *workspacesnapshot.AppPageReadingOptions) *pageReadingOptions {
	if v == nil {
		return nil
	}
	return &pageReadingOptions{SourceWrap: preferences.SourceWraps(v.Wrap, v.SourceWrap), Layout: v.Layout, Wrap: v.Wrap, ShowWhitespace: v.ShowWhitespace, Context: v.Context}
}
