package keyboard

import (
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/pagekind"
)

// PageFacts describes the displayed content. A component can be mounted
// even when the underlying action is not yet ready.
type PageFacts struct {
	ID                                             string
	Kind                                           pagekind.Kind
	Restoring, Commits, Loading, HasChoice         bool
	Subset, ContextReady, SearchBusy, SearchFailed bool
	FileBusy, Large, Module, HasFiles, FileFailed  bool
	Preview                                        int
}

func (v Place) WithPage(p PageFacts, diff, source func() bool) Place {
	v.Page, v.Kind, v.Restoring = p.ID, p.Kind, p.Restoring
	v.Commits, v.Unchosen, v.Loading = p.Commits, p.Kind.Traits().List == pagekind.Commits && !p.HasChoice, p.Loading
	v.Subset, v.Context = p.Subset, p.ContextReady && !p.SearchBusy && !p.SearchFailed
	v.Readable = !p.FileBusy && !p.Large && !p.Module && p.HasFiles && !p.FileFailed
	v.Text = ""
	switch {
	case p.Preview == 0 && diff():
		v.Text = Diff
	case p.Preview == 1 && source():
		v.Text = Source
	}
	return v
}

// FocusSite is a mounted workspace identity. Reader details are deliberately
// lazy. Sidebar actions follow the repository across page changes.
type FocusSite struct {
	Source, Page       string
	Epoch, Incarnation uint64
	HasPage            bool
}
type Content struct {
	Document     string
	File, Detail uint64
	Preview      int
}
type SearchContext struct {
	Row, File string
	Seq       uint64
}

func (s FocusSite) Identity(target, key string, body func() Content, search func() SearchContext) string {
	value := struct {
		Key, Source, Page, Document string
		Epoch, Incarnation          uint64
	}{Key: key, Source: s.Source, Epoch: s.Epoch}
	if target != "sidebar" && target != "sidebar-filter" {
		if !s.HasPage {
			return ""
		}
		value.Page, value.Incarnation = s.Page, s.Incarnation
		switch target {
		case "content":
			value.Document = cmdkernel.Key(body())
		case "search-context":
			value.Document = cmdkernel.Key(search())
		}
	}
	return cmdkernel.Key(value)
}

// ObserveFocus samples the key and its context together. A queued restore
// remains visible to queries while an overlay blocks its native delivery.
func ObserveFocus(current func() (string, string), restoring string) Focus {
	v := Focus{Restoring: restoring}
	if current != nil {
		v.Key, v.Context = current()
	}
	return v
}
func (f Focus) Restorable(covered, palette bool) string {
	if (covered || palette) && (strings.HasPrefix(f.Restoring, "page/") || strings.HasPrefix(f.Restoring, "repo/")) {
		return ""
	}
	return f.Restoring
}
