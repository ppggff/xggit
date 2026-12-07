package collaborationui

import "xggit/internal/stdwidgets"

import ()

// InputRuntime keeps only the mounted native composer and its detached target.
// Business ownership and persistence remain in the command host.
type InputRuntime struct {
	scene, titleValue, bodyValue string
	title, body                  stdwidgets.Observation
	search                       stdwidgets.Observation
	searchValue                  string
	hasTitle                     bool
}

func (r *InputRuntime) SearchPending(scene string) bool {
	if r == nil || scene == "" || r.scene != scene {
		return false
	}
	observation, ok := r.search.Capture()
	return ok && (observation.Composing || observation.Queued || observation.Text != r.searchValue)
}

type InputCapture struct {
	Scene, Title, Body          string
	Composing, Queued, Modified bool
}

func (r *InputRuntime) begin(m Model) {
	if r != nil {
		*r = InputRuntime{scene: m.Scene, titleValue: m.Draft.Title, bodyValue: m.Draft.Body}
	}
}
func (r *InputRuntime) ReadInput() (InputCapture, bool) {
	if r == nil || r.scene == "" {
		return InputCapture{}, false
	}
	body, ok := r.body.Capture()
	if !ok {
		return InputCapture{}, false
	}
	out := InputCapture{Scene: r.scene, Title: r.titleValue, Body: body.Text, Composing: body.Composing, Queued: body.Queued}
	if r.hasTitle {
		title, ok := r.title.Capture()
		if !ok {
			return InputCapture{}, false
		}
		out.Title = title.Text
		out.Composing = out.Composing || title.Composing
		out.Queued = out.Queued || title.Queued
	}
	out.Modified = out.Title != r.titleValue || out.Body != r.bodyValue
	return out, true
}
func firstInput(rs []*InputRuntime) *InputRuntime {
	if len(rs) > 0 {
		return rs[0]
	}
	return nil
}

func (r *InputRuntime) Clear() {
	if r != nil {
		*r = InputRuntime{}
	}
}
