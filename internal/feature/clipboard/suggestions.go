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
	if value("scope") == "message-panel" {
		if id, ok := h.Message(); ok {
			return []string{id}
		}
		return nil
	}
	kind := value("kind")
	switch kind {
	case "command-result":
		if id := h.Result(); id != "" {
			return []string{id}
		}
		return nil
	case "operation":
		return h.Operations(suggestionLimit)
	case "notification":
		out := make([]string, 0, h.Notices)
		for i := h.Notices - 1; i >= 0; i-- {
			out = append(out, h.Notice(i))
		}
		return out
	}
	page, ok := h.Page(value("repository"), value("page"))
	if !ok {
		return nil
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
	if MetadataKind(kind) {
		switch kind {
		case "ref-name", "ref-full":
			for _, ref := range p.Refs {
				add(ref.Name)
			}
		case "worktree-path":
			add(p.Worktree())
			for _, w := range p.Worktrees {
				add(w.Path)
			}
		case "hunk-header", "hunk-section":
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
	switch kind {
	case "markdown-code", "diagram":
		diagram := kind == "diagram"
		for _, b := range p.Blocks(diagram) {
			if diagram || !b.Open {
				add(strconv.Itoa(b.Index))
			}
		}
	case "condition":
		p.Conditions(add)
	default:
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
