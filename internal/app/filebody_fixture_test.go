package app

import (
	"strings"
	"testing"

	"xggit/internal/filebodyui"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
	"xggit/internal/gitread"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Synthetic SDK readers are fixture input values only. The page receives one
// canonical model and never retains the fixture's native State or Buffer.
func installBodyFixtureDocument(p *page, document filebodyview.Document, hasSource bool, reading filebodyview.Reading) {
	model, err := filereading.New(document, hasSource)
	if err != nil {
		panic(err)
	}
	p.fileBody = p.fileBody.WithModel(model).WithReading(reading)
	p.bodyDocumentVersion++
	p.bodyReadingVersion++
	p.bodyDelivery = filebodyview.Delivery{}
}
func setBodySourceFixture(p *page, state *stdreader.State) {
	document := p.bodyDocumentValue()
	values := document.Values()
	patch, _ := document.Patch()
	reading := p.fileBodyReadingValue()
	if state != nil {
		values.Source = state.Buffer.String()
		reading.Code = state.SnapshotReading()
	}
	if values.SourcePath == "" {
		values.SourcePath = p.CurrentPath()
	}
	if values.SourcePath == "" {
		values.SourcePath = "fixture.txt"
	}
	installBodyFixtureDocument(p, filebodyview.NewDocument(values, patch, document.Headers()), state != nil, reading)
}
func setBodyDiffFixture(p *page, state *stdreader.DiffState) {
	document := p.bodyDocumentValue()
	values := document.Values()
	reading := p.fileBodyReadingValue()
	values.HasPatch, values.FullPatch = state != nil, state != nil
	patch := editor.FilePatch{}
	headers := []editor.PatchHunk{}
	if state != nil {
		reading.Diff = state.SnapshotReading()
		old, next := strings.Split(state.Old.String(), "\n"), strings.Split(state.New.String(), "\n")
		lines := []string{}
		for _, line := range old {
			lines = append(lines, "-"+line)
		}
		for _, line := range next {
			lines = append(lines, "+"+line)
		}
		patch = editor.FilePatch{OldName: "fixture.txt", NewName: "fixture.txt", Hunks: []editor.PatchHunk{{OldStart: 1, OldLines: len(old), NewStart: 1, NewLines: len(next), Lines: lines}}}
		headers = patch.Hunks
		reading.Diff = state.SnapshotReading()
	}
	installBodyFixtureDocument(p, filebodyview.NewDocument(values, patch, headers), p.hasSource(), reading)
}

// Original Git patch fixtures remain explicit, including compact metadata.
func installFileBodyFixture(p *page, original ...editor.FilePatch) {
	if p.CurrentPath() == "" {
		p.installPageState(p.WithPath("fixture.txt"))
	}
	if p.files.Len() == 0 {
		p.files = p.files.WithFiles([]gitread.File{{Path: p.CurrentPath(), Status: "M"}}, p.Mode() == 1)
		p.installPageState(p.WithFile(p.files.Files()[0]))
	}
	document := p.bodyDocumentValue()
	values := document.Values()
	patch, _ := document.Patch()
	headers := document.Headers()
	if values.SourcePath == "" {
		values.SourcePath = p.CurrentPath()
	}
	if len(original) > 0 {
		patch = original[0]
		headers = patch.Hunks
		if len(original) > 1 {
			headers = original[1].Hunks
		}
		values.HasPatch = true
		values.FullPatch = len(patch.Hunks) == 1 && patch.Hunks[0].OldStart <= 1 && patch.Hunks[0].NewStart <= 1
	}
	installBodyFixtureDocument(p, filebodyview.NewDocument(values, patch, headers), p.hasSource(), p.fileBodyReadingValue())
}
func bodyTextForTest(t *testing.T, p *page, target string) string {
	t.Helper()
	text, err := p.fileBody.Model().Text(target)
	if err != nil {
		t.Fatal(err)
	}
	return text
}
func bodyTextSnapshotForTest(t *testing.T, p *page, target string) editor.Snapshot {
	t.Helper()
	return editor.NewBuffer(bodyTextForTest(t, p, target)).Snapshot()
}
func bodyReaderViewForTest(t *testing.T, p *page, target string) filereading.View {
	t.Helper()
	view, err := p.fileBody.Model().ReaderView(target, p.fileBodyReadingValue())
	if err != nil {
		t.Fatal(err)
	}
	return view
}
func bodyDiffViewForTest(t *testing.T, a *App, p *page) filereading.DiffView {
	t.Helper()
	value, err := p.fileBody.Model().DiffView(p.fileBodyReadingValue(), a.fileBodyDiffOptions(p))
	if err != nil {
		t.Fatal(err)
	}
	return value
}
func restoreBodySourceFixture(p *page, value stdreader.ReadingState) {
	reading := p.fileBody.Reading()
	reading.Code = value
	p.fileBody = p.fileBody.WithReading(reading)
	p.bodyReadingVersion++
	p.bodyDelivery = filebodyview.Delivery{}
}
func restoreBodyDiffFixture(p *page, value stdreader.DiffReadingState) {
	reading := p.fileBody.Reading()
	reading.Diff = value
	p.fileBody = p.fileBody.WithReading(reading)
	p.bodyReadingVersion++
	p.bodyDelivery = filebodyview.Delivery{}
}
func bodySideForTest(a *App, p *page) editor.DiffSide {
	if a.prefs.Layout == 0 && p.fileBodyReadingValue().Diff.OldActive {
		return editor.DiffOld
	}
	return editor.DiffNew
}
func renderFileBodyTextFixture(t *testing.T, c *ui.Context, a *App, p *page, register func(ui.Element)) {
	t.Helper()
	frame, err := a.projectFileBodySurface(c, a.sessionForPage(p), p)
	if err != nil {
		t.Fatal(err)
	}
	if a.fileBodyUI == nil {
		a.fileBodyUI = filebodyui.New()
	}
	// A test-only native viewport label belongs to the UI options, never Core.
	options := frame.model.Options()
	if frame.model.Values().Kind == "source" {
		options.CodeLabel = "Source viewport"
	}
	frame.model = filebodyview.New(frame.model.Values(), options, frame.model.Reading(), frame.model.Document()).WithSurface(frame.model.Surface())
	report := a.fileBodyUI.RenderText(c, frame.model)
	a.bindFileBodySource(frame)
	for _, overlay := range report.Overlays {
		if register != nil {
			register(overlay.Element)
		}
	}
	if err := a.consumeFileBodyReport(frame, report); err != nil {
		t.Fatal(err)
	}
}
func bodyFocusedForTest(p *page) bool {
	reading, ok := p.fileBodyComponentPose()
	return ok && reading.Focused
}
func focusBodyForTest(a *App, p *page) {
	if a.fileBodyUI != nil {
		a.fileBodyUI.Focus(a.fileBodyScene(a.sessionForPage(p), p))
	}
}
func setBodyFullPatchFixture(p *page, patch editor.FilePatch) bool {
	if patch.Binary || len(patch.Hunks) != 1 || patch.Hunks[0].OldStart > 1 || patch.Hunks[0].NewStart > 1 {
		return false
	}
	document := p.bodyDocumentValue()
	values := document.Values()
	values.HasPatch, values.FullPatch = true, true
	installBodyFixtureDocument(p, filebodyview.NewDocument(values, patch, patch.Hunks), p.hasSource(), p.fileBodyReadingValue())
	return true
}
func setBodyHeadersFixture(p *page, headers []editor.PatchHunk) {
	document := p.bodyDocumentValue()
	values := document.Values()
	patch, _ := document.Patch()
	installBodyFixtureDocument(p, filebodyview.NewDocument(values, patch, headers), p.hasSource(), p.fileBodyReadingValue())
}
