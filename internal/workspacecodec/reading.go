package workspacecodec

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"maps"
	"slices"
	"xggit/internal/stdreader"
	"xggit/internal/stdwidgets"
	"xggit/internal/viewstate"
	"xggit/internal/workspacesnapshot"
)

func EncodeListPosition(v stdwidgets.ListPosition) workspacesnapshot.UiListPosition {
	var out workspacesnapshot.UiListPosition
	out.Row = v.Row
	out.Offset = v.Offset
	out.Following = v.Following
	return out
}

func DecodeListPosition(v workspacesnapshot.UiListPosition) stdwidgets.ListPosition {
	var out stdwidgets.ListPosition
	out.Row = v.Row
	out.Offset = v.Offset
	out.Following = v.Following
	return out
}

func EncodeNumberInput(v viewstate.NumberInput) workspacesnapshot.ViewstateNumberInput {
	var out workspacesnapshot.ViewstateNumberInput
	out.ViewstateNumberDraft = EncodeNumberDraft(v.NumberDraft)
	out.ViewstateInputReading = EncodeInputReading(v.InputReading)
	return out
}

func DecodeNumberInput(v workspacesnapshot.ViewstateNumberInput) viewstate.NumberInput {
	var out viewstate.NumberInput
	out.NumberDraft = DecodeNumberDraft(v.ViewstateNumberDraft)
	out.InputReading = DecodeInputReading(v.ViewstateInputReading)
	return out
}

func EncodeReadingState(v stdreader.ReadingState) workspacesnapshot.EditorReadingState {
	var out workspacesnapshot.EditorReadingState
	out.Selections = Slice(v.Selections, EncodeSelection)
	out.FindScope = Slice(v.FindScope, EncodeSelection)
	out.X = v.X
	out.Y = v.Y
	out.AnchorLine = v.AnchorLine
	out.AnchorOffset = v.AnchorOffset
	out.Folds = slices.Clone(v.Folds)
	out.FindOpen = v.FindOpen
	out.ReplaceOpen = v.ReplaceOpen
	out.CaseSensitive = v.CaseSensitive
	out.WholeWord = v.WholeWord
	out.Regex = v.Regex
	out.InSelection = v.InSelection
	out.Find = v.Find
	out.Replace = v.Replace
	out.GoToOpen = v.GoToOpen
	out.GoToText = v.GoToText
	out.GoToOrigin = Pointer(v.GoToOrigin, EncodeReadingOrigin)
	return out
}

func DecodeReadingState(v workspacesnapshot.EditorReadingState) stdreader.ReadingState {
	var out stdreader.ReadingState
	out.Selections = Slice(v.Selections, DecodeSelection)
	out.FindScope = Slice(v.FindScope, DecodeSelection)
	out.X = v.X
	out.Y = v.Y
	out.AnchorLine = v.AnchorLine
	out.AnchorOffset = v.AnchorOffset
	out.Folds = slices.Clone(v.Folds)
	out.FindOpen = v.FindOpen
	out.ReplaceOpen = v.ReplaceOpen
	out.CaseSensitive = v.CaseSensitive
	out.WholeWord = v.WholeWord
	out.Regex = v.Regex
	out.InSelection = v.InSelection
	out.Find = v.Find
	out.Replace = v.Replace
	out.GoToOpen = v.GoToOpen
	out.GoToText = v.GoToText
	out.GoToOrigin = Pointer(v.GoToOrigin, DecodeReadingOrigin)
	return out
}

func EncodeNumberDraft(v viewstate.NumberDraft) workspacesnapshot.ViewstateNumberDraft {
	var out workspacesnapshot.ViewstateNumberDraft
	out.Valid = v.Valid
	out.Draft = v.Draft
	out.Initialized = v.Initialized
	return out
}

func DecodeNumberDraft(v workspacesnapshot.ViewstateNumberDraft) viewstate.NumberDraft {
	var out viewstate.NumberDraft
	out.Valid = v.Valid
	out.Draft = v.Draft
	out.Initialized = v.Initialized
	return out
}

func EncodeInputReading(v viewstate.InputReading) workspacesnapshot.ViewstateInputReading {
	var out workspacesnapshot.ViewstateInputReading
	out.Anchor = v.Anchor
	out.Caret = v.Caret
	out.Focused = v.Focused
	return out
}

