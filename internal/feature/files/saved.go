package files

import (
	"slices"

	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacesnapshot"
)

// Other is how the page left its other list, of changes or of a revision.
type Other struct {
	comparison gitread.Comparison
	value      workspacesnapshot.AppFilesModeReading
}

// Left is the list as it was left, if it is still about the same comparison.
func (s State) Left(mode int, c gitread.Comparison) *workspacesnapshot.AppFilesModeReading {
	if s.other == nil || s.other.value.Mode != mode || s.other.comparison != c {
		return nil
	}
	v := s.other.value
	v.OpenDirs = slices.Clone(v.OpenDirs)
	return &v
}

// WithLeft restores how the other list was left.
func (s State) WithLeft(c gitread.Comparison, v *workspacesnapshot.AppFilesModeReading) State {
	s.other = nil
	if v != nil && (v.Mode == 0 || v.Mode == 1) {
		value := *v
		value.OpenDirs = slices.Clone(v.OpenDirs)
		s.other = &Other{comparison: c, value: value}
	}
	return s
}

// Leaving changes to the list of another mode and keeps how this one is left,
// with the chosen file. It returns how that one was left before.
func (s State) Leaving(from, to int, c gitread.Comparison, chosen string) (State, *workspacesnapshot.AppFilesModeReading) {
	restore := s.Left(to, c)
	folders := s.KeptOpen()
	slices.Sort(folders)
	s.other = &Other{comparison: c, value: workspacesnapshot.AppFilesModeReading{
		Mode: from, Path: chosen, Anchor: s.place.Anchor, Position: savedPosition(s.place.Position), OpenDirs: folders, Collapsed: s.collapsed,
	}}
	s = s.closingAll()
	s.before, s.filtering, s.collapsed = nil, false, false
	if restore != nil {
		s = s.Opening(restore.OpenDirs...)
		s.collapsed = restore.Collapsed
	}
	return s.Reset(), restore
}

func savedPosition(v stdwidgets.ListPosition) workspacesnapshot.UiListPosition {
	return workspacesnapshot.UiListPosition{Row: v.Row, Offset: v.Offset, Following: v.Following}
}

// Position is the place of a list that was left.
func Position(v workspacesnapshot.UiListPosition) stdwidgets.ListPosition {
	return stdwidgets.ListPosition{Row: v.Row, Offset: v.Offset, Following: v.Following}
}

// Saved is what is listed, in the workspace file. The place in the list is kept
// with the other places of the page.
type Saved struct {
	OpenDirs   []string
	FileFilter string
	workspacesnapshot.AppFilesLayout
	workspacesnapshot.AppFilesOrder
	TreeCollapsed  bool
	OtherFilesMode *workspacesnapshot.AppFilesModeReading `json:",omitempty"`
}

// Visit holds the tree for a particular comparison. A visit cannot supply
// the page's filter, layout, traversal scope or ordering. The frozen records
// are borrowed until Restored copies them into the live tree.
type Visit struct {
	dirs      []string
	collapsed bool
	other     *workspacesnapshot.AppFilesModeReading
}

func (v Saved) Visit() Visit { return Visit{v.OpenDirs, v.TreeCollapsed, v.OtherFilesMode} }

func (v Saved) AtVisit(place Visit) Saved {
	v.OpenDirs, v.TreeCollapsed, v.OtherFilesMode = place.dirs, place.collapsed, place.other
	return v
}

// Save leaves out how the other list was left, which depends on what the page
// compares.
func (s State) Save() Saved {
	v := Saved{OpenDirs: s.KeptOpen(), TreeCollapsed: s.collapsed}
	v.FileFilter, v.AppFilesLayout, v.AppFilesOrder = s.options.Saved()
	return v
}

// Restored shows the list again as it was saved, before its files are read.
func (s State) Restored(v Saved, c gitread.Comparison) State {
	s.options = v.options()
	return s.restoreTree(v.Visit(), c)
}

func (v Saved) options() filelist.Options {
	return filelist.Restore(v.FileFilter, v.AppFilesLayout, v.AppFilesOrder)
}

func (s State) restoreTree(v Visit, c gitread.Comparison) State {
	s.collapsed = v.collapsed
	return s.closingAll().Opening(v.dirs...).WithLeft(c, v.other)
}

// Viewed returns to a list of the same page, with the order that is set now.
func (s State) Viewed(v Saved, c gitread.Comparison) State {
	s.options, s.collapsed = s.options.WithView(v.FileFilter, v.AppFilesLayout), v.TreeCollapsed
	return s.Opening(v.OpenDirs...).WithLeft(c, v.OtherFilesMode)
}

// Fresh lists everything, for something else that is shown.
func (s State) Fresh() State {
	s.options = s.options.WithView("", workspacesnapshot.AppFilesLayout{})
	s = s.closingAll()
	s.before, s.filtering, s.collapsed, s.other = nil, false, false, nil
	return s
}

// kept restores a list and saves it without a page around it.
type kept struct{ State }

func (s kept) Save() Saved {
	v := s.State.Save()
	if s.other != nil {
		v.OtherFilesMode = s.Left(s.other.value.Mode, s.other.comparison)
	}
	return v
}

func restoreKept(v Saved) kept { return kept{State{}.Restored(v, gitread.Comparison{})} }

// SavedInput is the editable copy stored in the page's input record.
type SavedInput struct{ FileFilter string }
type Input struct{ filter string }

func RestoreInput(v SavedInput) Input   { return Input{v.FileFilter} }
func (i Input) Save() SavedInput        { return SavedInput{i.filter} }
func (s State) Input() Input            { return Input{s.Options().Filter()} }
func (s State) WithInput(i Input) State { return s.WithOptions(s.Options().WithFilter(i.filter)) }
