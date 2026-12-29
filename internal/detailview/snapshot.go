// Package detailview contains detached workspace and commit-detail values.
package detailview

import (
	"slices"
	"xggit/internal/viewui"

	"github.com/egoist/mygo/ui"
)

type Reading struct{ X, Y float32 }
type Control struct {
	Count                     string
	Key, Label, Tooltip, Icon string
	IconColor                 ui.Color
	Marker                    ui.Color // Background that points at a match inside the closed panel.
	Disabled, Selected        bool
}
type Choice struct {
	Group   string
	Control Control
}
type MenuItem struct {
	Menu      string
	Control   Control
	Separator bool
}
type Parent struct{ Label, Display, Tooltip, Key, MenuKey, Current string }
type Icon struct {
	Name string
	SVG  *ui.SVG
}
type Label struct{ Key, Text string }
type Workspace struct {
	CommentsOpen                                      bool
	CompactHistory                                    bool
	MarkLayers                                        []int
	Scene, Token, Notice, RestorePath, RestoreError   string
	Restoring, HasHistory, DetailsHidden, DetailFocus bool
	History                                           float32
}
type ComparisonRow struct {
	Side, Hash, OID, Subject string
}
type ComparisonInfo struct {
	Author, Date string
	Title        string
	Parents      []string
	Info         CommitInfo
}

// IdentityLine is one person of a commit. Text holds the name and address and
// Date the time, both with their search marks.
type IdentityLine struct {
	Role, Name, Email, Full string
	Text, Date              []ui.Span
}
type CommitInfo struct {
	Compact                         [2]IdentityLine
	Combined                        bool
	Font                            string
	FontSize                        float32
	OID, Author, Committer, Message []ui.Span
}

func (v CommitInfo) clone() CommitInfo {
	for i, line := range v.Compact {
		v.Compact[i].Text, v.Compact[i].Date = slices.Clone(line.Text), slices.Clone(line.Date)
	}
	v.OID = slices.Clone(v.OID)
	v.Author = slices.Clone(v.Author)
	v.Committer = slices.Clone(v.Committer)
	v.Message = slices.Clone(v.Message)
	return v
}

type Values struct {
	Metadata                                                                                                           Control
	PendingLabel, EmptyChanges                                                                                         string
	Font                                                                                                               string
	FontSize                                                                                                           float32
	CommitInfo                                                                                                         CommitInfo
	ComparedInfo                                                                                                       [2]ComparisonInfo
	Compared                                                                                                           [2]ComparisonRow
	Swap                                                                                                               Control
	BodyPlaceholder                                                                                                    string
	Scene, Token, DocumentID                                                                                           string
	ReadingVersion                                                                                                     uint64
	Reading                                                                                                            Reading
	Background, MenuBorder                                                                                             ui.Color
	MenuDecorated                                                                                                      bool
	CommentsHeaderOnly, CommentsFit, CommentsOpen                                                                      bool
	HasHistory, Empty, Disabled, Frozen, Working, FilesHidden, InfoOpen, ListOnly                                      bool
	Files, CommitInfoHeight                                                                                            float32
	Comparison, ComparisonTooltip, Subject, Message, OID, Author, AuthorEmail, AuthorTooltip, Date, DateTooltip, Error string
	Avatars                                                                                                            viewui.Avatars
	ParentMenu, Info, Comments, CopyHash, CopyMessage, Expand                                                          Control
}
type Snapshot struct {
	values  Values
	choices []Choice
	menus   []MenuItem
	parents []Parent
	icons   []Icon
	labels  []Label
}

func New(values Values, choices []Choice, menus []MenuItem, parents []Parent, icons []Icon, labels []Label) Snapshot {
	return Snapshot{values: cloneValues(values), choices: slices.Clone(choices), menus: slices.Clone(menus), parents: slices.Clone(parents), icons: slices.Clone(icons), labels: slices.Clone(labels)}
}
func (s Snapshot) Values() Values {
	return cloneValues(s.values)
}
func cloneValues(v Values) Values {
	v.CommitInfo = v.CommitInfo.clone()
	for i, item := range v.ComparedInfo {
		v.ComparedInfo[i].Info = item.Info.clone()
		v.ComparedInfo[i].Parents = slices.Clone(item.Parents)
	}
	return v
}
func (s Snapshot) Choices(group string) []Control {
	out := []Control{}
	for _, item := range s.choices {
		if item.Group == group {
			out = append(out, item.Control)
		}
	}
	return out
}
func (s Snapshot) Menu(name string) []MenuItem {
	out := []MenuItem{}
	for _, item := range s.menus {
		if item.Menu == name {
			out = append(out, item)
		}
	}
	return out
}
func (s Snapshot) Parents() []Parent { return slices.Clone(s.parents) }
func (s Snapshot) Icon(name string) *ui.SVG {
	for _, icon := range s.icons {
		if icon.Name == name {
			return icon.SVG
		}
	}
	return nil
}
func (s Snapshot) Text(key string) string {
	for _, label := range s.labels {
		if label.Key == key {
			return label.Text
		}
	}
	return key
}

// ReportTarget contains only the scalar facts needed to validate an
// action. Rechecking a frame must not copy a commit's text or parents.
type ReportTarget struct {
	Scene, OID         string
	InfoOpen, Disabled bool
}

func (s Snapshot) ReportTarget() ReportTarget {
	return ReportTarget{Scene: s.values.Scene, OID: s.values.OID, InfoOpen: s.values.InfoOpen, Disabled: s.values.Disabled}
}
