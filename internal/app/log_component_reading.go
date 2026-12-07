package app

import "xggit/internal/stdreader"

import (
	"fmt"

	"math"
	"slices"
	"xggit/internal/logui"
	"xggit/internal/readingcontrol"
)

// UI-origin writes in this file install component reading only. Business Find,
// GoTo, wrap, filtering and follow state are owned by their formal commands.
func (a *App) diagnosticConsoleReadingValue() logui.Reading {
	d := &a.diagnostic
	value := logui.Reading{Position: d.position, Anchor: d.restoreAnchor, Version: d.readingVersion}
	if scene, reading, ok := a.logUI.ConsoleReading(); ok && scene == d.readingScene && reading.Version == value.Version {
		return reading
	}
	return value
}
func (a *App) diagnosticNativeBody() (logui.BodyReading, bool) {
	d := &a.diagnostic
	if d.nativeReaderKey == "" || d.nativeReaderSection != diagnosticSectionKey(d.detailSection) || d.nativeReaderRecord != diagnosticKey(d.detail) || d.nativeReaderVersion != d.readerVersion {
		return logui.BodyReading{}, false
	}
	reading, ok := a.logUI.BodyReading(d.nativeReaderKey)
	return reading, ok && reading.Identity == d.nativeReaderKey && reading.Version == d.readerVersion
}
func mergeDiagnosticComponentReading(business, component stdreader.ReadingState) stdreader.ReadingState {
	business.Selections = slices.Clone(component.Selections)
	business.X, business.Y = component.X, component.Y
	business.AnchorLine, business.AnchorOffset = component.AnchorLine, component.AnchorOffset
	return business
}
func (a *App) diagnosticBodyReadingValue(section string) stdreader.ReadingState {
	value := readingcontrol.CloneReading(a.diagnostic.detailReading[section])
	if reading, ok := a.diagnosticNativeBody(); ok && section == diagnosticSectionKey(a.diagnostic.detailSection) {
		return mergeDiagnosticComponentReading(value, reading.Reading)
	}
	return value
}
func (a *App) installDiagnosticReading(section string, value stdreader.ReadingState) {
	if a.diagnostic.detailReading == nil {
		a.diagnostic.detailReading = map[string]stdreader.ReadingState{}
	}
	a.diagnostic.detailReading[section] = readingcontrol.CloneReading(value)
}
func (a *App) installDiagnosticComponentReading(reading logui.BodyReading) error {
	d := &a.diagnostic
	if reading.Identity != d.nativeReaderKey || reading.Version != d.readerVersion || d.nativeReaderVersion != d.readerVersion || d.nativeReaderSection != diagnosticSectionKey(d.detailSection) || d.nativeReaderRecord != diagnosticKey(d.detail) {
		return fmt.Errorf("日志正文阅读实例已变化")
	}
	value := reading.Reading
	if value.X < 0 || value.Y < 0 || value.AnchorLine < 0 || value.AnchorOffset < 0 || math.IsNaN(float64(value.X)) || math.IsInf(float64(value.X), 0) || math.IsNaN(value.Y) || math.IsInf(value.Y, 0) || math.IsNaN(value.AnchorOffset) || math.IsInf(value.AnchorOffset, 0) {
		return fmt.Errorf("无效日志阅读位置")
	}
	ed := d.detailTexts[diagnosticSectionKey(d.detailSection)]
	if ed == nil {
		return fmt.Errorf("日志正文未安装")
	}
	for _, selection := range value.Selections {
		if selection.Anchor < 0 || selection.Head < 0 || selection.Anchor > ed.Len() || selection.Head > ed.Len() {
			return fmt.Errorf("无效日志文本选区")
		}
	}
	a.installDiagnosticReading(diagnosticSectionKey(d.detailSection), mergeDiagnosticComponentReading(d.detailReading[diagnosticSectionKey(d.detailSection)], value))
	return nil
}
func (a *App) captureDiagnosticNativeReading() error {
	if reading, ok := a.diagnosticNativeBody(); ok {
		return a.installDiagnosticComponentReading(reading)
	}
	return nil
}
