// Package detailview contains detached workspace and commit-detail values.
package detailview

import (
	"github.com/egoist/mygo/ui"
	"slices"
)

type Reading struct{ X, Y float32 }
type Control struct {
	Key, Label, Tooltip, Icon string
	IconColor                 ui.Color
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
type Parent struct{ Label, Tooltip, Key string }
type Icon struct {
	Name string
	SVG  *ui.SVG
}
type Label struct{ Key, Text string }
type Workspace struct {
	MarkLayers                                        []int
	Scene, Token, Notice, RestorePath, RestoreError   string
	Restoring, HasHistory, DetailsHidden, DetailFocus bool
	History                                           float32
}
type CommitInfo struct {
	Font                            string
	FontSize                        float32
	OID, Author, Committer, Message []ui.Span
}

func (v CommitInfo) clone() CommitInfo {
	v.OID = slices.Clone(v.OID)
	v.Author = slices.Clone(v.Author)
	v.Committer = slices.Clone(v.Committer)
	v.Message = slices.Clone(v.Message)
	return v
}

type Values struct {
	CommitInfo                                                                                            CommitInfo
	BodyPlaceholder                                                                                       string
	Scene, Token, DocumentID                                                                              string
	ReadingVersion                                                                                        uint64
	Reading                                                                                               Reading
	Background, MenuBorder                                                                                ui.Color
	MenuDecorated                                                                                         bool
	CommentsOpen                                                                                          bool
	HasHistory, Empty, Disabled, Working, FilesHidden, InfoOpen                                           bool
	Files, CommitInfoHeight                                                                               float32
	Comparison, ComparisonTooltip, Subject, Message, OID, Author, AuthorTooltip, Date, DateTooltip, Error string
	ParentMenu, Info, Comments, CopyHash, CopyMessage, Expand                                             Control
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
	values.CommitInfo = values.CommitInfo.clone()
	return Snapshot{values: values, choices: slices.Clone(choices), menus: slices.Clone(menus), parents: slices.Clone(parents), icons: slices.Clone(icons), labels: slices.Clone(labels)}
}
func (s Snapshot) Values() Values {
	v := s.values
	v.CommitInfo = v.CommitInfo.clone()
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
