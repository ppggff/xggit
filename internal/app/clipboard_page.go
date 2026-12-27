package app

// Cross-feature coordination. Expose only the admitted page to metadata and text selection.

import (
	"fmt"
	"strings"
	"xggit/internal/feature/clipboard"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/searchterm"
)

type clipboardPage struct {
	a     *App
	owner *session
	page  *page
}

func (v clipboardPage) Number(kind, target string) (uint64, bool) {
	if v.a.collaboration.store == nil {
		return 0, false
	}
	return v.a.collaboration.store.PublicNumber(v.a.collaborationSpace(v.owner), kind, target), true
}
func (v clipboardPage) Commit(target string, parent bool) (gitread.Commit, bool) {
	p := v.page
	if p.kind == pagekind.Blame && target != "" {
		return clipboard.Blame(p.blame.All(), target), true
	}
	return clipboard.Commit(p.commit, p.timeline.All(), p.comparisonCommit, target, parent), false
}
func (v clipboardPage) Short(oid string) string { return v.a.short(oid) }
func (v clipboardPage) Markdown() (string, bool) {
	if v.page.fileBody.Outline() == nil || v.page.md == nil {
		return "", false
	}
	return v.page.fileBody.Text(), true
}
func (v clipboardPage) File() (string, string) { return v.page.currentPath, v.page.sourceRev }
func (v clipboardPage) Metadata(kind, target string) (string, error) {
	return v.a.copyMetadata(v.owner, v.page, kind, target)
}
func (v clipboardPage) Condition(target string) (string, error) {
	p := v.page
	if target == "expression" || target == "locate-expression" {
		terms := p.timeline.Terms()
		if target == "locate-expression" {
			terms = searchterm.Of(p.timeline.Find())
		}
		if len(terms) == 0 {
			return "", fmt.Errorf("没有可复制的条件")
		}
		return searchterm.Format(terms), nil
	}
	for _, c := range historyConditions(p, v.a.prefs.Language) {
		if c.Key == target {
			text := c.Label
			if strings.HasPrefix(target, "include:") || strings.HasPrefix(target, "hide:") {
				_, text, _ = strings.Cut(target, ":")
			}
			if text != "" {
				return text, nil
			}
			break
		}
	}
	return "", fmt.Errorf("历史条件已变化")
}
func (v clipboardPage) Artifact() (string, string, bool) {
	p := v.page
	if p.kind != pagekind.Artifact || !p.hasSource() || p.fileJob.Busy {
		return "", "", false
	}
	return p.id, p.fileBody.Text(), true
}
func (v clipboardPage) Tag(object bool) (string, string, error) {
	t := v.page.tagContent
	id := t.TargetID
	if object {
		id = t.TagID
	}
	text, err := id()
	if err != nil {
		return "", "", err
	}
	return t.Info().Name, text, nil
}
func (v clipboardPage) Module() *gitread.SubmoduleInfo { return v.page.fileBody.Module() }
