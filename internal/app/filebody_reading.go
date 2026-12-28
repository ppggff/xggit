package app

// Native mount. Capture and restore component positions only for the matching document and
// text side.

import (
	"fmt"
	"math"
	"xggit/internal/cmdexec"
	"xggit/internal/filebodyui"
	"xggit/internal/filebodyview"
	"xggit/internal/pagekind"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
	viewstate "xggit/internal/viewstate"
)

func (p *page) bodyDocumentValue() filebodyview.Document {
	if p == nil || p.fileBody.Model() == nil {
		return filebodyview.Document{}
	}
	return p.fileBody.Model().Document()
}

func validFileBodyPose(reading stdreader.ReadingState, length int) bool {
	if length < 0 || reading.X < 0 || reading.Y < 0 || reading.AnchorLine < 0 || math.IsNaN(float64(reading.X)) || math.IsInf(float64(reading.X), 0) || math.IsNaN(reading.Y) || math.IsInf(reading.Y, 0) || math.IsNaN(reading.AnchorOffset) || math.IsInf(reading.AnchorOffset, 0) {
		return false
	}
	for _, selection := range reading.Selections {
		if selection.Anchor < 0 || selection.Head < 0 || selection.Anchor > length || selection.Head > length {
			return false
		}
	}
	return true
}
func (p *page) fileBodyComponentPose() (filebodyui.Report, bool) {
	if p == nil || !p.bodyRepoLifetime.Current() || !p.bodyPageLifetime.Current() {
		return filebodyui.Report{}, false
	}
	report, ok := p.bodySource.native.Read()
	return report, ok && p.acceptsBodyPose(report)
}

func (p *page) acceptsBodyPose(report filebodyui.Report) bool {
	if p.bodySource.owner != p || p.bodySourceModel != p.fileBody.Model() || !p.bodyRepoLifetime.Current() || !p.bodyPageLifetime.Current() || !p.bodySource.native.Owns(report.Mount) || report.Scene != p.bodySource.scene || report.DocumentID != p.bodySource.document || report.ReadingVersion != p.bodyReadingVersion {
		return false
	}
	if p.hasSource() && !validFileBodyPose(report.Reading.Code, bodyLength(p, "source")) {
		return false
	}
	if p.hasDiff() && (!validFileBodyPose(report.Reading.Diff.Sides[0], bodyLength(p, "old")) || !validFileBodyPose(report.Reading.Diff.Sides[1], bodyLength(p, "new")) || !viewstate.ValidCoordinate(report.Reading.Diff.Y)) {
		return false
	}
	return viewstate.ValidCoordinate(float64(report.ImageX)) && viewstate.ValidCoordinate(float64(report.ImageY))
}

func (p *page) fileBodyReadingValue() filebodyview.Reading {
	if p == nil || p.fileBody.Model() == nil {
		return filebodyview.Reading{}
	}
	value := p.fileBody.Reading()
	if report, ok := p.fileBodyComponentPose(); ok {
		return p.mergeBodyPose(value, report)
	}
	return value
}

func (p *page) mergeBodyPose(value filebodyview.Reading, native filebodyui.Report) filebodyview.Reading {
	if native.Kind == "source" && p.hasSource() {
		value.Code = readingcontrol.Placed(value.Code, native.Reading.Code)
	}
	if native.Kind == "diff" && p.hasDiff() {
		for i := range value.Diff.Sides {
			value.Diff.Sides[i] = readingcontrol.Placed(value.Diff.Sides[i], native.Reading.Diff.Sides[i])
		}
		value.Diff.Y, value.Diff.OldActive = native.Reading.Diff.Y, native.Reading.Diff.OldActive
		value.Diff.Selected, value.Diff.HasSelection = native.Reading.Diff.Selected, native.Reading.Diff.HasSelection
	}
	return value
}

func (p *page) captureBodyComponentPose() {
	if report, ok := p.fileBodyComponentPose(); ok {
		p.installBodyComponentPose(report)
	}
}

func (p *page) installBodyComponentPose(report filebodyui.Report) {
	p.fileBody = p.fileBody.At(report.ImageX, report.ImageY)
	if p.fileBody.Model() != nil {
		p.fileBody = p.fileBody.WithReading(p.mergeBodyPose(p.fileBody.Reading(), report))
	}
}
func (a *App) capturePageBodyReading(args readerInput) error {
	owner, p, err := a.commandOwnerPage(cmdexec.Address{Repository: args.Repository, Page: args.Page}, func(p *page) bool { return contentAvailable(p) || p.Kind() == pagekind.Artifact && p.hasSource() })
	if err != nil {
		return err
	}
	if p.bodySource.owner == p && p.bodyRepoLifetime.Current() && p.bodyPageLifetime.Current() && p.bodySource.scene != a.fileBodyScene(owner, p) {
		return fmt.Errorf("文件正文阅读实例已变化")
	}
	p.captureBodyComponentPose()
	return nil
}

func (p *page) fileBodyImagePosition() (float32, float32) {
	if native, ok := p.fileBodyComponentPose(); ok {
		return native.ImageX, native.ImageY
	}
	return p.fileBody.X(), p.fileBody.Y()
}

func bodyLength(p *page, target string) int {
	if p == nil || p.fileBody.Model() == nil {
		return -1
	}
	n, err := p.fileBody.Model().Length(target)
	if err != nil {
		return -1
	}
	return n
}
