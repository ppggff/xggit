package body

import (
	"strconv"

	"xggit/internal/pagekind"
)

// ContentInput is a point-in-time description. A page may have a document
// without making it visible as ordinary reading content (e.g. an artifact).
type ContentInput struct {
	Preview                                                 int
	FileBusy, DetailBusy, Reading, Hidden                   bool
	Pending, Restoring, Placing, Loading, Failed, Replacing bool
	Path                                                    string
}

func (s State) ContentStatus(v ContentInput) ContentStatus {
	out := ContentStatus{State: s, Preview: v.Preview, Busy: v.FileBusy || v.DetailBusy}
	if v.Reading {
		out.Path, out.Hidden = v.Path, v.Hidden
		out.Pending = v.Pending || v.Restoring || v.Placing || v.Loading || v.Failed || v.Replacing
	}
	return out
}
func (v ContentStatus) ForCommand(covered, markdown bool, path string) ContentStatus {
	v.Covered, v.Markdown, v.DocumentPath = covered, markdown, path
	return v
}
func (v ContentStatus) CanCapture(kind pagekind.Kind) bool {
	return v.Ready() || kind == pagekind.Artifact && v.State.model.HasSource()
}

func (v *UIContentState) PanelValues(values map[string]string) {
	if v == nil {
		return
	}
	for _, s := range v.Sides {
		if s.Active {
			values["target"] = s.Target
			values["query"] = s.Find.Query
			values["line"] = s.GoTo.Draft
			values["direction"] = "next"
			values["caseSensitive"] = strconv.FormatBool(s.Find.CaseSensitive)
			values["wholeWord"] = strconv.FormatBool(s.Find.WholeWord)
			values["regexp"] = strconv.FormatBool(s.Find.Regexp)
			values["inSelection"] = strconv.FormatBool(s.Find.InSelection)
		}
	}
}

// TextBlocked is common to command-line reading and the visible view
// menu. A large file requires an explicit load and a submodule has no text.
func (s State) TextBlocked() bool { return s.Large() || s.HasModule() }
