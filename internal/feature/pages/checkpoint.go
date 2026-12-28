package pages

import (
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func EncodeReadingOptionsRecord(v **workspacesnapshot.AppPageReadingOptions, out *workspacesnapshot.AppSavedPage) {
	out.ReadingOptions = workspacecodec.CloneSavedPageReadingOptions(*v)
}

func DecodeReadingOptionsRecord(v *workspacesnapshot.AppSavedPage, out **workspacesnapshot.AppPageReadingOptions) {
	*out = workspacecodec.CloneSavedPageReadingOptions(v.ReadingOptions)
}

type Identity struct {
	PageID, Path, Title, Notice string
	Kind                        pagekind.Kind
}
type DestinationRecord struct {
	Commit, Scope, SinglePath string
	Side                      int
	Comparison                gitread.Comparison
}
type ReaderMode struct {
	Mode, Preview          int
	OnlyFile               bool
	CurrentPath, SourceRev string
}

func EncodePageIdentity(v Identity, out *workspacesnapshot.AppSavedPage) {
	out.PageID = v.PageID
	out.Path = v.Path
	out.Title = v.Title
	out.Kind = string(v.Kind)
	out.Notice = v.Notice
}

func DecodePageIdentity(v *workspacesnapshot.AppSavedPage) (out Identity) {
	out.PageID = v.PageID
	out.Path = v.Path
	out.Title = v.Title
	out.Kind = pagekind.Kind(v.Kind)
	out.Notice = v.Notice
	return out
}

func EncodeReadingDestination(v DestinationRecord, out *workspacesnapshot.AppSavedPage) {
	out.Commit = v.Commit
	out.Comparison = workspacecodec.EncodeComparison(v.Comparison)
	out.Scope = v.Scope
	out.Side = v.Side
	out.SinglePath = v.SinglePath
}

func DecodeReadingDestination(v *workspacesnapshot.AppSavedPage) (out DestinationRecord) {
	out.Commit = v.Commit
	out.Comparison = workspacecodec.DecodeComparison(v.Comparison)
	out.Scope = v.Scope
	out.Side = v.Side
	out.SinglePath = v.SinglePath
	return out
}

func EncodeReaderMode(v ReaderMode, out *workspacesnapshot.AppSavedPage) {
	out.Mode = v.Mode
	out.Preview = v.Preview
	out.OnlyFile = v.OnlyFile
	out.CurrentPath = v.CurrentPath
	out.SourceRev = v.SourceRev
}

func DecodeReaderMode(v *workspacesnapshot.AppSavedPage) (out ReaderMode) {
	out.Mode = v.Mode
	out.Preview = v.Preview
	out.OnlyFile = v.OnlyFile
	out.CurrentPath = v.CurrentPath
	out.SourceRev = v.SourceRev
	return out
}

// A selection that has not published yet cannot supply a file checkpoint.
// Keep unrelated fields and never clear an older snapshot in place.
func FileCheckpoint[P, R any](pending PendingDetail[P], v ReaderMode, reading *R, belongs func() bool, clearPositions func(*R)) (ReaderMode, *R) {
	if !pending.next.Selected && belongs() {
		return v, reading
	}
	v.CurrentPath, v.SourceRev, v.Preview = "", "", 0
	if reading == nil {
		return v, nil
	}
	out := *reading
	clearPositions(&out)
	return v, &out
}
