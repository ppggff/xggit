package filebodyview

import (
	"github.com/egoist/mygo/ui"
	"slices"
)

type Control struct {
	Key, Label, Tooltip, Icon string
	Disabled, Selected        bool
}
type MenuItem struct {
	Key, Label                   string
	Disabled, Checked, Separator bool
	Children                     []MenuItem
}
type Choice struct {
	Key, Label string
	Selected   bool
}
type Icon struct {
	Name  string
	Image *ui.SVG
	Color ui.Color
}
type Surface struct {
	ArtifactSummary, RecordedLabel, HeadLabel, RecordedShort, HeadShort                                                                       string
	PreviewLabel, ResetLabel                                                                                                                  string
	ImageFit                                                                                                                                  bool
	Fit                                                                                                                                       Control
	CopyHeaderLabel, CopySectionLabel                                                                                                         string
	PathMenu                                                                                                                                  []MenuItem
	FileStats                                                                                                                                 string
	ImageData                                                                                                                                 string
	Path, BasePath, PathHint, FileMenuLabel, OptionsLabel, SidesLabel, SeparatorLabel                                                         string
	Error, ErrorTip, Message, EmptyText, EmptyTitle                                                                                           string
	HideContent, Loading, Markdown, TOC, HasImage                                                                                             bool
	LargeNotice, SelectedSize, LimitNotice                                                                                                    string
	ModuleTitle, ModulePath, Recorded, Head, ModuleState, ModuleMissing, ModuleError                                                          string
	Zoom, ImageX, ImageY                                                                                                                      float32
	EmptyAction, Columns, Panel, Ignore, Full, Collapse, Previous, Next, Load, ZoomIn, ZoomOut, ZoomReset, CopyRecorded, CopyHead, OpenModule Control
	Views, Sides                                                                                                                              []Choice
	FileMenu, Options                                                                                                                         []MenuItem
	Icons                                                                                                                                     []Icon
}

func cloneMenu(items []MenuItem) []MenuItem {
	items = slices.Clone(items)
	for i := range items {
		items[i].Children = cloneMenu(items[i].Children)
	}
	return items
}
func cloneSurface(s Surface) Surface {
	s.PathMenu = cloneMenu(s.PathMenu)
	s.Views = slices.Clone(s.Views)
	s.Sides = slices.Clone(s.Sides)
	s.FileMenu = cloneMenu(s.FileMenu)
	s.Options = cloneMenu(s.Options)
	s.Icons = slices.Clone(s.Icons)
	return s
}
func (s Snapshot) WithSurface(surface Surface) Snapshot { s.surface = cloneSurface(surface); return s }
func (s Snapshot) Surface() Surface                     { return cloneSurface(s.surface) }
