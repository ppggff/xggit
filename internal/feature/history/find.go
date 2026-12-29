package history

import (
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/listfind"
	"xggit/internal/searchterm"
	"xggit/internal/workspacesnapshot"
)

// FindChange is a detached proposal. Only a successful publication may
// revoke the previous scan or transfer focus to the editor.
type FindChange struct {
	Next                                                   workspacesnapshot.AppListFind
	After                                                  feature.PresentationSummary
	Row                                                    int
	Reset, DropMove, FocusText, ClearTerms, ReadingChanged bool
}

func FindSummary(find workspacesnapshot.AppListFind, serial uint64) feature.PresentationSummary {
	v := feature.TextPresentation("history-find", "query", find.Query)
	v.Visible, v.Revision, v.Serial, v.Value = find.Enabled, find.Current, serial, cmdkernel.Key(find)
	return v
}
func (p Plan) LocateAction(local bool) bool {
	return !local && (p.Direction != "" || p.Mode == "cancel" || p.Mode == "retry")
}
func (p Plan) ValidateAction() error {
	if p.Query != nil || p.Kind != "" || p.Regexp != nil || p.Target != "" || p.Direction != "" && p.Mode != "" && p.Mode != "step" {
		return &feature.Rejection{Code: "invalid_arguments", Message: "请单独提交定位操作"}
	}
	return nil
}
func PrepareFind(old workspacesnapshot.AppListFind, args Plan, local bool, localRows FindResult, serial uint64) (change FindChange, err error) {
	next, row := old, -1
	switch {
	case !local && args.Scope == "effective":
		terms, e := searchterm.Resolve(old)
		if e != nil {
			err = &feature.Rejection{Code: "invalid_arguments", Message: "请先补全定位表达式"}
			return
		}
		terms, err = EditEffectiveTerms(terms, args)
		if err != nil {
			return
		}
		next = workspacesnapshot.AppListFind{Enabled: true, Pinned: gitread.EncodeTerms(terms)}
	case !local && (args.Mode == "set" && args.Query != nil || args.Mode == "clear" && args.Query == nil):
		next = workspacesnapshot.AppListFind{Enabled: true}
		if args.Query != nil {
			next.Query = *args.Query
			// A literal supplied by automation can look like an expression to the editor.
			if searchterm.IsExpression("", next.Query, false) {
				next.Pinned = gitread.EncodeTerms([]gitread.HistoryTerm{{Kind: "提交", Text: next.Query}})
				next.Query = ""
			}
		}
	case !local && old.Enabled && args.Mode == "discard":
		next.Query, next.Editing, next.Current = "", "", ""
	case !local && (old.Enabled || args.Mode == "expression" && args.Query != nil) && (args.Mode == "group" || args.Mode == "ungroup" || args.Mode == "negate-group" || args.Mode == "remove-group" || args.Mode == "expression" || args.Mode == "pin" || args.Mode == "edit" || args.Mode == "join" || args.Mode == "remove" || args.Mode == "exclude"):
		terms, e := gitread.DecodeTerms(old.Pinned)
		if e != nil {
			err = e
			return
		}
		if args.Mode == "edit" {
			i, e := searchterm.Index(args.Target, len(terms))
			if e != nil {
				err = e
				return
			}
			term := terms[i]
			next.Query, next.Kind, next.Regexp, next.Editing = term.Text, searchterm.KindID(term.Kind), term.Regexp, args.Target
		} else {
			originalCount := len(terms)
			mode, target := args.Mode, args.Target
			if mode == "pin" && old.Editing != "" {
				mode, target = "replace", old.Editing
			}
			kind := searchterm.Kind(old.Kind)
			if kind == "" {
				kind = "提交"
			}
			if mode == "expression" {
				text := old.Query
				if args.Query != nil {
					text = *args.Query
				}
				next.Enabled = true
				terms, err = searchterm.Parse(text, nil)
			} else if mode == "pin" && searchterm.IsExpression(old.Kind, old.Query, old.Regexp) {
				terms, err = searchterm.Parse(old.Query, terms)
			} else {
				terms, err = searchterm.Change(terms, mode, target, args.Join, gitread.HistoryTerm{Kind: kind, Text: old.Query, Regexp: old.Regexp})
			}
			if err != nil {
				return
			}
			next.Pinned = gitread.EncodeTerms(terms)
			if args.Mode == "pin" || args.Mode == "expression" {
				next.Query, next.Kind, next.Regexp, next.Editing = "", "", false, ""
			} else if len(terms) < originalCount {
				searchterm.MoveEditing(&next, target, originalCount-len(terms))
			}
		}
		next.Current = ""
	case !local && (old.Enabled || args.Mode == "locate") && (args.Kind != "" || args.Regexp != nil):
		next.Enabled = true
		if args.Kind != "" {
			next.Kind = args.Kind
			if args.Kind == "date" || args.Kind == "path" {
				next.Regexp = false
			}
		}
		if args.Regexp != nil {
			next.Regexp = *args.Regexp
		}
		if args.Query != nil {
			next.Query = *args.Query
		}
		next.Current = ""

	case args.Query != nil && args.Direction == "" && (args.Mode == "locate" || args.Mode == "" && (old.Enabled || local) || local && args.Mode == "filter"):
		next.Enabled = args.Mode == "locate" || args.Mode == "" && old.Enabled
		if next.Query != *args.Query {
			next.Query, next.Current = *args.Query, ""
		}
	case (args.Mode == "locate" || args.Mode == "filter") && args.Query == nil && args.Direction == "":
		next.Enabled = args.Mode == "locate"
	case local && args.Direction != "" && args.Mode == "" && args.Query == nil:
		hits := localRows.hits
		hit := listfind.Step(hits, old.Current, args.Direction)
		next.Current, row = hit.ID, hit.Row
		if !old.Enabled && row >= 0 {
			row, _ = listfind.Count(hits, next.Current)
			row--
		}
	default:
		err = fmt.Errorf("请指定搜索模式、定位词或移动方向")
		return
	}
	next.PreviousTerms = ""
	if !local {
		prior, _ := searchterm.Resolve(old)
		previous := gitread.EncodeTerms(prior)
		updated, parseErr := searchterm.Resolve(next)
		invalid := parseErr != nil
		if invalid && old.Pinned == next.Pinned {
			next.PreviousTerms = previous
			next.Current = old.Current
			updated, _ = searchterm.Resolve(next)
		}
		change.Reset = old.Enabled != next.Enabled || previous != gitread.EncodeTerms(updated)
		change.DropMove = !change.Reset && invalid
		change.FocusText = args.Mode == "edit"
	}
	change.Next, change.Row = next, row
	change.ReadingChanged = local && (next.Enabled != old.Enabled || !next.Enabled && next.Query != old.Query)
	change.ClearTerms = old.Pinned != next.Pinned || old.Enabled != next.Enabled
	change.After = FindSummary(next, serial)
	if row >= 0 {
		change.After.Serial++
	}
	return
}

