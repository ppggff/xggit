package app

// Cross-feature coordination. Map table layouts and legacy column records to the workspace
// snapshot.

import (
	"xggit/internal/feature/workspace"
)

func captureTabLayouts(a *App, v *workspaceRecord) {
	v.TabLayouts = a.tabLayouts
}

func installTabLayouts(a *App, v *workspaceRecord) {
	a.restoreTabLayouts(v.TabLayouts, v.ActiveRepo, v.Sessions, v.SourceReadings)
}

func captureLegacyPageLayouts(a *App, v *workspaceRecord) {
	v.omitLegacyPageLayouts()
}

func readLegacyColumnsFields(v *pageReading) workspace.LegacyColumns {
	return workspace.LegacyColumns{
		DiffSplitPercent: v.DiffSplitPercent, MatchesColumnVersion: v.MatchesColumnVersion, BlameColumnVersion: v.BlameColumnVersion,
		FilesColumnVersion: v.FilesColumnVersion, HistoryColumnVersion: v.HistoryColumnVersion, Columns: v.Columns,
		FilesColumns: v.FilesColumns, BlameColumns: v.BlameColumns, MatchesColumns: v.MatchesColumns,
		SearchSplit: v.SearchSplit,
	}
}

func writeLegacyColumnsFields(v *pageReading, s workspace.LegacyColumns) {
	v.DiffSplitPercent, v.MatchesColumnVersion, v.BlameColumnVersion = s.DiffSplitPercent, s.MatchesColumnVersion, s.BlameColumnVersion
	v.FilesColumnVersion, v.HistoryColumnVersion, v.Columns = s.FilesColumnVersion, s.HistoryColumnVersion, s.Columns
	v.FilesColumns, v.BlameColumns, v.MatchesColumns = s.FilesColumns, s.BlameColumns, s.MatchesColumns
	v.SearchSplit = s.SearchSplit
}
