// Package body owns a file's document, reading position and preview choices.
// The application binds the native readers and coordinates a new document
// with the commit details, file list and discussion.
package body

import (
	"maps"
	"slices"
	"strconv"

	"xggit/internal/filebodyview"
	"xggit/internal/filecontent"
	"xggit/internal/filereading"
	"xggit/internal/gitread"
	"xggit/internal/preferences"
)

// State separates the published document from the position being edited.
// The model identifies the document across scroll reports. Its text indexes
// are shared, but changes to the reading never modify the model.
type State struct {
	model          *filereading.Model
	pose           *filebodyview.Reading
	raw            string
	loaded         bool
	image          string
	headers        *filecontent.DiffHeaders
	module         *gitread.SubmoduleInfo
	large          bool
	size, diffSize int64
	artifact, name string
	full           bool
	context        string
	zoom           float32
	fit            bool
	x, y           float32
	outline        *Outline
	diagrams       map[string]string
}

func New() State                          { return State{zoom: 1} }
func (s State) Model() *filereading.Model { return s.model }
func (s State) Reading() filebodyview.Reading {
	if s.pose != nil {
		return filebodyview.CloneReading(*s.pose)
	}
	if s.model != nil {
		return s.model.Reading()
	}
	return filebodyview.Reading{}
}
func (s State) WithReading(v filebodyview.Reading) State {
	next := filebodyview.CloneReading(v)
	s.pose = &next
	return s
}
func (s State) Raw() []byte {
	if !s.loaded {
		return nil
	}
	return []byte(s.raw)
}
func (s State) Text() string                      { return s.raw }
func (s State) Loaded() bool                      { return s.loaded }
func (s State) Image() string                     { return s.image }
func (s State) Headers() *filecontent.DiffHeaders { return s.headers }
func (s State) HasModule() bool                   { return s.module != nil }
func (s State) Module() *gitread.SubmoduleInfo    { return copyModule(s.module) }
func (s State) Large() bool                       { return s.large }
func (s State) Size() int64                       { return s.size }
func (s State) DiffSize() int64                   { return s.diffSize }
func (s State) ArtifactKind() string              { return s.artifact }
func (s State) ArtifactName() string              { return s.name }
func (s State) Full() bool                        { return s.full }
func (s State) Context() string                   { return s.context }
func (s State) Zoom() float32                     { return s.zoom }
func (s State) Fit() bool                         { return s.fit }
func (s State) X() float32                        { return s.x }
func (s State) Y() float32                        { return s.y }
func (s State) Outline() *Outline                 { return s.outline }
func (s State) Diagrams() map[string]string       { return maps.Clone(s.diagrams) }

func (s State) WithModel(m *filereading.Model) State { s.model, s.pose = m, nil; return s }
func (s State) WithRaw(raw []byte) State             { s.loaded, s.raw = raw != nil, string(raw); return s }
func (s State) WithArtifact(kind, name string) State { s.artifact, s.name = kind, name; return s }
func (s State) WithContext(context string, full bool) State {
	s.context, s.full = context, full
	return s
}
func (s State) WithFull(full bool) State               { s.full = full; return s }
func (s State) WithZoom(zoom float32, fit bool) State  { s.zoom, s.fit = zoom, fit; return s }
func (s State) At(x, y float32) State                  { s.x, s.y = x, y; return s }
func (s State) WithOutline(o *Outline) State           { s.outline = o; return s }
func (s State) WithDiagrams(v map[string]string) State { s.diagrams = maps.Clone(v); return s }
func (s State) WithNotice(m *gitread.SubmoduleInfo, large bool, size, diff int64) State {
	s.module, s.large, s.size, s.diffSize = copyModule(m), large, size, diff
	return s
}

// Cleared keeps page preferences while releasing the previous file.
func (s State) Cleared() State {
	return State{artifact: s.artifact, name: s.name, full: s.full, context: s.context, zoom: s.zoom, fit: s.fit, x: s.x, y: s.y}
}

func (s State) WithContent(v *filecontent.Content, instance uint64) State {
	s = s.WithModel(v.Model)
	s.image = v.ImageData
	if v.NoticeOnly {
		return s.WithNotice(v.Module, v.Large, v.FileSize, v.DiffSize)
	}
	s.headers = v.Headers
	s.outline = NewOutline(v.Outline, instance)
	return s.WithRaw(v.Raw)
}

