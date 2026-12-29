package app

import (
	"encoding/json"
	"encoding/json/jsontext"
	"slices"
	"strings"
	"testing"
	"xggit/internal/feature/history"
	"xggit/internal/feature/undo"
	"xggit/internal/feature/workspace"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/connections"
	"xggit/internal/feature/favorites"
	"xggit/internal/feature/files"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/restart"
	"xggit/internal/feature/search"
	"xggit/internal/feature/settings"
	"xggit/internal/feature/sidebar"
	"xggit/internal/feature/tag"
	"xggit/internal/feature/theme"
	"xggit/internal/feature/updates"
	"xggit/internal/feature/versions"
	"xggit/internal/filelist"
	"xggit/internal/logconsole"
	"xggit/internal/titlebar"
	"xggit/internal/updatecontrol"
)

// The order of keys in a receipt target is part of the published format.
func TestReceiptFactsKeepTheirPublishedOrder(t *testing.T) {
	facts := cmdkernel.Facts{
		connections.ServerFact.Of(new(connections.ServerSummary)),
		historyInputsFact.Of(new(historyInputsSummary)),
		sidebar.InteractionFact.Of(new(sidebar.InteractionSummary)),
		restart.RestartFact.Of(new(restart.Summary)),
		updates.RevealFact.Of(new(updatecontrol.RevealFact)),
		updates.InstallFact.Of(new(updatecontrol.InstallFact)),
		updates.CheckFact.Of(new(updatecontrol.Fact)),
		settings.TitlebarFact.Of(new(titlebar.Configuration)),
		settings.ToolbarUseFact.Of(new(settings.UseSummary)),
		logs.CleaningFact.Of(new(logs.CleaningSummary)),
		feature.TasksFact.Of(new([]feature.TaskSummary)),
		logs.SnapshotFact.Of(new(logs.SnapshotSummary)),
		logs.ConsoleFact.Of(new(logconsole.State)),
		connections.ProfileFact.Of(new(connections.ProfileSummary)),
		feature.CatalogFact.Of(new(feature.CatalogSummary)),
		connections.ProgramFact.Of(new(connections.ProgramSummary)),
		versions.WindowFact.Of(new(versions.Summary)),
		theme.EditorFact.Of(new(theme.Summary)),
		readerFact.Of(new(readerSummary)),
		undo.UndoFact.Of(new(undo.Transition)),
		feature.PanelFact.Of(new(feature.PanelSummary)),
		feature.ExportFact.Of(new(feature.ExportSummary)),
		feature.ClipboardFact.Of(new(feature.ClipboardSummary)),
		favorites.FavoriteFact.Of(new(favorites.Summary)),
		search.RecordFact.Of(new(search.Summary)),
		sidebar.PreferencesFact.Of(new(sidebar.Summary)),
		graphFact.Of(new(UIHistoryGraphSummary)),
		history.HistoryWindowFact.Of(new(UIHistoryWindow)),
		feature.PresentationFact.Of(new(feature.PresentationSummary)),
		feature.SelectionFact.Of(new(feature.SelectionSummary)),
		readingFact.Of(new(readingSummary)),
		referenceScopeFact.Of(new(referenceScopeSummary)),
		feature.ConfigurationFact.Of(new(feature.ConfigurationSummary)),
		feature.BodyFact.Of(new(bodySummary)),
		feature.LifecycleFact.Of(new(feature.LifecycleSummary)),
		workspace.WorkspaceFact.Of(new(workspaceSummary)),
		feature.TaskFact.Of(new(feature.TaskSummary)),
		tag.ObjectFact.Of(new(tag.Object)),
		files.FolderFact.Of(new(files.FolderSummary)),
		files.ListFact.Of(new(filelist.Summary)),
	}
	slices.Reverse(facts)
	raw, err := json.Marshal(cmdkernel.Target{Facts: facts})
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for d := jsontext.NewDecoder(strings.NewReader(string(raw))); ; {
		token, err := d.ReadToken()
		if err != nil {
			break
		}
		if d.StackDepth() == 1 && token.Kind() == '"' {
			keys = append(keys, token.String())
			if err := d.SkipValue(); err != nil {
				t.Fatal(err)
			}
		}
	}
	want := strings.Fields("sshConnection historyInputs sidebarInteraction restart recovery installation update titlebar toolbarUse logMaintenance jobs logSnapshot logConsole profile catalog executionConfiguration versionFiles theme reader undo auxiliary export clipboard favorite searchRecord sidebar graph historyWindow presentation resultSelection reading referenceScope configuration body lifecycle workspace task object directory fileTree selectionCount owner")
	if !slices.Equal(keys, want) {
		t.Fatal(keys)
	}
}
