// Native mount. Bind window observations and editor lifetimes to the command controls.
package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/sequence"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commanddefs"
	"xggit/internal/commandview"
	"xggit/internal/feature/keyboard"

	"github.com/egoist/mygo/ui"
)

type commandFrame struct {
	model          commandview.Snapshot
	run            string
	library        bool
	session        uint64
	store          *commanddefs.Store
	draft          *definitionDraft
	source, output *commandText
	execute        UICommandRequest
}

func (a *App) commandPanelScene() string {
	return fmt.Sprintf("%s:command-panel:%d", a.commandRun(), a.commands.panel.Session())
}
func (a *App) commandLibraryScene() string {
	return fmt.Sprintf("%s:command-library:%d:%p", a.commandRun(), a.commands.library.Session(), a.commands.definitions.store)
}
func (a *App) commandPanelProjectionToken() string {
	token, _ := a.commandPanelObservation()
	return token
}

func (a *App) commandPanelObservation() (string, commandObservation) {
	p := &a.commands.panel
	source := ""
	if s := a.current(); s != nil {
		source = fmt.Sprintf("%p:%d", s, s.commandEpoch)
		if page := s.current(); page != nil {
			source += fmt.Sprintf("/%s:%d:%p", page.id, page.commandInstance, page)
		}
	}
	run, form, result := a.commandRun(), a.commandFormState().Token, p.OutputKey()+":"+p.result.Status
	context, choices := a.commandExecutionContext()
	return cmdkernel.Key(struct {
		Run, Form, Result, Source, Context string
		Session                            uint64
	}{run, form, result, source, context, p.Session()}), choices
}
func commandReaderFieldKey(args cmdexec.Args, kind string) string {
	return "reader/" + cmdkernel.Key(struct{ Scope, Repository, Page, Source, Side, Kind string }{args.Scope, args.Repository, args.Page, args.Source, args.Target, kind})
}
func (a *App) projectCommandBody(c *ui.Context, ed *commandText, args cmdexec.Args, readingVersion, focus, reset uint64, reveal bool) commandview.Body {
	if ed == nil || ed.index == nil {
		return commandview.Body{}
	}
	mount, err := a.readerMount(args)
	if err != nil || mount.document != ed {
		return commandview.Body{}
	}
	body := commandview.Body{WrapOutput: a.prefs.CommandOutputWrap, Identity: mount.identity, Lifetime: mount.lifetime, Source: mount.args.Source, Text: ed.index.String(), Label: localize(c.Locale(), "命令结果 JSON"), FontFamily: "monospace", FontSize: 11, TabSize: a.prefs.TabSize, ReadingVersion: readingVersion, ResetSerial: reset, Loaded: true, ReadOnly: args.Scope == "command-output", Reading: mount.reading, Theme: *a.colors.Code(c.Theme()), BodyFocusSerial: focus, Reveal: reveal}
	body.FindKey, body.GoToKey = commandReaderFieldKey(mount.args, "find"), commandReaderFieldKey(mount.args, "goto")
	if a.readerFocus.Token == body.Identity {
		body.FocusKind, body.FocusSerial = a.readerFocus.Kind, a.readerFocus.Serial
	}
	if !body.ReadOnly {
		body.Label = localize(c.Locale(), "命令定义 JSON")
		body.FontFamily, body.FontSize = a.prefs.Font, a.prefs.FontSize
	}
	return body
}
func (a *App) commandProjection(c *ui.Context, library bool) commandFrame {
	f := commandFrame{run: a.commandRun(), library: library, store: a.commands.definitions.store}
	t := func(key string) string { return localize(c.Locale(), key) }
	values := commandview.Values{}
	paint := a.paint(c)
	values.Style = commandview.Style{MenuDecorated: paint.Decorated("action.border"), InputDecorated: paint.Decorated("input.border"), PrimaryDecorated: paint.Decorated("primary"), MenuBorder: paint.Widget("action.border"), InputBorder: paint.Widget("input.border"), PrimaryBackground: paint.Widget("primary.background"), PrimaryHover: paint.Widget("primary.hover"), PrimaryPressed: paint.Widget("primary.pressed"), PrimaryText: paint.Widget("primary.text")}
	if library {
		f.session = a.commands.library.Session()
		a.projectCommandLibrary(c, &f, &values)
	} else {
		f.session = a.commands.panel.Session()
		a.projectCommandPanel(c, &f, &values)
	}
	if library {
		for id, ed := range a.commands.definitions.texts {
			if a.commands.definitions.HasDraft(id) && ed != nil && ed.index != nil {
				values.LiveBodies = append(values.LiveBodies, fmt.Sprintf("%s:definition:%s", a.commandRun(), ed.lifetime))
			}
		}
	} else if f.output != nil {
		values.LiveBodies = []string{fmt.Sprintf("%s:command-output:%s", a.commandRun(), f.output.lifetime)}
	}
	icons := []commandview.Icon{}
	for _, name := range []string{"toc", "copy", "close", "plus", "search", "code", "collapse", "expand", "run", "up", "down"} {
		color := paint.Control(name)
		icons = append(icons, commandview.Icon{Name: name, Image: appIcons[name], Color: color})
	}
	labels := map[string]string{}
	for _, key := range []string{"定位", "新建", "插入模板", "插入", "当前草稿", "当前命令不在筛选结果中", "命令与状态", "命令库", "查询 UI 状态", "复制命令结果", "关闭", "选择命令", "选择", "执行命令", "取消组合运行", "显示完整结果", "收起结果", "新建用户命令", "关闭命令库", "搜索命令名称或 ID…", "搜索命令", "清除命令搜索", "命令类型", "命令来源", "没有匹配的命令", "所选命令已不可用", "插入到当前定义", "复制为用户预设", "恢复定义", "编辑", "复制定义", "归档定义", "打开参数表单", "在定义中查找", "格式化 JSON", "折叠定义", "展开定义", "插入命令模板", "保存定义", "丢弃草稿", "运行已保存定义", "正则无效", "正则无效 · 缺少 ]", "没有匹配", "查找文本", "关闭文件内查找", "区分大小写", "全词匹配", "正则表达式", "仅选中范围", "上一个匹配", "下一个匹配", "当前 %d 行 · %d 列   共 %d 行", "请输入有效位置（1–%d 行）", "跳转到行", "关闭文件跳行"} {
		labels[key] = t(key)
	}
	f.model = commandview.New(values, icons, labels)
	return f
}
func (a *App) projectCommandPanel(c *ui.Context, f *commandFrame, values *commandview.Values) {
	p := &a.commands.panel
	t := func(key string) string { return localize(c.Locale(), key) }

	token, choices := a.commandPanelObservation()
	v := commandview.Panel{Scene: a.commandPanelScene(), Token: token, CommandID: p.ID(), Open: p.Open(), Running: p.result.Status == "accepted", HasResult: p.JSON() != "", Caption: a.commandResultCaption(p.result), OutputLimited: p.Limited(), OutputExpanded: p.Expanded(), OutputToken: a.commandOutputToken(), Reading: commandview.Reading{X: p.Scroll().X, Y: p.Scroll().Y, Version: p.ReadingVersion()}}
	if p.result.CommandID == "" {
		v.Caption = ""
	}
	if p.result.Error != nil {
		v.Error = p.result.Error.Message
	}
	v.Scope = t("应用")
	if s := a.current(); s != nil {
		v.Scope = repoName(s) + " · " + s.repo.Path
		if page := s.current(); page != nil {
			v.Scope += " · " + a.pageTitle(page)
		}
	}
	v.Commands = make([]commandview.Choice, 0, choices.count())
	for i := range choices.count() {
		id, title, disabled := choices.choice(i)
		label := title + " · " + id
		if disabled != "" {
			label += " · " + disabled
		}
		v.Commands = append(v.Commands, commandview.Choice{ID: id, Label: label})
	}
	d, ok := a.formDefinition(p.ID())
	if !ok {
		v.CommandLabel, v.Disabled = p.ID(), t("所选命令已不可用")
	} else {
		v.CommandLabel = t(d.Title) + " · " + p.ID()
		v.Disabled = a.commandFormDisabled(d)
		form := commandFormFor(p.ID())
		fields := p.Values()
		for _, param := range d.Parameters {
			if !form.shows(a, param.Name, fields) {
				continue
			}
			field := commandview.Field{Name: param.Name, Kind: param.Type, Label: t(param.Title), Title: t(param.Title), Value: p.Value(param.Name), Lifetime: a.textLifetime("commands/argument/" + param.Name)}
			if param.Required {
				field.Title += " *"
			}
			if form.extraChoice != nil {
				if label := form.extraChoice(param.Name); label != "" {
					field.Choices = append(field.Choices, commandview.Choice{ID: "", Label: t(label)})
				}
			}
			for _, choice := range param.Enum {
				field.Choices = append(field.Choices, commandview.Choice{ID: choice, Label: palette.EnumLabel(choice, c.Locale(), localize)})
			}
			for _, suggestion := range a.commandSuggestions(p.ID(), param.Name) {
				field.Suggestions = append(field.Suggestions, commandview.Choice{ID: suggestion, Label: a.commandSuggestionLabel(p.ID(), suggestion)})
			}
			v.Fields = append(v.Fields, field)
		}
		expected := a.uiStateToken()
		f.execute = UICommandRequest{Version: UICommandSchema, ID: p.ID(), Arguments: a.panelCommandArguments(d), Expected: &expected, Source: "console"}
	}
	if run, ok := a.sequenceResult(p.result.RequestID); ok {
		v.Sequence = fmt.Sprintf(t("%s · %d / %d"), t(sequence.StatusLabel(run.Status)), run.Completed, run.Total)
		v.SequenceID, v.SequenceRunning = run.RequestID, run.Status == "accepted"
		v.CurrentStep = a.sequenceCurrentStep(run)
	}
	if p.Limited() && !p.Expanded() {
		v.OutputHint = fmt.Sprintf(t("结果较大，仅预览前 %d KiB；复制命令结果可获取完整 JSON（%d 字节）"), palette.PreviewBytes/1024, len(p.JSON()))
	}
	f.output = p.output
	values.Panel = v
	values.Output = a.projectCommandBody(c, p.output, cmdexec.Args{Scope: "command-output", Target: "source"}, p.ReadingVersion(), p.FocusSerial(), 0, p.Reveal())
}
func (a *App) projectCommandLibrary(c *ui.Context, f *commandFrame, values *commandview.Values) {
	p, r := a.commands.library, &a.commands.definitions
	t := func(key string) string { return localize(c.Locale(), key) }
	state, titles := a.matchCommandLibrary(a.commandObservationSpecs(), true)
	lib := commandview.Library{RevealSerial: p.RevealSerial(), NoRowHover: a.prefs.NoListHover("command-library"), Scene: a.commandLibraryScene(), Token: state.Token, Open: p.Open(), Query: p.Query(), QueryLifetime: a.textLifetime("command-library/query"), Kind: state.Kind, Source: state.Source, Selected: state.Selected, Missing: state.SelectedMissing, List: commandview.Reading{X: p.List().X, Y: p.List().Y, Version: p.ListVersion()}, Details: commandview.Reading{X: p.Details().X, Y: p.Details().Y, Version: p.DetailsVersion()}}
	for _, kind := range []string{"all", "action", "query", "preset", "composite"} {
		lib.Kinds = append(lib.Kinds, commandview.Choice{ID: kind, Label: t(palette.KindLabel(kind))})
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
	f.draft = r.Draft(r.Editing())
	if f.draft != nil {
		values.Definition.ID, values.Definition.Token = f.draft.ID, a.definitionDraftToken(f.draft)
	}
	draft, entry := r.Draft(p.Selected()), r.Entry(p.Selected())
	lib.User = draft != nil || entry != nil
	if draft != nil && r.Editing() == draft.ID {
		ed := a.definitionText(draft)
		f.source = ed
		_, issues := a.checkDefinitionDraft(draft)
		definition := commandview.Definition{ID: draft.ID, Token: a.definitionDraftToken(draft), Visible: true, Folded: len(palette.ReadingValue(draft.Reading).Folds) > 0, CanSave: len(issues) == 0 && a.definitionDirty(draft) && r.store != nil, RunDisabled: a.definitionRunDisabled(draft), Shortcut: a.savedDefinitionShortcut(draft.ID)}
		values.Source = a.projectCommandBody(c, ed, cmdexec.Args{Scope: "definition", Source: draft.ID, Target: "source"}, draft.ReaderEpoch(), draft.FocusSerial(), draft.RejectSerial(), draft.Reveal())
		source := palette.Source(draft)
		for _, issue := range issues {
			offset := palette.DiagnosticOffset(source, issue)
			nativeOffset := offset - strings.Count(source[:min(len(source), offset)], "\r\n")
			values.Source.Notes = append(values.Source.Notes, commandview.Note{Start: nativeOffset, End: min(len(values.Source.Text), nativeOffset+1), Message: a.definitionIssueText(issue.Message), Source: "xggit"})
		}
		if len(issues) > 0 {
			issue := issues[0]
			offset := palette.DiagnosticOffset(source, issue)
			definition.IssueLine = strings.Count(source[:min(len(source), offset)], "\n") + 1
			definition.Issue = fmt.Sprintf(t("第 %d 行：%s"), definition.IssueLine, a.definitionIssueText(issue.Message))
		}
		values.Definition = definition
	} else if !lib.Missing {
		if lib.User {
			lib.Title, lib.Subtitle = p.Selected(), "preset"
			if entry != nil {
				lib.Title, lib.Subtitle = entry.Name, entry.Kind
			} else {
				lib.Title, lib.Subtitle = draft.Name, draft.Kind
			}
			lib.Subtitle = t("用户") + " · " + t(palette.KindLabel(lib.Subtitle))
			lib.Shortcut = a.savedDefinitionShortcut(p.Selected())
			lib.CanEdit, lib.CanCopy = entry == nil || entry.Record != nil, entry == nil || entry.Record != nil
			if entry != nil {
				if entry.Record != nil {
					lib.Revision = strconv.FormatUint(entry.Record.Revision, 10)
					lib.CanRestore = entry.Record.Archived
					lib.CanArchive = !entry.Record.Archived
					lib.ArchiveDisabled = len(r.UsedBy(p.Selected())) > 0
					lib.Information = append(lib.Information, commandview.Line{Text: fmt.Sprintf(t("修订 %d"), entry.Record.Revision), Muted: true})
					for i, step := range entry.Record.Steps {
						lib.Information = append(lib.Information, commandview.Line{Text: fmt.Sprintf("%d. %s", i+1, step.Command), Font: "monospace"})
					}
					used := r.UsedBy(p.Selected())
					if len(used) > 0 {
						lib.Information = append(lib.Information, commandview.Line{Text: t("使用方"), Bold: true})
						for _, id := range used {
							label := id
							if e := r.Entry(id); e != nil {
								label = e.Name
							}
							lib.Information = append(lib.Information, commandview.Line{Text: label})
						}
					}
				}
				for _, issue := range entry.Issues {
					lib.Information = append(lib.Information, commandview.Line{Text: a.definitionIssueText(issue.Message), Warning: true})
				}
				if len(entry.Issues) == 0 {
					lib.Information = append(lib.Information, commandview.Line{Text: a.sequenceDisabled(p.Selected()), Warning: true})
				}
			}
			if r.Status() != "" {
				lib.Information = append(lib.Information, commandview.Line{Text: r.Status(), Warning: true})
			}
			lib.Disabled = a.sequenceDisabled(p.Selected())
			lib.CanOpen = lib.Disabled == ""
		} else {
			var spec UICommandSpec
			if d, ok := findCommand(p.Selected()); ok {
				spec = a.builtinCommandSpec(d)
			}
			lib.Title, lib.Subtitle = spec.Title, spec.ID
			lib.Metadata = t("内置") + " · " + t(palette.KindLabel(spec.Definition.Kind)) + fmt.Sprintf(" · v%d", spec.Definition.Version)
			lib.CanInsert = f.draft != nil
			if lib.CanInsert {
				lib.InsertTarget = f.draft.Name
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
				lib.Information = append(lib.Information, palette.ParameterInformation(spec.Parameters, 0)...)
			}
		}
	}
	values.Library = lib
}

// Command parameters may target any domain. Bind pending Execute gestures to
// the original semantic context; native focus and the query output itself are
// presentation observations, not a new execution target.
func (a *App) commandExecutionContext() (string, commandObservation) {
	// All target-sensitive values remain in the observation. Query and
	// selection hashes stand in for the same potentially large collections.
	observed := a.observeState(observeForPanel)
	state := &observed.State
	state.Token = cmdkernel.StateToken{}
	state.Focus = keyboard.Summary{}
	state.Error = ""
	state.CommandOutput = UICommandOutputState{}
	state.Readers = slices.DeleteFunc(slices.Clone(state.Readers), func(reader UIReaderState) bool { return reader.Scope == "command-output" })
	state.Operations = a.operations.Choices(state.Operations)
	return cmdkernel.Key(observed), commandObservation{builtins: observed.Builtins, users: state.Commands}
}