// Shown freezes the document and its last visible pose for the old detail.
func (s State) Shown(pose filebodyview.Reading) State {
	if s.model != nil {
		s.model = s.model.Clone()
		s = s.WithReading(pose)
	}
	return s
}

func ValidContext(value string) string {
	if slices.Contains(preferences.DiffContexts, value) {
		return value
	}
	return ""
}
func (s State) EffectiveContext(fallback string) string {
	if s.full {
		return "full"
	}
	if s.context != "" {
		return preferences.DiffContext(s.context)
	}
	return fallback
}

// Outline holds the immutable parsed source and the position of its panel.
type Outline struct {
	source            *filecontent.Outline
	instance, version uint64
	open              bool
	filter            string
	target            int
	x, y              float32
}

func NewOutline(v *filecontent.Outline, instance uint64) *Outline {
	if v == nil {
		return nil
	}
	copy := *v
	copy.Headings = slices.Clone(v.Headings)
	copy.Blocks = slices.Clone(v.Blocks)
	copy.Diagrams = slices.Clone(v.Diagrams)
	return &Outline{source: &copy, instance: instance, target: -1}
}
func (o *Outline) Instance() uint64                  { return o.instance }
func (o *Outline) Source() string                    { return o.source.Source }
func (o *Outline) Headings() []filecontent.Heading   { return slices.Clone(o.source.Headings) }
func (o *Outline) Blocks() []filecontent.CodeBlock   { return slices.Clone(o.source.Blocks) }
func (o *Outline) Diagrams() []filecontent.CodeBlock { return slices.Clone(o.source.Diagrams) }
func (o *Outline) Version() uint64                   { return o.version }
func (o *Outline) Open() bool                        { return o.open }
func (o *Outline) Filter() string                    { return o.filter }
func (o *Outline) Target() int                       { return o.target }
func (o *Outline) X() float32                        { return o.x }
func (o *Outline) Y() float32                        { return o.y }
func (s State) Scrolled(x, y float32, consumed bool) State {
	if s.outline == nil {
		return s
	}
	o := *s.outline
	o.x, o.y = x, y
	if consumed {
		o.target = -1
	}
	s.outline = &o
	return s
}
func (s State) WithPanel(open bool, filter string, target int) State {
	o := *s.outline
	o.open, o.filter, o.target = open, filter, target
	s.outline = &o
	return s
}
func (s State) RestoredPanel(open bool, filter string, x, y float32, modes map[string]string) State {
	if s.outline == nil {
		return s
	}
	o := *s.outline
	o.x, o.y, o.open, o.filter, o.target = x, y, open, filter, -1
	o.version++
	s.outline = &o
	s.diagrams = s.ValidModes(modes)
	return s
}
func DiagramKey(index int, key string) string { return strconv.Itoa(index) + ":" + key }
func (s State) Diagram(index int, key string) string {
	if s.diagrams[DiagramKey(index, key)] == "source" {
		return "source"
	}
	return "graph"
}
func (s State) ValidModes(saved map[string]string) map[string]string {
	out := map[string]string{}
	if s.outline != nil {
		for _, d := range s.outline.source.Diagrams {
			key := DiagramKey(d.Index, d.Key)
			if saved[key] == "source" && len(out) < 128 {
				out[key] = "source"
			}
		}
	}
	return out
}

func (s State) WithHeaders(h *filecontent.DiffHeaders) State { s.headers = h; return s }
func (s State) WithDiagram(key, mode string) State {
	s.diagrams = maps.Clone(s.diagrams)
	if s.diagrams == nil {
		s.diagrams = map[string]string{}
	}
	if mode == "graph" {
		delete(s.diagrams, key)
	} else {
		s.diagrams[key] = mode
	}
	return s
}
func (o *Outline) Scroll() [2]float32 { return [2]float32{o.x, o.y} }

func copyModule(v *gitread.SubmoduleInfo) *gitread.SubmoduleInfo {
	if v == nil {
		return nil
	}
	copy := *v
	return &copy
}

// WithPageContext updates the unfolding option while preserving the
// reader's independent cursors. Keep a matching, already-owned pose.
func (s State) WithPageContext(fallback string) State {
	if s.model == nil {
		return s
	}
	expanded := s.EffectiveContext(fallback) == "full"
	if s.pose != nil && s.pose.Diff.ExpandUnchanged == expanded {
		return s
	}
	pose := s.Reading()
	pose.Diff.ExpandUnchanged = expanded
	s.pose = &pose
	return s
}
