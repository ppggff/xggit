package app

// Native mount. Capture the command editor's position for the matching source and lifetime.

import (
	"fmt"
	"math"
	"xggit/internal/feature/body"

	"xggit/internal/commandui"
	"xggit/internal/commandview"
	"xggit/internal/feature/palette"
	"xggit/internal/readingcontrol"
)

func (a *App) commandBodyBinding(scope string) (*readerMount, uint64, error) {
	args := readerInput{Scope: scope, Target: "source"}
	version := a.commandPanel.ReadingVersion()
	if scope == "definition" {
		args.Source = a.commandBook.Editing()
		draft := a.commandBook.Draft(args.Source)
		if draft == nil {
			return nil, 0, fmt.Errorf("定义正文未安装")
		}
		version = draft.ReaderEpoch()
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
	if err := palette.ValidateSourceReading(mount.reading, reading.Reading, reading.Text); err != nil {
		return err
	}
	value := readingcontrol.Placed(mount.reading, reading.Reading)
	if scope == "definition" {
		a.commandBook.Book = a.commandBook.WithReading(mount.args.Source, value)
	} else {
		a.commandPanel.State = a.commandPanel.WithReading(&value)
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
	p, l := &a.commandPanel, a.commandLibrary
	if p.Open() && panel.Scene == a.commandPanelScene() && validCommandScroll(panel.Form, p.ReadingVersion()) {
		p.State = p.WithScroll(panel.Form)
	}
	if l.Open() && library.Scene == a.commandLibraryScene() {
		if validCommandScroll(library.List, l.ListVersion()) {
			a.commandLibrary = l.WithList(library.List)
		}
		if validCommandScroll(library.Details, l.DetailsVersion()) {
			a.commandLibrary = a.commandLibrary.WithDetails(library.Details)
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
		key = palette.EditorKey(a.commandBook.Editing())
		scene = a.commandLibraryScene()
	}
	a.registerNativeKeyboard(key, "command", scene, reading.Lifetime, reading.Identity, 0)
}

func (a *App) releaseClosedCommandComponents() {
	if a.commandUI == nil {
		return
	}
	panel, library := a.commandUI.Readings()
	if !a.commandPanel.Open() {
		a.commandUI.Release(panel.Scene)
	}
	if !a.commandLibrary.Open() {
		a.commandUI.Release(library.Scene)
	}
}

// Only the currently mounted document receives the accepted reader action.
func (a *App) installCommandReading(scope, source string, u body.ReaderUpdate) {
	switch scope {
	case "definition":
		a.commandBook.Book = a.commandBook.WithReaderAction(source, u.Reading, u.Reveal, u.FocusText)
	case "command-output":
		a.commandPanel.State = a.commandPanel.WithReaderAction(u.Reading, u.Reveal, u.FocusText)
	}
}
