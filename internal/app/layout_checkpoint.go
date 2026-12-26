// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"xggit/internal/pagekind"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func encodeLegacyColumns(v *pageReading, out *workspacesnapshot.AppPageReading) {
	out.DiffSplitPercent = v.DiffSplitPercent
	out.MatchesColumnVersion = v.MatchesColumnVersion
	out.BlameColumnVersion = v.BlameColumnVersion
	out.FilesColumnVersion = v.FilesColumnVersion
	out.HistoryColumnVersion = v.HistoryColumnVersion
	out.Columns = workspacecodec.EncodeTableLayout(v.Columns)
	out.FilesColumns = workspacecodec.EncodeTableLayout(v.FilesColumns)
	out.BlameColumns = workspacecodec.EncodeTableLayout(v.BlameColumns)
	out.MatchesColumns = workspacecodec.EncodeTableLayout(v.MatchesColumns)
	out.SearchSplit = v.SearchSplit
}

func decodeLegacyColumns(v *workspacesnapshot.AppPageReading, out *pageReading) {
	out.DiffSplitPercent = v.DiffSplitPercent
	out.MatchesColumnVersion = v.MatchesColumnVersion
	out.BlameColumnVersion = v.BlameColumnVersion
	out.FilesColumnVersion = v.FilesColumnVersion
	out.HistoryColumnVersion = v.HistoryColumnVersion
	out.Columns = workspacecodec.DecodeTableLayout(v.Columns)
	out.FilesColumns = workspacecodec.DecodeTableLayout(v.FilesColumns)
	out.BlameColumns = workspacecodec.DecodeTableLayout(v.BlameColumns)
	out.MatchesColumns = workspacecodec.DecodeTableLayout(v.MatchesColumns)
	out.SearchSplit = v.SearchSplit
}

func captureTabLayouts(a *App, v *workspaceRecord) {
	v.TabLayouts = a.tabLayouts
}

func installTabLayouts(a *App, v *workspaceRecord) {
	a.restoreTabLayouts(v.TabLayouts, v.ActiveRepo, v.Sessions, v.SourceReadings)
}

func encodeTabLayouts(v *workspaceRecord, out *workspacesnapshot.State) {
	out.TabLayouts = workspacecodec.RenameKeys[string](v.TabLayouts, func(v tabLayout) workspacesnapshot.AppTabLayout {
		return workspacesnapshot.AppTabLayout{Primary: workspacecodec.EncodeTableLayout(v.Primary), Files: workspacecodec.EncodeTableLayout(v.Files), DiffSplit: v.DiffSplit, PaneSplit: v.PaneSplit, CommitInfoHeight: v.CommitInfoHeight}
	})
}

func decodeTabLayouts(v *workspacesnapshot.State, out *workspaceRecord) {
	out.TabLayouts = workspacecodec.RenameKeys[pagekind.Kind](v.TabLayouts, func(v workspacesnapshot.AppTabLayout) tabLayout {
		return tabLayout{Primary: workspacecodec.DecodeTableLayout(v.Primary), Files: workspacecodec.DecodeTableLayout(v.Files), DiffSplit: v.DiffSplit, PaneSplit: v.PaneSplit, CommitInfoHeight: v.CommitInfoHeight}
	})
}

func captureLegacyPageLayouts(a *App, v *workspaceRecord) {
	v.omitLegacyPageLayouts()
}
