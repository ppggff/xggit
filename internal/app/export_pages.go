package app

// Cross-feature coordination. Coordinate the save dialog, export slot and active Git source
// with export commands.

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/export"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// exportHost serves exports from the page that a command names.
type exportHost struct {
	featureHost
	owner *session
	page  *page
}

func (t availabilityContext) exportHost() export.Host {
	return exportHost{featureHost{t.App}, t.owner, t.page}
}

// saving is the command that writes a file, for whichever feature.
func (t availabilityContext) saving(x feature.Export) (export.Host, *export.Saving, error) {
	h := t.exportHost()
	v, err := export.Save(h, x)
	return h, v, err
}

func exportOf(e *cmdexec.Execution) *export.Saving { return cmdexec.ValueOf[export.Saving](e) }

func (h exportHost) Exports() *export.Engine { return &h.a.exports }
func (h exportHost) Choosing() bool          { return h.a.chooseJob.Busy }

func (h exportHost) Bind(location string) (*gitread.Binding, error) {
	return h.a.bindingForTask(h.a.executionForLocation(location))
}

func (h exportHost) Ask(name string) func() (string, error) {
	home, _ := os.UserHomeDir()
	opts := mygo.SaveDialogOptions{Parent: h.a.win, Title: h.a.tr("导出"), DefaultPath: filepath.Join(home, "Downloads", name), CreateDirectories: true}
	save := mygo.Dialog.Save
	if h.a.exportSave != nil {
		save = h.a.exportSave
	}
	return func() (string, error) { return save(opts) }
}

func (h exportHost) Retry()           { h.a.reportError("") }
func (h exportHost) Tell(path string) { h.a.exported(path) }

func (h exportHost) Source() export.Source {
	p := h.page
	v := export.Source{Window: h.a.win != nil || h.a.uiPost != nil}
	if p == nil {
		return v
	}
	v.Restoring, v.Reading = p.restoreUnfinished(), p.primaryJob.Busy
	v.Owner, v.Kind = h.a.historyOwner(h.owner, p), string(p.Kind())
	v.Location, v.Repository = p.repo.Location(), p.repo.Path
	if p.Kind() == pagekind.Artifact && !p.fileJob.Busy && p.hasSource() {
		v.Document = &export.Document{Kind: p.fileBody.ArtifactKind(), Name: p.fileBody.ArtifactName(), Revision: p.Comparison().New, Text: p.fileBody.Raw()}
	}
	if p.Kind() == pagekind.Search {
		v.Matches = &export.Matches{Token: resultProjectionToken(p), SelectionToken: resultSelectionToken(p), Revision: p.SourceRevision(), Text: p.search.Query().Text, Regexp: p.search.Query().Regexp, Rows: func(selected bool) []gitread.Match {
			if selected {
				return p.search.MarkedMatches()
			}
			return p.search.Matches()
		}}
	}
	if hasHistory(p) {
		v.History = &export.History{Token: historyProjectionToken(p), SelectionToken: historySelectionToken(p), Repo: p.repo, Query: p.timeline.Query(), Index: p.historyIndex, Rows: func(selected bool) []gitread.Commit {
			if selected {
				return selectedHistory(p)
			}
			return p.timeline.Commits()
		}}
	}
	return v
}

func (a *App) acknowledgeExport() {
	a.exports.State = a.exports.State.Seen()
}
