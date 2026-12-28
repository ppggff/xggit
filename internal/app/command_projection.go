package app

// Native mount. Build the current command and library frames with their scene and observation
// tokens.

import (
	"fmt"
	"xggit/internal/feature/body"
	"xggit/internal/feature/palette"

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
	return fmt.Sprintf("%s:command-panel:%d", a.commandRun(), a.commandPanel.Session())
}
func (a *App) commandLibraryScene() string {
	return fmt.Sprintf("%s:command-library:%d:%p", a.commandRun(), a.commandLibrary.Session(), a.commandBook.store)
}
func (a *App) commandPanelProjectionToken() string {
	token, _ := a.commandPanelObservation()
	return token
}

func (a *App) commandPanelObservation() (string, commandObservation) {
	p := &a.commandPanel
	source := ""
	if s := a.current(); s != nil {
		source = fmt.Sprintf("%p:%d", s, s.commandEpoch)
		if page := s.current(); page != nil {
			source += fmt.Sprintf("/%s:%d:%p", page.ID(), page.commandInstance, page)
		}
	}
	run, form, result := a.commandRun(), a.commandFormState().Token, p.OutputKey()+":"+p.result.Status
	context, choices := a.commandExecutionContext()
	return palette.PanelToken(run, form, result, source, context, p.Session()), choices
}
func (a *App) projectCommandBody(c *ui.Context, ed *commandText, args readerInput, readingVersion, focus, reset uint64, reveal bool) commandview.Body {
	if ed == nil || ed.index == nil {
		return commandview.Body{}
	}
	mount, err := a.readerMount(args)
	if err != nil || mount.document != ed {
		return commandview.Body{}
	}
	d := palette.ReaderDisplay{
		Scope: mount.args.Scope, Repository: mount.args.Repository, Page: mount.args.Page, Source: mount.args.Source, Side: mount.args.Target,
		FocusToken: a.readerFocus.Token, FocusKind: a.readerFocus.Kind, FocusSerial: a.readerFocus.Serial,
		Family: a.prefs.Font, Size: a.prefs.FontSize,
	}
	return d.Describe(commandview.Body{WrapOutput: a.prefs.CommandOutputWrap, Identity: mount.identity, Lifetime: mount.lifetime,
		Text: ed.index.String(), TabSize: a.prefs.TabSize, ReadingVersion: readingVersion, ResetSerial: reset, Loaded: true,
		Reading: mount.reading, Theme: *a.colors.Code(c.Theme()), BodyFocusSerial: focus, Reveal: reveal}, func(key string) string { return localize(c.Locale(), key) })
}
func (a *App) commandProjection(c *ui.Context, library bool) commandFrame {
	f := commandFrame{run: a.commandRun(), library: library, store: a.commandBook.store}
	t := func(key string) string { return localize(c.Locale(), key) }
	values := commandview.Values{}
	paint := a.paint(c)
	values.Style = commandview.Style{MenuDecorated: paint.Decorated("action.border"), InputDecorated: paint.Decorated("input.border"), PrimaryDecorated: paint.Decorated("primary"), MenuBorder: paint.Widget("action.border"), InputBorder: paint.Widget("input.border"), PrimaryBackground: paint.Widget("primary.background"), PrimaryHover: paint.Widget("primary.hover"), PrimaryPressed: paint.Widget("primary.pressed"), PrimaryText: paint.Widget("primary.text")}
	if library {
		f.session = a.commandLibrary.Session()
		a.projectCommandLibrary(c, &f, &values)
	} else {
		f.session = a.commandPanel.Session()
		a.projectCommandPanel(c, &f, &values)
	}
	if library {
		for id, ed := range a.commandBook.texts {
			if a.commandBook.HasDraft(id) && ed != nil && ed.index != nil {
				values.LiveBodies = append(values.LiveBodies, fmt.Sprintf("%s:definition:%s", a.commandRun(), ed.lifetime))
			}
		}
	} else if f.output != nil {
		values.LiveBodies = []string{fmt.Sprintf("%s:command-output:%s", a.commandRun(), f.output.lifetime)}
	}
	icons := []commandview.Icon{}
	for _, name := range palette.IconNames() {
		color := paint.Control(name)
		icons = append(icons, commandview.Icon{Name: name, Image: appIcons[name], Color: color})
	}
	f.model = commandview.New(values, icons, palette.Labels(t))
	return f
}
func (a *App) projectCommandPanel(c *ui.Context, f *commandFrame, values *commandview.Values) {
	p := &a.commandPanel
	t := func(key string) string { return localize(c.Locale(), key) }

	token, choices := a.commandPanelObservation()
	display := palette.PanelDisplay{
		Scene: a.commandPanelScene(), Token: token, OutputToken: a.commandOutputWindow(f.run).OutputToken(),
		Caption: a.commandResultCaption(p.result), Text: t,
	}
	if s := a.current(); s != nil {
		display.HasRepository, display.Repository, display.Path = true, repoName(s), s.repo.Path
		if page := s.current(); page != nil {
			display.HasPage, display.Title = true, a.pageTitle(page)
		}
	}
	v := display.Describe(p.State, choices, p.result)
	d, ok := a.formDefinition(p.ID())
	form := commandFormFor(p.ID())
	fields := palette.FormDisplay{Locale: c.Locale(), Translate: localize, Visible: form.visible, Extra: form.extraChoice, List: a.panelList, Disabled: a.commandFormDisabled, Lifetime: a.textLifetime, Suggestions: a.commandSuggestions, Label: a.commandSuggestionLabel}
	if fields.Fill(&v, p.State, d, ok) {
		expected := a.uiStateToken()
		f.execute = UICommandRequest{Version: UICommandSchema, ID: p.ID(), Arguments: a.panelCommandArguments(d), Expected: &expected, Source: "console"}
	}
	if run, ok := a.sequenceResult(p.result.RequestID); ok {
		v.Sequence, v.SequenceID, v.SequenceRunning = run.PanelProgress(t)
		v.CurrentStep = run.CurrentStep(registeredStepTitle, a.tr)
	}
	f.output = p.output
	values.Panel = v
	values.Output = a.projectCommandBody(c, p.output, readerInput{Scope: "command-output", Target: "source"}, p.ReadingVersion(), p.FocusSerial(), 0, p.Reveal())
}
func (a *App) projectCommandLibrary(c *ui.Context, f *commandFrame, values *commandview.Values) {
	commands := a.commandObservationSpecs()
	var mounted *commandText
	f.draft = a.commandWindow().ProjectLibrary(values, commands, palette.LibraryDisplay{
		Scene: a.commandLibraryScene(), QueryLifetime: a.textLifetime("command-library/query"), NoRowHover: a.prefs.NoListHover("command-library"),
		Text:     func(key string) string { return localize(c.Locale(), key) },
		Disabled: a.sequenceDisabled,
		Builtin: func(id string) UICommandSpec {
			if d, ok := findCommand(id); ok {
				return a.builtinCommandSpec(d)
			}
			return UICommandSpec{}
		},
		Document: func(draft *definitionDraft) commandview.Body {
			mounted = a.definitionText(draft)
			return a.projectCommandBody(c, mounted, readerInput{Scope: "definition", Source: draft.ID, Target: "source"}, draft.ReaderEpoch(), draft.FocusSerial(), draft.RejectSerial(), draft.Reveal())
		},
	})
	f.source = mounted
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
	state.Readers = body.RevisionReaders(state.Readers)
	state.Operations = a.operations.Choices(state.Operations)
	return palette.ExecutionContext(observed, observed.Builtins, state.Commands)
}
