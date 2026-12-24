package app

import (
	"fmt"
	"math"
	"xggit/internal/cmdexec"
	"xggit/internal/commandui"
	"xggit/internal/commandview"
	"xggit/internal/readingcontrol"
)

func (a *App) commandBodyBinding(scope string) (*readerMount, uint64, error) {
	args := cmdexec.Args{Scope: scope, Target: "source"}
	version := a.commands.panel.readingVersion
	if scope == "definition" {
		args.Source = a.commands.definitions.editing
		draft := a.commands.definitions.drafts[args.Source]
		if draft == nil {
			return nil, 0, fmt.Errorf("定义正文未安装")
		}
		version = draft.readerEpoch
	}
	mount, err := a.readerMount(args)
	return mount, version, err
}
func (a *App) commandNativeBody(scope string) (commandui.BodyReading, bool) {
	mount, version, err := a.commandBodyBinding(scope)
	if err != nil || mount.document == nil {
		return commandui.BodyReading{}, false
	}
	lifetime := mount.lifetime
	reading, ok := a.commandUI.BodyReading(lifetime)
	return reading, ok && reading.Identity == mount.identity && reading.ReadingVersion == version && reading.Text == mount.text.String()
}

// Only native selection and viewport are installed here. Find, GoTo and folds
// are business reading preferences and go through the formal reader command.
func (a *App) installCommandComponentReading(scope string, reading commandui.BodyReading) error {
	mount, version, err := a.commandBodyBinding(scope)
	if err != nil {
		return err
	}
	lifetime := mount.lifetime
	if reading.Lifetime != lifetime || reading.Identity != mount.identity || reading.ReadingVersion != version || reading.Text != mount.text.String() {
		return fmt.Errorf("命令正文实例已变化")
	}
	if err := validateDefinitionSourceReading(mount.reading, reading.Reading, reading.Text); err != nil {
		return err
	}
	value := readingcontrol.Placed(mount.reading, reading.Reading)
	if scope == "definition" {
		a.commands.definitions.drafts[mount.args.Source].Reading = cloneCommandReading(&value)
	} else {
		a.commands.panel.outputReading = cloneCommandReading(&value)
	}
	return nil
}
func (a *App) captureCommandNativeReading(scope string) error {
	if reading, ok := a.commandNativeBody(scope); ok {
		return a.installCommandComponentReading(scope, reading)
	}
	return nil
}
func validCommandScroll(value commandview.Reading, version uint64) bool {
	return value.Version == version && value.X >= 0 && value.Y >= 0 && !math.IsNaN(float64(value.X)) && !math.IsNaN(float64(value.Y)) && !math.IsInf(float64(value.X), 0) && !math.IsInf(float64(value.Y), 0)
}
func (a *App) captureCommandLayout() {
	if a.commandUI == nil {
		return
	}
	panel, library := a.commandUI.Readings()
	p, l := &a.commands.panel, &a.commands.library
	if p.open && panel.Scene == a.commandPanelScene() && validCommandScroll(panel.Form, p.readingVersion) {
		p.scroll = panel.Form
	}
	if l.open && library.Scene == a.commandLibraryScene() {
		if validCommandScroll(library.List, l.listVersion) {
			l.list = library.List
		}
		if validCommandScroll(library.Details, l.detailsVersion) {
			l.details = library.Details
		}
	}
	_ = a.captureCommandNativeReading("definition")
	_ = a.captureCommandNativeReading("command-output")
}
func (a *App) registerCommandNativeFocus(scope string) {
	reading, ok := a.commandNativeBody(scope)
	if !ok {
		return
	}
	key, scene := "commands/output", a.commandPanelScene()
	if scope == "definition" {
		key = definitionEditorKey(a.commands.definitions.editing)
		scene = a.commandLibraryScene()
	}
	a.registerNativeKeyboard(key, "command", scene, reading.Lifetime, reading.Identity, 0)
}

func (a *App) releaseClosedCommandComponents() {
	if a.commandUI == nil {
		return
	}
	panel, library := a.commandUI.Readings()
	if !a.commands.panel.open {
		a.commandUI.Release(panel.Scene)
	}
	if !a.commands.library.open {
		a.commandUI.Release(library.Scene)
	}
}
