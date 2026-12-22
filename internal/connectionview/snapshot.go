// Package connectionview describes repository opening and catalog management
// without exposing writable catalog, settings, repository or execution objects.
package connectionview

import "xggit/internal/stdwidgets"

import (
	"github.com/egoist/mygo/ui"
	"maps"
	"slices"
)

type ActionKind uint8

const (
	EditField ActionKind = iota + 1
	ChooseSavedSSH
	CloseSSH
	ProbeSSH
	OpenSSH
	CancelJob
	ChangeSection
	FilterQuery
	FilterMode
	FilterOrder
	RevealSelection
	SelectRow
	ActivateRow
	NewEntry
	CloseCatalog
	SaveRepository
	SaveAndOpenRepository
	ActivateRepository
	UseSource
	SelectSource
	MoveRepository
	CloseRepository
	ArchiveRepository
	RestoreRepository
	ConfigureProfile
	ProbeProfile
	RemoveProfile
	FollowReference
	OpenLocal
	OpenCatalog
	OpenRecentLocal
	OpenSSHHelp
	BrowseFolder
	OpenBrowsedRepository
	BrowseCatalogPath
)

type FieldKind uint8

const (
	TextField FieldKind = iota + 1
	MenuField
	ToggleField
)

type Choice struct {
	Value, Label string
	Disabled     bool
}
type Field struct {
	Invalid                                                                           bool
	Error                                                                             string
	Name, Label, Value, Caption, Accessible, Placeholder, InputKey, Lifetime, Tooltip string
	Kind                                                                              FieldKind
	Fill, Standalone, Disabled, Browse                                                bool
	Choices                                                                           []Choice
}
type Button struct {
	Kind                          ActionKind
	Value, Label, Accessible, Key string
	Confirm, Description, Reason  string
	Primary, Disabled             bool
	Group                         uint8
}
type Menu struct {
	Kind        ActionKind
	Key, Label  string
	AfterField  string
	AfterFields bool
	Choices     []Choice
}
type Row struct {
	ID, Name, Detail, Group    string
	Kind, Modified             string
	Favorite, Archived, Active bool
}
type Job struct {
	Identity, Error, ErrorDetail string
	Busy, Cancel                 bool
}
type Reading struct {
	Position stdwidgets.ListPosition
	X, Y     float32
	Version  uint64
}
type Style struct {
	MenuDecorated, InputDecorated, PrimaryDecorated                                       bool
	MenuBorder, InputBorder, Primary, PrimaryHover, PrimaryPressed, PrimaryText, LinkText ui.Color
}
type Icon struct {
	Name  string
	Image *ui.SVG
	Color ui.Color
}
type Values struct {
	DraftPath, BrowserErrorDetail                                       string
	RevealAll, AddressInvalid                                           bool
	BrowserPath, BrowserHint, BrowserCount, BrowserTarget, BrowserOrder string
	AddressPending, SelectionLost, FilterActive                         bool
	Outside, Dirty                                                      bool
	SavedSource, EditorStatus, MoveHint                                 string

	NoRowHover                                                                                                          bool
	Scene, PanelToken, DraftToken, Target, ProfileKind, Section, Query, Mode, Order, Selected, QueryLifetime, RowsToken string
	Open, Available, Busy, EditorDisabled                                                                               bool
	EditorTitle, Error, InteractionError, CheckVersion, Validation, ProbeVersion                                        string
	ProbeDisabled, OpenDisabled                                                                                         bool
	BrowserPicking                                                                                                      bool
	BrowserShowHidden                                                                                                   bool
	Reading                                                                                                             Reading
	Style                                                                                                               Style
	ProbeJob, OpenJob, Job                                                                                              Job
}
type Snapshot struct {
	values  Values
	fields  []Field
	rows    []Row
	buttons []Button
	menus   []Menu
	labels  map[string]string
	icons   []Icon
}

func cloneFields(fields []Field) []Field {
	fields = slices.Clone(fields)
	for i := range fields {
		fields[i].Choices = slices.Clone(fields[i].Choices)
	}
	return fields
}
func cloneMenus(menus []Menu) []Menu {
	menus = slices.Clone(menus)
	for i := range menus {
		menus[i].Choices = slices.Clone(menus[i].Choices)
	}
	return menus
}
func New(values Values, fields []Field, rows []Row, buttons []Button, menus []Menu, labels map[string]string, icons []Icon) Snapshot {
	return Snapshot{values: values, fields: cloneFields(fields), rows: slices.Clone(rows), buttons: slices.Clone(buttons), menus: cloneMenus(menus), labels: maps.Clone(labels), icons: slices.Clone(icons)}
}
func (s Snapshot) Values() Values    { return s.values }
func (s Snapshot) Fields() []Field   { return cloneFields(s.fields) }
func (s Snapshot) Rows() []Row       { return slices.Clone(s.rows) }
func (s Snapshot) Buttons() []Button { return slices.Clone(s.buttons) }
func (s Snapshot) Menus() []Menu     { return cloneMenus(s.menus) }
func (s Snapshot) Text(key string) string {
	if value, ok := s.labels[key]; ok {
		return value
	}
	return key
}
func (s Snapshot) Icon(name string) Icon {
	for _, icon := range s.icons {
		if icon.Name == name {
			return icon
		}
	}
	return Icon{}
}
