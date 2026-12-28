package palette

import (
	"fmt"
	"strconv"
	"strings"
	"xggit/internal/commandview"
	"xggit/internal/feature"
)

// LibraryDisplay supplies translations, current availability and the
// mounted source corresponding to the one editable draft.
type LibraryDisplay struct {
	Scene, QueryLifetime string
	NoRowHover           bool
	Text                 func(string) string
	Disabled             func(string) string
	Builtin              func(string) feature.CommandSpec
	Document             func(*Draft) commandview.Body
}

// ProjectLibrary uses one registry observation for rows, metadata and the
// current selection. Only the editable draft leaves the book, as a copy.
func (w Window) ProjectLibrary(values *commandview.Values, commands CommandList, display LibraryDisplay) *Draft {
	p, r := w.Library, &w.Book
	state, titles := w.Match(commands.Builtins, commands.Users, true)
	lib := libraryRows(p, state, titles, display)
	editing := r.Draft(r.Editing())
	if editing != nil {
		values.Definition.ID, values.Definition.Token = editing.ID, w.DraftToken(editing)
	}
	draft, entry := r.drafts[p.Selected()], r.entry(p.Selected())
	lib.User = draft != nil || entry != nil
	if draft != nil && r.Editing() == draft.ID {
		values.Source = display.Document(editing)
		w.describeEditor(values, editing, display)
	} else if !lib.Missing {
		if lib.User {
			w.describeUser(&lib, draft, entry, display)
		} else {
			describeBuiltin(&lib, editing, display.Builtin(p.Selected()), display.Text)
		}
	}
	values.Library = lib
	return editing
}

func libraryRows(p Library, state LibrarySummary, titles map[string]string, display LibraryDisplay) commandview.Library {
	t := display.Text
	lib := commandview.Library{RevealSerial: p.RevealSerial(), NoRowHover: display.NoRowHover, Scene: display.Scene, Token: state.Token, Open: p.Open(), Query: p.Query(), QueryLifetime: display.QueryLifetime, Kind: state.Kind, Source: state.Source, Selected: state.Selected, Missing: state.SelectedMissing, List: commandview.Reading{X: p.List().X, Y: p.List().Y, Version: p.ListVersion()}, Details: commandview.Reading{X: p.Details().X, Y: p.Details().Y, Version: p.DetailsVersion()}}
	lib.Kinds = make([]commandview.Choice, 0, 5)
	lib.Sources = make([]commandview.Choice, 0, 4)
	for _, kind := range []string{"all", "action", "query", "preset", "composite"} {
		lib.Kinds = append(lib.Kinds, commandview.Choice{ID: kind, Label: t(KindLabel(kind))})
	}
	for _, source := range []struct{ ID, Label string }{{"all", "全部来源"}, {"builtin", "内置"}, {"user", "用户"}, {"archived", "归档"}} {
		lib.Sources = append(lib.Sources, commandview.Choice{ID: source.ID, Label: t(source.Label)})
	}
	if len(state.Matching) > 0 {
		lib.Rows = make([]commandview.Row, 0, len(state.Matching))
	}
	for _, id := range state.Matching {
		title := titles[id]
		lib.Rows = append(lib.Rows, commandview.Row{ID: id, Title: title, Label: title + " · " + id})
	}
	return lib
}

func (w Window) describeEditor(values *commandview.Values, draft *Draft, display LibraryDisplay) {
	t := display.Text
	_, issues := w.Book.Check(draft, w.Registry)
	definition := commandview.Definition{ID: draft.ID, Token: w.DraftToken(draft), Visible: true, Folded: len(ReadingValue(draft.Reading).Folds) > 0, CanSave: len(issues) == 0 && w.Book.Dirty(draft) && w.Stored, RunDisabled: w.RunDisabled(draft, display.Disabled), Shortcut: w.ShortcutLabel(draft.ID)}
	source := Source(draft)
	for _, issue := range issues {
		offset := DiagnosticOffset(source, issue)
		nativeOffset := offset - strings.Count(source[:min(len(source), offset)], "\r\n")
		values.Source.Notes = append(values.Source.Notes, commandview.Note{Start: nativeOffset, End: min(len(values.Source.Text), nativeOffset+1), Message: w.IssueText(issue.Message), Source: "xggit"})
	}
	if len(issues) > 0 {
		issue := issues[0]
		offset := DiagnosticOffset(source, issue)
		definition.IssueLine = strings.Count(source[:min(len(source), offset)], "\n") + 1
		definition.Issue = fmt.Sprintf(t("第 %d 行：%s"), definition.IssueLine, w.IssueText(issue.Message))
	}
	values.Definition = definition
}

