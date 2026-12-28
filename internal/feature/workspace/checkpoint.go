package workspace

import (
	"xggit/internal/pagekind"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"

	"github.com/egoist/mygo/ui"
)

type InputPosition struct {
	Anchor, Caret int
	Focused       bool
}

type FocusRecord struct {
	Inputs             map[string]InputPosition
	Focus, ResumeToken string
}

func EncodeFocusedInputs(v FocusRecord, out *workspacesnapshot.State) {
	out.Inputs = workspacecodec.Map(v.Inputs, encodeInputPosition)
	out.Focus = v.Focus
	out.ResumeToken = v.ResumeToken
}

func DecodeFocusedInputs(v *workspacesnapshot.State) (out FocusRecord) {
	out.Inputs = workspacecodec.Map(v.Inputs, decodeInputPosition)
	out.Focus = v.Focus
	out.ResumeToken = v.ResumeToken
	return out
}

func encodeInputPosition(v InputPosition) workspacesnapshot.AppInputPosition {
	var out workspacesnapshot.AppInputPosition
	out.Anchor = v.Anchor
	out.Caret = v.Caret
	out.Focused = v.Focused
	return out
}

func decodeInputPosition(v workspacesnapshot.AppInputPosition) InputPosition {
	var out InputPosition
	out.Anchor = v.Anchor
	out.Caret = v.Caret
	out.Focused = v.Focused
	return out
}

type LegacyColumns struct {
	DiffSplitPercent, SearchSplit                                                      float32
	MatchesColumnVersion, BlameColumnVersion, FilesColumnVersion, HistoryColumnVersion int
	Columns, FilesColumns, BlameColumns, MatchesColumns                                ui.TableLayout
}

func EncodeLegacyColumns(v LegacyColumns, out *workspacesnapshot.AppPageReading) {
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

func DecodeLegacyColumns(v *workspacesnapshot.AppPageReading) (out LegacyColumns) {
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
	return out
}

func EncodeTabLayouts(v *map[pagekind.Kind]TabLayout, out *workspacesnapshot.State) {
	out.TabLayouts = workspacecodec.RenameKeys[string](*v, func(v TabLayout) workspacesnapshot.AppTabLayout {
		return workspacesnapshot.AppTabLayout{Primary: workspacecodec.EncodeTableLayout(v.Primary), Files: workspacecodec.EncodeTableLayout(v.Files), DiffSplit: v.DiffSplit, PaneSplit: v.PaneSplit, CommitInfoHeight: v.CommitInfoHeight}
	})
}

func DecodeTabLayouts(v *workspacesnapshot.State, out *map[pagekind.Kind]TabLayout) {
	*out = workspacecodec.RenameKeys[pagekind.Kind](v.TabLayouts, func(v workspacesnapshot.AppTabLayout) TabLayout {
		return TabLayout{Primary: workspacecodec.DecodeTableLayout(v.Primary), Files: workspacecodec.DecodeTableLayout(v.Files), DiffSplit: v.DiffSplit, PaneSplit: v.PaneSplit, CommitInfoHeight: v.CommitInfoHeight}
	})
}

func EncodeCheckpointVersion(v *int, out *workspacesnapshot.State) {
	out.Version = *v
}

func DecodeCheckpointVersion(v *workspacesnapshot.State, out *int) {
	*out = v.Version
}

type SessionIdentity struct{ EntryID, SourceID, Temporary, Path string }

func EncodeSessionIdentity(v SessionIdentity, out *workspacesnapshot.AppSavedSession) {
	out.EntryID = v.EntryID
	out.SourceID = v.SourceID
	out.Temporary = v.Temporary
	out.Path = v.Path
}

func DecodeSessionIdentity(v *workspacesnapshot.AppSavedSession) (out SessionIdentity) {
	out.EntryID = v.EntryID
	out.SourceID = v.SourceID
	out.Temporary = v.Temporary
	out.Path = v.Path
	return out
}
