package app

// Native mount. Validate command panel and library reports against their original native
// frame.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/commandui"
	"xggit/internal/commandview"
	"xggit/internal/feature/palette"

	"github.com/egoist/mygo/ui"
)

func (a *App) commandFrameToken(library bool) string {
	if library {
		return a.commandWindow().LibraryToken()
	}
	return a.commandPanelProjectionToken()
}
func (a *App) commandFrameValid(f commandFrame) bool {
	if a.closing || a.commandRun() != f.run || a.commandBook.store != f.store {
		return false
	}
	if f.library {
		return a.commandLibrary.Open() && a.commandLibrary.Session() == f.session
	}
	return a.commandPanel.Open() && a.commandPanel.Session() == f.session
}
func (a *App) acceptCommandSource(f commandFrame, body commandui.BodyReading) error {
	v := f.model.Values()
	original := v.Source
	if !f.library || !v.Definition.Visible || f.source == nil || !a.commandBook.SameDraft(v.Definition.ID, f.draft) || f.source != a.commandBook.texts[v.Definition.ID] || body.Identity != original.Identity || body.Lifetime != original.Lifetime || body.ReadingVersion != original.ReadingVersion {
		return fmt.Errorf("原定义输入已失效")
	}
	fields, err := palette.SourceFields(original.Identity, body.Text, body.Reading)
	if err != nil {
		return err
	}
	result := a.invokeCommand("commands.definition.draft", "button", draftInput{Target: v.Definition.ID, ProjectionToken: v.Definition.Token, Fields: fields})
	if !a.commandFrameValid(f) {
		return fmt.Errorf("原定义输入现场已变化")
	}
	current := a.commandBook.Draft(v.Definition.ID)
	if current == nil {
		return fmt.Errorf("原定义已关闭")
	}
	failure := palette.SourceResult(result)
	accepted := failure == nil
	ed := a.commandBook.texts[current.ID]
	mount, _, mountErr := a.commandBodyBinding("definition")
	if mountErr != nil || ed == nil || mount.document != ed {
		return fmt.Errorf("原定义正文已替换")
	}
	if !accepted {
		a.commandBook.Book = a.commandBook.WithRejectedEdit(current.ID)
		current = a.commandBook.Draft(current.ID)
	}
	outcome := commandview.SourceOutcome{Scene: v.Library.Scene, Lifetime: body.Lifetime, BeforeIdentity: body.Identity, Identity: mount.identity, Candidate: body.Text, InputVersion: body.InputVersion, Text: ed.index.String(), ReadingVersion: current.ReaderEpoch(), ResetSerial: current.RejectSerial(), Reading: mount.reading, DraftToken: a.definitionDraftToken(current), LibraryToken: a.commandWindow().LibraryToken(), Accepted: accepted}
	a.commandUI.SourceOutcome(outcome)
	return failure
}
func (a *App) consumeCommandReport(f commandFrame, report commandui.Report) error {
	v := f.model.Values()
	scene, token, body, scope := v.Panel.Scene, v.Panel.Token, v.Output, "command-output"
	if f.library {
		scene, token, body, scope = v.Library.Scene, v.Library.Token, v.Source, "definition"
	}
	if !a.commandFrameValid(f) || a.commandFrameToken(f.library) != token {
		return fmt.Errorf("命令视图已变化")
	}
	keys := palette.InputKeys(f.library, &v, &body)
	for _, input := range report.Inputs {
		if !keys[input.Key] || input.Key == "" {
			return fmt.Errorf("未知命令输入组件")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	expected, draftToken, readerIdentity := token, v.Definition.Token, body.Identity
	if report.HasBody {
		native := report.Body
		if native.Identity != body.Identity || native.Lifetime != body.Lifetime || native.ReadingVersion != body.ReadingVersion {
			return fmt.Errorf("命令正文事件已失效")
		}
		if native.Edited {
			if err := a.acceptCommandSource(f, native); err != nil {
				return err
			}
			expected = a.commandFrameToken(f.library)
			draftToken = a.definitionDraftToken(a.commandBook.Draft(v.Definition.ID))
			m, _, err := a.commandBodyBinding(scope)
			if err != nil {
				return err
			}
			readerIdentity = m.identity
		} else {
			if err := a.installCommandComponentReading(scope, native); err != nil {
				return err
			}
			if raw, changed := palette.ChangedFolds(body.Reading.Folds, native.Reading.Folds); changed {
				result := a.invokeCommand("reader.control", "button", readerInput{Scope: scope, Source: body.Source, Target: "source", ProjectionToken: readerIdentity, Mode: "folds.set", Folds: raw})
				if result.Error != nil {
					return fmt.Errorf("%s", result.Error.Message)
				}
				if result.Status != "completed" {
					return fmt.Errorf("正文折叠未完成")
				}
				expected = a.commandFrameToken(f.library)
				if f.library {
					draftToken = a.definitionDraftToken(a.commandBook.Draft(v.Definition.ID))
				}
			}
		}
	}
	if f.library {
		p := a.commandLibrary
		if !palette.ValidScroll(report.ListReading, p.ListVersion()) || !palette.ValidScroll(report.DetailReading, p.DetailsVersion()) {
			return fmt.Errorf("无效命令库阅读位置")
		}
		a.commandLibrary = p.WithList(report.ListReading).WithDetails(report.DetailReading)
	} else {
		if !palette.ValidScroll(report.PanelReading, v.Panel.Reading.Version) {
			return fmt.Errorf("无效命令表单阅读位置")
		}
		a.commandPanel.State = a.commandPanel.WithScroll(report.PanelReading)
	}
	a.consumeReaderFocus(report.FocusConsumed, report.FocusIdentity)
	ownFormEdits := false
	for _, action := range report.Actions {
		if !a.commandFrameValid(f) || action.Scene != scene || action.Token != token || a.commandFrameToken(f.library) != expected {
			return fmt.Errorf("命令界面事件已失效")
		}
		next, err := (palette.ActionContext{
			Library: f.library, Scope: scope, Expected: expected, DraftToken: draftToken, ReaderIdentity: readerIdentity,
			Request: a.commandPanel.result.RequestID, ExecutionID: f.execute.ID,
			FormToken: func() string { return a.commandFormState().Token },
		}).Plan(&v, action)
		if err != nil {
			return err
		}
		if next.Query {
			result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "ui.state", Source: "console"})
			a.setCommandPanelResult(result)
			return nil
		}
		if next.Execute {
			request := f.execute
			if ownFormEdits {
				d, ok := a.formDefinition(request.ID)
				if !ok {
					return fmt.Errorf("原命令已不可用")
				}
				request.Arguments = a.panelCommandArguments(d)
				expected := a.uiStateToken()
				request.Expected = &expected
			}
			a.executePanelRequest(request)
			return nil
		}
		ownFormEdits = ownFormEdits || next.FormEdit
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: next.ID, Arguments: next.Arguments, Source: action.Source})
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if next.Cancel {
			if actual, ok := a.UICommandResult(v.Panel.SequenceID); ok {
				a.setCommandPanelResult(actual)
			}
		}
		if !next.Continue || result.Status != "completed" {
			return nil
		}
		expected = a.commandFrameToken(f.library)
		if f.library && v.Definition.ID != "" {
			draftToken = a.definitionDraftToken(a.commandBook.Draft(v.Definition.ID))
		}
	}
	return nil
}
func (a *App) commandConsoleView(c *ui.Context, library bool) {
	if library && !a.commandLibrary.Open() || !library && !a.commandPanel.Open() {
		return
	}
	if a.commandUI == nil {
		a.commandUI = commandui.New()
	}
	frame := a.commandProjection(c, library)
	scope := "command-output"
	if library {
		scope = "definition"
	}
	var report commandui.Report
	if library {
		report = a.commandUI.Library(c, frame.model)
	} else {
		report = a.commandUI.Panel(c, frame.model)
	}
	if err := a.consumeCommandReport(frame, report); err != nil {
		a.reportError(err.Error())
	}
	a.registerCommandNativeFocus(scope)
	a.releaseClosedCommandComponents()
}
func (a *App) commandPanelView(c *ui.Context)   { a.commandConsoleView(c, false) }
func (a *App) commandLibraryView(c *ui.Context) { a.commandConsoleView(c, true) }

type draftInput struct {
	cmdexec.Empty
	Fields          []cmdexec.FormField `json:"fields,omitempty"`
	ProjectionToken string              `json:"projectionToken,omitempty"`
	Target          string              `json:"target,omitempty"`
}