func (w Window) describeUser(lib *commandview.Library, draft *Draft, entry *Entry, display LibraryDisplay) {
	t, p, r := display.Text, w.Library, &w.Book
	disabled := display.Disabled(p.Selected())
	lib.Title, lib.Subtitle = p.Selected(), "preset"
	if entry != nil {
		lib.Title, lib.Subtitle = entry.Name, entry.Kind
	} else {
		lib.Title, lib.Subtitle = draft.Name, draft.Kind
	}
	lib.Subtitle = t("用户") + " · " + t(KindLabel(lib.Subtitle))
	lib.Shortcut = w.ShortcutLabel(p.Selected())
	lib.CanEdit, lib.CanCopy = entry == nil || entry.Record != nil, entry == nil || entry.Record != nil
	if entry != nil {
		if entry.Record != nil {
			lib.Revision = strconv.FormatUint(entry.Record.Revision, 10)
			lib.CanRestore = entry.Record.Archived
			lib.CanArchive = !entry.Record.Archived
			used := r.UsedBy(p.Selected())
			lib.ArchiveDisabled = len(used) > 0
			lib.Information = append(lib.Information, commandview.Line{Text: fmt.Sprintf(t("修订 %d"), entry.Record.Revision), Muted: true})
			for i, step := range entry.Record.Steps {
				lib.Information = append(lib.Information, commandview.Line{Text: fmt.Sprintf("%d. %s", i+1, step.Command), Font: "monospace"})
			}

			if len(used) > 0 {
				lib.Information = append(lib.Information, commandview.Line{Text: t("使用方"), Bold: true})
				for _, id := range used {
					label := id
					if e := r.entry(id); e != nil {
						label = e.Name
					}
					lib.Information = append(lib.Information, commandview.Line{Text: label})
				}
			}
		}
		for _, issue := range entry.Issues {
			lib.Information = append(lib.Information, commandview.Line{Text: w.IssueText(issue.Message), Warning: true})
		}
		if len(entry.Issues) == 0 {
			lib.Information = append(lib.Information, commandview.Line{Text: disabled, Warning: true})
		}
	}
	if r.Status() != "" {
		lib.Information = append(lib.Information, commandview.Line{Text: r.Status(), Warning: true})
	}
	lib.Disabled = disabled
	lib.CanOpen = lib.Disabled == ""
}

func describeBuiltin(lib *commandview.Library, editing *Draft, spec feature.CommandSpec, t func(string) string) {
	lib.Title, lib.Subtitle = spec.Title, spec.ID
	lib.Metadata = t("内置") + " · " + t(KindLabel(spec.Definition.Kind)) + fmt.Sprintf(" · v%d", spec.Definition.Version)
	lib.CanInsert = editing != nil
	if lib.CanInsert {
		lib.InsertTarget = editing.Name
		if strings.TrimSpace(lib.InsertTarget) == "" {
			lib.InsertTarget = t("当前草稿")
		}
	}
	lib.CanOpen = true
	if spec.Disabled != "" {
		lib.Information = append(lib.Information, commandview.Line{Text: spec.Disabled, Warning: true})
	}
	context := "无固定上下文要求"
	if spec.Definition.Context.Page {
		context = "需要活动页面"
	} else if spec.Definition.Context.Repository {
		context = "需要活动仓库"
	}
	lib.Information = append(lib.Information, commandview.Line{Text: t(context), Muted: true})
	policy := "不提供专属撤销"
	if spec.Definition.Undo.Mode == "state" {
		policy = "可撤销状态变化"
	}
	lib.Information = append(lib.Information, commandview.Line{Text: t(policy), Bold: true, Size: 12})
	if spec.Definition.Undo.Condition != "" {
		lib.Information = append(lib.Information, commandview.Line{Text: spec.Definition.Undo.Condition})
	}
	if len(spec.Parameters) == 0 {
		lib.Information = append(lib.Information, commandview.Line{Text: t("无需参数"), Muted: true, Size: 12})
	} else {
		lib.Information = append(lib.Information, commandview.Line{Text: t("参数"), Bold: true, Size: 12})
		lib.Information = append(lib.Information, ParameterInformation(spec.Parameters, 0)...)
	}
}
