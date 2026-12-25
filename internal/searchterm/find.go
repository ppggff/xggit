package searchterm

import (
	"strconv"
	"strings"
	"xggit/internal/gitread"
	"xggit/internal/workspacesnapshot"
)

// MoveEditing keeps the find bar on the condition it edits when others were
// removed. Every valid target starts with the first index that was removed.
func MoveEditing(find *workspacesnapshot.AppListFind, target string, removed int) {
	if find.Editing == "" {
		return
	}
	start, _, _ := strings.Cut(target, ":")
	first, _ := strconv.Atoi(start)
	index, _ := strconv.Atoi(find.Editing)
	switch {
	case index >= first+removed:
		find.Editing = strconv.Itoa(index - removed)
	case index >= first:
		find.Editing, find.Query, find.Kind, find.Regexp = "", "", "", false
	}
}

func draftTerms(find workspacesnapshot.AppListFind, terms []gitread.HistoryTerm) ([]gitread.HistoryTerm, error) {
	if IsExpression(find.Kind, find.Query, find.Regexp) && find.Editing == "" {
		return Parse(find.Query, terms)
	}
	if strings.TrimSpace(find.Query) != "" {
		kind := Kind(find.Kind)
		if kind == "" {
			kind = "提交"
		}
		t := gitread.HistoryTerm{Kind: kind, Text: find.Query, Regexp: find.Regexp}
		if i, err := Index(find.Editing, len(terms)); err == nil {
			terms[i] = replacementTerm(terms[i], t)
		} else {
			return Append(terms, []gitread.HistoryTerm{t}, false)
		}
	}
	return terms, nil
}

// Resolve returns the find bar's conditions. With an unfinished draft they are
// the last usable ones, and the error forbids moving or retrying with them.
func Resolve(find workspacesnapshot.AppListFind) ([]gitread.HistoryTerm, error) {
	terms, _ := gitread.DecodeTerms(find.Pinned)
	ready, err := draftTerms(find, terms)
	if err == nil {
		return ready, nil
	}
	if find.PreviousTerms != "" {
		terms, _ = gitread.DecodeTerms(find.PreviousTerms)
	}
	return terms, err
}

// Of is Resolve for display, which has no use for the error.
func Of(find workspacesnapshot.AppListFind) []gitread.HistoryTerm {
	terms, _ := Resolve(find)
	return terms
}
