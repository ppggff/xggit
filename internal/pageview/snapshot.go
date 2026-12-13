// Package pageview contains detached page chrome, message and Tag projections.
package pageview

import (
	"github.com/egoist/mygo/ui"
	"slices"
)

type Control struct {
	IconColor                 ui.Color
	Key, Label, Tooltip, Icon string
	Disabled, Selected        bool
}
type Label struct{ Key, Text string }
type Icon struct {
	Name string
	SVG  *ui.SVG
}
type Tab struct {
	Incarnation                                     uint64
	ID, Title, Tooltip, Notice, ActivateKey, TopKey string
	CloseMenu                                       [3]Control
}
type HeaderValues struct {
	Font                                                                              string
	FontSize                                                                          float32
	MarksLabel                                                                        string
	MenuDecorated                                                                     bool
	MenuBorder                                                                        ui.Color
	Scene, Token, TabsIdentity, TabsScene, ActiveID, Notice, LocateError, RecentError string
	Back, Forward, Close, Task                                                        Control
}
type MarkMenu struct {
	Clear        Control
	Descriptions []string
	Saves        []MarkSaveMenu
}
type MarkSaveMenu struct {
	Label   string
	Choices []Control
}
type Header struct {
	markMenu []MarkMenu
	values   HeaderValues
	tabs     []Tab
	icons    []Icon
}

func NewHeader(values HeaderValues, tabs []Tab, icons []Icon) Header {
	return Header{values: values, tabs: slices.Clone(tabs), icons: slices.Clone(icons)}
}
func (h Header) Values() HeaderValues { return h.values }
func (h Header) Tabs() []Tab          { return slices.Clone(h.tabs) }
func (h Header) WithMarkMenu(marks []MarkMenu) Header {
	h.markMenu = cloneMarkMenu(marks)
	return h
}
func (h Header) MarkMenu() []MarkMenu { return cloneMarkMenu(h.markMenu) }
func cloneMarkMenu(marks []MarkMenu) []MarkMenu {
	out := slices.Clone(marks)
	for i := range out {
		out[i].Descriptions = slices.Clone(out[i].Descriptions)
		out[i].Saves = slices.Clone(out[i].Saves)
		for j := range out[i].Saves {
			out[i].Saves[j].Choices = slices.Clone(out[i].Saves[j].Choices)
		}
	}
	return out
}
func (h Header) Icon(name string) *ui.SVG { return icon(h.icons, name) }

type Reading struct{ X, Y float32 }
type MessageValues struct {
	Scene, Token, OID, Message, People string
	Open                               bool
	Reading                            Reading
	CopyHash, CopyMessage, Close       Control
}
type Message struct {
	values MessageValues
	labels []Label
	icons  []Icon
}

func NewMessage(values MessageValues, labels []Label, icons []Icon) Message {
	return Message{values: values, labels: slices.Clone(labels), icons: slices.Clone(icons)}
}
func (m Message) Values() MessageValues    { return m.values }
func (m Message) Text(key string) string   { return label(m.labels, key) }
func (m Message) Icon(name string) *ui.SVG { return icon(m.icons, name) }

type TagInfo struct {
	Raw                                            bool
	Name, OID, Target, TargetType, Tagger, Message string
	Annotated                                      bool
}
type TagValues struct {
	ReadingVersion                  uint64
	Scene, Token, DocumentID, Error string
	Ready                           bool
	Info                            TagInfo
	Reading                         Reading
	CopyObject, CopyTarget, Locate  Control
}
type Tag struct {
	values TagValues
	labels []Label
	icons  []Icon
}

func NewTag(values TagValues, labels []Label, icons []Icon) Tag {
	return Tag{values: values, labels: slices.Clone(labels), icons: slices.Clone(icons)}
}
func (t Tag) Values() TagValues        { return t.values }
func (t Tag) Text(key string) string   { return label(t.labels, key) }
func (t Tag) Icon(name string) *ui.SVG { return icon(t.icons, name) }
func label(labels []Label, key string) string {
	for _, label := range labels {
		if label.Key == key {
			return label.Text
		}
	}
	return key
}
func icon(icons []Icon, name string) *ui.SVG {
	for _, icon := range icons {
		if icon.Name == name {
			return icon.SVG
		}
	}
	return nil
}
