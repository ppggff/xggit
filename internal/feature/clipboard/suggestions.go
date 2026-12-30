package clipboard

import (
	"iter"
	"strconv"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
)

// Suggestions borrow current UI values. They do not create command guards,
// perform reads or start a clipboard operation.
type SuggestionSource struct {
	Message    func() (string, bool)
	Result     func() string
	Operations func(int) []string
	Notices    int
	Notice     func(int) string
	Page       func(repository, page string) (PageChoices, bool)
}
type PageChoices struct {
	Numbers      func(kind, query string, limit int) []string
	Refs         []gitread.Ref
	Worktrees    []gitread.Worktree
	Worktree     func() string
	Path, Commit string
	Paths        func() []string
	Headers      func() []Option
	Blocks       func(diagram bool) []filecontent.CodeBlock
	Conditions   func(func(string))
	Blame        bool
	Lines        func() iter.Seq[gitread.BlameLine]
	History      int
	ID           func(int) string
}

const suggestionLimit = 128

func (h SuggestionSource) Suggestions(field string, value func(string) string) []string {
	if field == "revision" {
		return nil
	} // The revision here is a content digest.
	kind := value("kind")
	d := Describe(kind)
	if d.usesMessage(value("scope")) {
		if id, ok := h.Message(); ok {
			return []string{id}
		}
		return nil
	}
	switch d.Source {
	case CommandResult:
		if id := h.Result(); id != "" {
			return []string{id}
		}
		return nil
	case Operation:
		return h.Operations(suggestionLimit)
	case Notification:
		out := make([]string, 0, h.Notices)
		for i := h.Notices - 1; i >= 0; i-- {
			out = append(out, h.Notice(i))
		}
		return out
	}
	if !d.target() {
		return nil
	}
	page, ok := h.Page(value("repository"), value("page"))
	if !ok {
		return nil
	}
	if d.Source == PublicNumber {
		if page.Numbers == nil {
			return nil
		}
		return page.Numbers(d.NumberKind, value("target"), suggestionLimit)
	}
	return page.suggestions(kind)
}
func (p PageChoices) suggestions(kind string) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(v string) {
		if v != "" && !seen[v] && len(out) < suggestionLimit {
			out = append(out, v)
			seen[v] = true
		}
	}
	d := Describe(kind)
	if d.metadata() {
		switch d.Source {
		case reference:
			for _, ref := range p.Refs {
				add(ref.Name)
			}
		case worktree:
			add(p.Worktree())
			for _, w := range p.Worktrees {
				add(w.Path)
			}
		case header:
			for _, v := range p.Headers() {
				if v.Kind == kind {
					add(v.Target)
				}
			}
		default:
			add(p.Path)
			for _, key := range p.Paths() {
				add(key)
			}
		}
		return out
	}
	switch d.Source {
	case codeBlock, diagram:
		isDiagram := d.Source == diagram
		for _, b := range p.Blocks(isDiagram) {
			if isDiagram || !b.Open {
				add(strconv.Itoa(b.Index))
			}
		}
	case condition:
		p.Conditions(add)
	case commit:
		if p.Blame {
			for line := range p.Lines() {
				add(line.OID)
				if len(out) == suggestionLimit {
					break
				}
			}
		} else {
			add(p.Commit)
			for i := range p.History {
				if len(out) == suggestionLimit {
					break
				}
				add(p.ID(i))
			}
		}
	}
	return out
}
