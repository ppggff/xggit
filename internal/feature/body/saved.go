package body

import "maps"

// Saved belongs to the page. The file identity stays with the reading target.
type Saved struct {
	ArtifactKind string
	DiffContext  string
	FullContext  bool
}

func Restore(v Saved) State {
	return State{artifact: v.ArtifactKind, context: v.DiffContext, full: v.FullContext}
}
func (s State) Save() Saved { return Saved{s.artifact, s.context, s.full} }
func (s State) Restored(v Saved) State {
	return s.WithContext(ValidContext(v.DiffContext), v.FullContext).WithArtifact(v.ArtifactKind, s.name)
}

// Preview is restored in two stages. Image geometry is independent of the
// document. The outline and diagrams need a verified file and source digest.
type Preview struct {
	ImageX, ImageY       float32
	MarkdownX, MarkdownY float32
	TOCOpen              bool
	TOCFilter            string
	DiagramModes         map[string]string `json:",omitempty"`
	Zoom                 float32
	ImageFit             bool `json:",omitempty"`
}
type savedPreview struct{ value Preview }

func RestorePreview(v Preview) savedPreview {
	v.DiagramModes = maps.Clone(v.DiagramModes)
	return savedPreview{v}
}
func (s savedPreview) Save() Preview {
	v := s.value
	v.DiagramModes = maps.Clone(v.DiagramModes)
	return v
}
func (s State) Preview() Preview {
	v := Preview{ImageX: s.x, ImageY: s.y, Zoom: s.zoom, ImageFit: s.fit}
	if o := s.outline; o != nil {
		v.DiagramModes = s.Diagrams()
		v.MarkdownX, v.MarkdownY = o.x, o.y
		v.TOCOpen, v.TOCFilter = o.open, o.filter
	}
	return v
}