func DecodeInputReading(v workspacesnapshot.ViewstateInputReading) viewstate.InputReading {
	var out viewstate.InputReading
	out.Anchor = v.Anchor
	out.Caret = v.Caret
	out.Focused = v.Focused
	return out
}

func EncodeTableLayout(v ui.TableLayout) workspacesnapshot.UiTableLayout {
	var out workspacesnapshot.UiTableLayout
	out.Order = slices.Clone(v.Order)
	out.Widths = maps.Clone(v.Widths)
	return out
}

func DecodeTableLayout(v workspacesnapshot.UiTableLayout) ui.TableLayout {
	var out ui.TableLayout
	out.Order = slices.Clone(v.Order)
	out.Widths = maps.Clone(v.Widths)
	return out
}

func EncodeDiffReadingState(v stdreader.DiffReadingState) workspacesnapshot.EditorDiffReadingState {
	var out workspacesnapshot.EditorDiffReadingState
	out.Sides = func() [2]workspacesnapshot.EditorReadingState {
		var out [2]workspacesnapshot.EditorReadingState
		for i := range v.Sides {
			out[i] = EncodeReadingState(v.Sides[i])
		}
		return out
	}()
	out.Y = v.Y
	out.OldActive = v.OldActive
	out.Revealed = slices.Clone(v.Revealed)
	out.Selected = EncodeDiffLineRange(v.Selected)
	out.HasSelection = v.HasSelection
	out.ExpandUnchanged = v.ExpandUnchanged
	return out
}

func DecodeDiffReadingState(v workspacesnapshot.EditorDiffReadingState) stdreader.DiffReadingState {
	var out stdreader.DiffReadingState
	out.Sides = func() [2]stdreader.ReadingState {
		var out [2]stdreader.ReadingState
		for i := range v.Sides {
			out[i] = DecodeReadingState(v.Sides[i])
		}
		return out
	}()
	out.Y = v.Y
	out.OldActive = v.OldActive
	out.Revealed = slices.Clone(v.Revealed)
	out.Selected = DecodeDiffLineRange(v.Selected)
	out.HasSelection = v.HasSelection
	out.ExpandUnchanged = v.ExpandUnchanged
	return out
}

func EncodeSelection(v editor.Selection) workspacesnapshot.EditorSelection {
	var out workspacesnapshot.EditorSelection
	out.Anchor = v.Anchor
	out.Head = v.Head
	return out
}

func DecodeSelection(v workspacesnapshot.EditorSelection) editor.Selection {
	var out editor.Selection
	out.Anchor = v.Anchor
	out.Head = v.Head
	return out
}

func EncodeReadingOrigin(v stdreader.ReadingOrigin) workspacesnapshot.EditorReadingOrigin {
	var out workspacesnapshot.EditorReadingOrigin
	out.X = v.X
	out.Y = v.Y
	return out
}

func DecodeReadingOrigin(v workspacesnapshot.EditorReadingOrigin) stdreader.ReadingOrigin {
	var out stdreader.ReadingOrigin
	out.X = v.X
	out.Y = v.Y
	return out
}

func EncodeDiffLineRange(v editor.DiffLineRange) workspacesnapshot.EditorDiffLineRange {
	var out workspacesnapshot.EditorDiffLineRange
	out.Side = EncodeDiffSide(v.Side)
	out.Start = v.Start
	out.End = v.End
	return out
}

func DecodeDiffLineRange(v workspacesnapshot.EditorDiffLineRange) editor.DiffLineRange {
	var out editor.DiffLineRange
	out.Side = DecodeDiffSide(v.Side)
	out.Start = v.Start
	out.End = v.End
	return out
}

func EncodeDiffSide(v editor.DiffSide) workspacesnapshot.EditorDiffSide {
	return workspacesnapshot.EditorDiffSide(v)
}

func DecodeDiffSide(v workspacesnapshot.EditorDiffSide) editor.DiffSide {
	return editor.DiffSide(v)
}

func CloneSavedPageReadingOptions(v *workspacesnapshot.AppPageReadingOptions) *workspacesnapshot.AppPageReadingOptions {
	if v == nil {
		return nil
	}
	copy := *v
	copy.SourceWrap = Copy(v.SourceWrap)
	return &copy
}

func CloneFilesModeReading(v *workspacesnapshot.AppFilesModeReading) *workspacesnapshot.AppFilesModeReading {
	if v == nil {
		return nil
	}
	next := *v
	next.OpenDirs = slices.Clone(v.OpenDirs)
	return &next
}