func (v Plan) CheckFind(table bool, status func() FilterStatus) error {
	if !table {
		return fmt.Errorf("当前页面没有历史列表")
	}
	if err := v.ValidateEdit(); err != nil {
		return err
	}
	return status().CheckEdit()
}
func (v Plan) FindRows(local bool, rows func() FindResult) FindResult {
	if local && v.Direction != "" && v.Mode == "" && v.Query == nil {
		return rows()
	}
	return FindResult{}
}
func (v FindChange) ChangesInput(old workspacesnapshot.AppListFind) bool { return old != v.Next }

// FindUpdate contains only consequences of an accepted change. A local
// comparison never cancels the main history's scan or takes its focus.
type FindUpdate struct {
	Input, Reading, Reset, DropMove, FocusText bool
	local, clearTerms                          bool
	next                                       workspacesnapshot.AppListFind
}

func (c FindChange) Update(old workspacesnapshot.AppListFind, local bool) FindUpdate {
	u := FindUpdate{Input: c.ChangesInput(old), Reading: c.ReadingChanged, local: local, clearTerms: c.ClearTerms, next: c.Next}
	if !local {
		u.Reset, u.DropMove, u.FocusText = c.Reset, !c.Reset && c.DropMove, c.FocusText
	}
	return u
}
func (s State) ApplyFind(u FindUpdate) State {
	if !u.local {
		s = s.WithFind(u.next)
	}
	if u.clearTerms {
		s = s.WithTermSelection(Terms{})
	}
	if u.FocusText {
		s = s.WithConditionFocus("text")
	}
	return s
}
