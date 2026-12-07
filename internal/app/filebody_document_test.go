package app

import "xggit/internal/stdreader"

import (
	"github.com/egoist/mygo/ui/editor"
	"testing"
)

func TestFileBodyDocumentPublishesOriginalGitPayloadAndSurvivesNativeMutation(t *testing.T) {
	a, p, _ := readingFixture(t)
	_ = a
	if !p.hasSource() || !p.hasDiff() || p.bodyDocumentVersion == 0 {
		t.Fatal("fixture lacks loaded text document")
	}
	document := p.bodyDocumentValue()
	values := document.Values()
	patch, ok := document.Patch()
	if !ok || !values.FullPatch || values.Source != bodyTextForTest(t, p, "source") || values.SourcePath != p.sourcePath || len(patch.Hunks) == 0 || len(document.Headers()) == 0 {
		t.Fatal("actual payload lost original Git document", values)
	}
	native := &stdreader.DiffState{DiffState: editor.DiffState{}}
	if !native.SetFullPatch(patch) {
		t.Fatal("copied Git patch is invalid")
	}
	native.SetFullPatchHeaders(document.Headers())
	if native.Old.String() != bodyTextForTest(t, p, "old") || native.New.String() != bodyTextForTest(t, p, "new") {
		t.Fatal("detached native text differs from actual Git payload")
	}
	original := values.Source
	native.New.Reset("mutated detached native buffer")
	if document.Values().Source != original || bodyTextForTest(t, p, "new") == native.New.String() {
		t.Fatal("detached native buffer leaked into canonical document")
	}
}
func TestFileBodyDocumentLateCanceledSelectionCannotReplaceInstalledDocument(t *testing.T) {
	a, p, _ := readingFixture(t)
	document, version := p.bodyDocumentValue(), p.bodyDocumentVersion
	q := fileSelectionQueue(a)
	started := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"other.txt"}`))
	a.ExecuteUICommand(a.pageCommandRequest("page.cancel", `{}`))
	fileSelectionApply(t, q)
	done, _ := a.UICommandResult(started.RequestID)
	if done.Status != "canceled" || p.bodyDocumentVersion != version || p.bodyDocumentValue().Values() != document.Values() {
		t.Fatal("canceled read replaced immutable document", done.Status)
	}
}
