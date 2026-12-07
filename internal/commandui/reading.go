package commandui

import (
	"slices"
	"xggit/internal/commandview"
)

type PaneReading struct {
	Scene               string
	Form, List, Details commandview.Reading
}

// FocusBody consumes native posture without advancing a business focus serial.
func (r *Runtime) FocusBody(scene, lifetime, identity string) bool {
	if r == nil {
		return false
	}
	var p *pane
	if r.library.scene == scene {
		p = &r.library
	} else if r.panel.scene == scene {
		p = &r.panel
	}
	if p == nil {
		return false
	}
	native := p.readers[lifetime]
	if native == nil || native.editor == nil || native.identity != identity || !native.binding.body.Loaded {
		return false
	}
	native.editor.RequestFocus()
	return true
}

// SourceOutcome acknowledges the editor instance and candidate that generated
// the request. It cannot replace a newer local input or another draft's editor.
func (r *Runtime) SourceOutcome(out commandview.SourceOutcome) bool {
	out = out.Detached()
	if r == nil || r.library.scene != out.Scene {
		return false
	}
	native := r.library.readers[out.Lifetime]
	if native == nil || native.editor.ReadOnly || native.identity != out.BeforeIdentity || native.editor.Buffer.String() != out.Candidate || uint64(native.editor.Buffer.Version()) != out.InputVersion {
		return false
	}
	if out.Accepted {
		if out.Text != out.Candidate {
			return false
		}
		native.identity = out.Identity
		native.binding.body.Identity = out.Identity
		native.binding.draftToken, native.binding.token = out.DraftToken, out.LibraryToken
	} else {
		native.editor.Buffer.Set(out.Text)
		native.editor.RestoreReading(out.Reading)
	}
	native.acceptedText = out.Text
	native.readingVersion, native.resetSerial = out.ReadingVersion, out.ResetSerial
	return true
}
func (r *Runtime) BodyReading(lifetime string) (BodyReading, bool) {
	if r == nil {
		return BodyReading{}, false
	}
	native := r.library.readers[lifetime]
	if native == nil {
		native = r.panel.readers[lifetime]
	}
	if native == nil {
		return BodyReading{}, false
	}
	return BodyReading{InputVersion: uint64(native.editor.Buffer.Version()), Identity: native.identity, Lifetime: lifetime, ReadingVersion: native.readingVersion, Text: native.editor.Buffer.String(), Reading: native.editor.SnapshotReading(), Focused: native.editor.Focused()}, true
}
func (r *Runtime) Readings() (PaneReading, PaneReading) {
	if r == nil {
		return PaneReading{}, PaneReading{}
	}
	reading := func(p *pane) PaneReading {
		return PaneReading{Scene: p.scene, Form: commandview.Reading{X: p.scroll.X, Y: p.scroll.Y, Version: p.scrollVersion}, List: commandview.Reading{X: p.list.X, Y: p.list.Y, Version: p.listVersion}, Details: commandview.Reading{X: p.details.X, Y: p.details.Y, Version: p.detailVersion}}
	}
	return reading(&r.panel), reading(&r.library)
}

func (p *pane) retainBodies(scene string, lifetimes []string) {
	if p.scene != scene {
		p.readers = nil
		return
	}
	for lifetime := range p.readers {
		if !slices.Contains(lifetimes, lifetime) {
			delete(p.readers, lifetime)
		}
	}
}

// Release drops only native component resources for the original rendered scene.
func (r *Runtime) Release(scene string) {
	if r == nil || scene == "" {
		return
	}
	if r.panel.scene == scene {
		r.panel = pane{}
	}
	if r.library.scene == scene {
		r.library = pane{}
	}
}
