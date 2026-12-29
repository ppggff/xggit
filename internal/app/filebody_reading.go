package app

// Native mount. Capture and restore component positions only for the matching document and
// text side.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/filebodyui"
	"xggit/internal/filebodyview"
)

func (p *page) bodyDocumentValue() filebodyview.Document {
	if p == nil || p.fileBody.Model() == nil {
		return filebodyview.Document{}
	}
	return p.fileBody.Model().Document()
}

func (p *page) fileBodyComponentPose() (filebodyui.Report, bool) {
	if p == nil || !p.bodyRepoLifetime.Current() || !p.bodyPageLifetime.Current() {
		return filebodyui.Report{}, false
	}
	report, ok := p.bodySource.native.Read()
	return report, ok && p.acceptsBodyPose(report)
}

func (p *page) acceptsBodyPose(report filebodyui.Report) bool {
	if p.bodySource.owner != p || p.bodySourceModel != p.fileBody.Model() || !p.bodyRepoLifetime.Current() || !p.bodyPageLifetime.Current() || !p.bodySource.native.Owns(report.Mount) || report.Scene != p.bodySource.scene || report.DocumentID != p.bodySource.document || report.ReadingVersion != p.bodyViewport.Version() {
		return false
	}
	return p.fileBody.AcceptsPose(report.Reading, report.ImageX, report.ImageY)
}

func (p *page) fileBodyReadingValue() filebodyview.Reading {
	if p == nil || p.fileBody.Model() == nil {
		return filebodyview.Reading{}
	}
	if report, ok := p.fileBodyComponentPose(); ok {
		return p.fileBody.ReadingAt(report.Kind, report.Reading)
	}
	return p.fileBody.Reading()
}

func (p *page) captureBodyComponentPose() {
	if report, ok := p.fileBodyComponentPose(); ok {
		p.installBodyComponentPose(report)
	}
}

func (p *page) installBodyComponentPose(report filebodyui.Report) {
	p.fileBody = p.fileBody.WithPose(report.Kind, report.Reading, report.ImageX, report.ImageY)
}
func (a *App) capturePageBodyReading(args readerInput) error {
	owner, p, err := a.commandOwnerPage(cmdexec.Address{Repository: args.Repository, Page: args.Page}, func(p *page) bool { return contentAccess(p).CanCapture(p.Kind()) })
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
