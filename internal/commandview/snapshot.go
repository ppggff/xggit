// Package commandview contains detached command-console presentation. It does
// not expose the command registry, definition store, draft, run or editor owner.
package commandview

import "xggit/internal/stdreader"

import (
	"maps"
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type ActionKind uint8

const (
	ClosePanel ActionKind = iota + 1
	OpenPanel
	OpenNavigator
	OpenLibrary
	QueryState
	CopyResult
	SelectCommand
	EditField
	Execute
	CancelSequence
	ExpandOutput
	CloseLibrary
	LibraryFilter
	LibrarySelect
	OpenForm
	NewDefinition
	EditDefinition
	ArchiveDefinition
	SaveDefinition
	DiscardDefinition
	EditorAction
	OpenTemplates
	ReaderAction
)

type Choice struct {
	ID, Label, Reason string
}
type Field struct {
	Name, Label, Title, Value, Kind, Lifetime string
	Choices, Suggestions                      []Choice
}
type Line struct {
	Parameter, Options   string
	Size                 float32
	Text, Font           string
	Depth                int
	Muted, Warning, Bold bool
}
type Row struct {
	ID, Title, Label string
}
type Note struct {
	Start, End      int
	Message, Source string
}
type Reading struct {
	X, Y    float32
	Version uint64
}
type Body struct {
	WrapOutput                                                bool
	Identity, Lifetime, Source, Text, Label, FontFamily       string
	FindKey, GoToKey, FocusKind                               string
	ReadingVersion, ResetSerial, FocusSerial, BodyFocusSerial uint64
	FontSize                                                  float32
	TabSize                                                   int
	Loaded, ReadOnly, Reveal                                  bool
	Reading                                                   stdreader.ReadingState
	Theme                                                     editor.Theme
	Notes                                                     []Note
}
type Panel struct {
	Scene, Token, CommandID, CommandLabel, Disabled, Scope string
	ChoiceToken, ExecuteToken, ResultToken                 string
	Caption, Error, Sequence, CurrentStep                  string
	SequenceID, OutputToken, OutputHint                    string
	Open, Running, SequenceRunning                         bool
	HasResult, OutputLimited, OutputExpanded               bool
	Reading                                                Reading
	Fields                                                 []Field
	Commands                                               []Choice
}

// Gesture is shared by native widget identity and delivery checks. A scene
// is already unique to a panel session. Only actions addressing a more
// specific object need its version as well.
func (p Panel) Gesture(kind ActionKind) string {
	switch kind {
	case ClosePanel, QueryState:
		return p.Scene
	case SelectCommand, OpenLibrary:
		return p.ChoiceToken
	case EditField:
		return p.Token
	case Execute:
		return p.ExecuteToken
	case CopyResult, ExpandOutput, ReaderAction, OpenNavigator, OpenPanel:
		// The last two originate in shortcuts on the output reader.
		return p.ResultToken
	case CancelSequence:
		if p.SequenceRunning {
			return p.Scene + ":sequence:" + p.SequenceID
		}
	}
	return ""
}

type Library struct {
	InsertTarget                                                 string
	RevealSerial                                                 uint64
	NoRowHover                                                   bool
	Metadata                                                     string
	ArchiveDisabled                                              bool
	Kinds, Sources                                               []Choice
	Scene, Token, Query, QueryLifetime, Kind, Source, Selected   string
	Open, Missing, User                                          bool
	List, Details                                                Reading
	Rows                                                         []Row
	Information                                                  []Line
	Title, Subtitle, Shortcut, Disabled                          string
	CanEdit, CanCopy, CanArchive, CanRestore, CanInsert, CanOpen bool
	Revision                                                     string
}
type Definition struct {
	ID, Token, Shortcut, RunDisabled, Issue string
	IssueLine                               int
	Visible, Folded, CanSave                bool
}
type Style struct {
	MenuDecorated, InputDecorated, PrimaryDecorated              bool
	MenuBorder, InputBorder                                      ui.Color
	PrimaryBackground, PrimaryHover, PrimaryPressed, PrimaryText ui.Color
}
type Icon struct {
	Name  string
	Image *ui.SVG
	Color ui.Color
}
type Values struct {
	LiveBodies []string
	Panel      Panel
	Library    Library
	Definition Definition
	Output     Body
	Source     Body
	Style      Style
}

// SourceOutcome acknowledges one exact native edit. It updates component
// bookkeeping only; commands and the accepted draft remain owned by Core.
type SourceOutcome struct {
	InputVersion                              uint64
	Scene, Lifetime, BeforeIdentity, Identity string
	Candidate, Text, DraftToken, LibraryToken string
	ReadingVersion, ResetSerial               uint64
	Accepted                                  bool
	Reading                                   stdreader.ReadingState
}

func (s SourceOutcome) Detached() SourceOutcome {
	s.Reading = cloneBody(Body{Reading: s.Reading}).Reading
	return s
}

type Snapshot struct {
	values Values
	icons  []Icon
	labels map[string]string
}

func cloneBody(body Body) Body {
	body.Reading.Selections = slices.Clone(body.Reading.Selections)
	body.Reading.FindScope = slices.Clone(body.Reading.FindScope)
	body.Reading.Folds = slices.Clone(body.Reading.Folds)
	if body.Reading.GoToOrigin != nil {
		origin := *body.Reading.GoToOrigin
		body.Reading.GoToOrigin = &origin
	}
	body.Notes = slices.Clone(body.Notes)
	return body
}
func cloneValues(value Values) Values {
	value.LiveBodies = slices.Clone(value.LiveBodies)
	value.Panel.Fields = slices.Clone(value.Panel.Fields)
	for i := range value.Panel.Fields {
		value.Panel.Fields[i].Choices = slices.Clone(value.Panel.Fields[i].Choices)
		value.Panel.Fields[i].Suggestions = slices.Clone(value.Panel.Fields[i].Suggestions)
	}
	value.Panel.Commands = slices.Clone(value.Panel.Commands)
	value.Library.Rows = slices.Clone(value.Library.Rows)
	value.Library.Kinds = slices.Clone(value.Library.Kinds)
	value.Library.Sources = slices.Clone(value.Library.Sources)
	value.Library.Information = slices.Clone(value.Library.Information)
	value.Source, value.Output = cloneBody(value.Source), cloneBody(value.Output)
	return value
}
func New(values Values, icons []Icon, labels map[string]string) Snapshot {
	return Snapshot{values: cloneValues(values), icons: slices.Clone(icons), labels: maps.Clone(labels)}
}
func (s Snapshot) Values() Values { return cloneValues(s.values) }
func (s Snapshot) Icon(name string) Icon {
	for _, icon := range s.icons {
		if icon.Name == name {
			return icon
		}
	}
	return Icon{}
}
func (s Snapshot) Text(key string) string {
	if text, ok := s.labels[key]; ok {
		return text
	}
	return key
}
