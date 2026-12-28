package pages

import (
	"xggit/internal/preferences"
	"xggit/internal/workspacesnapshot"
)

// Reading options are a value snapshot, not a live link to application defaults.
// Typography remains an application setting.
type ReadingOptions struct {
	Layout                           int
	Wrap, SourceWrap, ShowWhitespace bool
	Context                          string
}

func DefaultReading(v preferences.Values) ReadingOptions {
	return ReadingOptions{Layout: v.Layout, Wrap: v.Wrap, SourceWrap: preferences.SourceWraps(v.Wrap, v.SourceWrap), ShowWhitespace: v.ShowWhitespace, Context: preferences.DiffContext(v.DiffContext)}
}

// ForPage applies a page override first. A loaded file can further
// specify context; full context always takes precedence.
func (v ReadingOptions) ForPage(override *ReadingOptions, context string, full bool) ReadingOptions {
	if override != nil {
		v = *override
	}
	if context != "" {
		v.Context = preferences.DiffContext(context)
	}
	if full {
		v.Context = "full"
	}
	return v
}

func SaveReadingOptions(v *ReadingOptions) *workspacesnapshot.AppPageReadingOptions {
	if v == nil {
		return nil
	}
	return &workspacesnapshot.AppPageReadingOptions{SourceWrap: preferences.SourceWrap(v.Wrap, v.SourceWrap), Layout: v.Layout, Wrap: v.Wrap, ShowWhitespace: v.ShowWhitespace, Context: v.Context}
}

func RestoreReadingOptions(v *workspacesnapshot.AppPageReadingOptions) *ReadingOptions {
	if v == nil {
		return nil
	}
	return &ReadingOptions{SourceWrap: preferences.SourceWraps(v.Wrap, v.SourceWrap), Layout: v.Layout, Wrap: v.Wrap, ShowWhitespace: v.ShowWhitespace, Context: v.Context}
}
