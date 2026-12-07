package keyboardui

import (
	"github.com/egoist/mygo/ui"
	"slices"
	"time"
	"xggit/internal/blameui"
	"xggit/internal/commandui"
	"xggit/internal/filebodyui"
	"xggit/internal/filetreeui"
	"xggit/internal/historyui"
	"xggit/internal/keyboardview"
	"xggit/internal/logui"
	"xggit/internal/navigationui"
	"xggit/internal/searchui"
)

// Native UI components only: no interface or callback can hide a writable
// business object or executor in this registry.
type Components struct {
	Navigation *navigationui.Runtime
	History    *historyui.Runtime
	Files      *filetreeui.Runtime
	Blame      *blameui.Runtime
	Search     *searchui.Runtime
	FileBody   *filebodyui.Runtime
	Command    *commandui.Runtime
	Log        *logui.Runtime
}
type FocusReport struct {
	Current, Context, Identity string
	Consumed                   uint64
	Failed                     bool
	Restored                   bool
}

func (r *Runtime) Components(parts Components) { r.components = parts }
func (r *Runtime) Register(binding keyboardview.Binding) {
	if binding.Key != "" {
		r.bindings[binding.Key] = binding
	}
}
func (r *Runtime) RegisterOverlay(key string, element ui.Element) {
	if element.Valid() {
		r.overlays[key] = append(r.overlays[key], element)
	}
}
func (r *Runtime) OverlayIDs(key string) []uint64 {
	out := []uint64{}
	for _, element := range r.overlays[key] {
		if element.Valid() {
			out = append(out, element.ID())
		}
	}
	return out
}
func (r *Runtime) HasBinding(key string) bool { _, ok := r.bindings[key]; return ok }
func (r *Runtime) Current() (string, string)  { return r.current, r.context }
func (r *Runtime) focus(c *ui.Context, b keyboardview.Binding) bool {
	p := r.components
	switch b.Kind {
	case "sidebar":
		return p.Navigation != nil && p.Navigation.SidebarFocus(c, b.Scene)
	case "history":
		return p.History != nil && p.History.Focus(c, b.Scene)
	case "files":
		return p.Files != nil && p.Files.Focus(c, b.Scene)
	case "blame":
		return p.Blame != nil && p.Blame.Focus(c, b.Scene)
	case "search-results":
		return p.Search != nil && p.Search.Focus(c, b.Scene, "results")
	case "search-context":
		return p.Search != nil && p.Search.Focus(c, b.Scene, "context")
	case "filebody":
		if p.FileBody != nil {
			reading, ok := p.FileBody.Reading(b.Scene)
			return ok && reading.DocumentID == b.Document && p.FileBody.Focus(b.Scene)
		}
	case "command":
		return p.Command != nil && p.Command.FocusBody(b.Scene, b.Lifetime, b.Document)
	case "log":
		return p.Log != nil && p.Log.FocusBody(b.Scene, b.Document, b.Version)
	}
	return false
}
func (r *Runtime) focused(c *ui.Context, b keyboardview.Binding) bool {
	p := r.components
	switch b.Kind {
	case "sidebar":
		if p.Navigation != nil {
			v, ok := p.Navigation.SidebarReading(b.Scene)
			return ok && v.FocusWithin
		}
	case "history":
		return p.History != nil && p.History.FocusWithin(c, b.Scene)
	case "files":
		return p.Files != nil && p.Files.FocusWithin(c, b.Scene)
	case "blame":
		return p.Blame != nil && p.Blame.FocusWithin(c, b.Scene)
	case "search-results":
		return p.Search != nil && p.Search.FocusWithin(c, b.Scene, "results")
	case "search-context":
		return p.Search != nil && p.Search.FocusWithin(c, b.Scene, "context")
	case "filebody":
		return p.FileBody != nil && p.FileBody.FocusWithin(b.Scene)
	case "command":
		if p.Command != nil {
			v, ok := p.Command.BodyReading(b.Lifetime)
			return ok && v.Identity == b.Document && v.Focused
		}
	case "log":
		if p.Log != nil {
			v, ok := p.Log.BodyReading(b.Document)
			return ok && v.Version == b.Version && v.Focused
		}
	}
	return false
}
func (r *Runtime) observe(c *ui.Context) {
	r.current, r.context = "", ""
	keys := r.InputKeys()
	slices.Sort(keys)
	for _, key := range keys {
		if r.InputFocused(key) {
			r.current, r.context = key, key
			break
		}
	}
	keys = keys[:0]
	for key := range r.bindings {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		inside := false
		for _, overlay := range r.overlays[key] {
			inside = inside || overlay.Valid() && overlay.FocusWithin()
		}
		if inside {
			r.context = key
		}
		if r.current == "" && r.focused(c, r.bindings[key]) {
			r.current, r.context = key, key
		}
	}
}
func (r *Runtime) FinishFocus(c *ui.Context, request keyboardview.Request, restore string) FocusReport {
	report := FocusReport{Identity: request.Identity}
	if restore != "" {
		if _, ok := r.inputs[restore]; ok {
			report.Restored = r.FocusInput(restore, "")
		} else if binding, ok := r.bindings[restore]; ok {
			report.Restored = r.focus(c, binding)
		}
	}
	if request != r.retry {
		r.retry = request
		r.attempts = 0
	}
	if request.Key != "" {
		accepted := false
		if input, ok := r.inputs[request.Key]; ok && input.identity == request.Identity {
			accepted = r.FocusInput(request.Key, request.Identity)
		} else if target, ok := r.bindings[request.Key]; ok && target.Identity == request.Identity {
			accepted = r.focus(c, target)
		}
		if !accepted {
			report.Failed = true
			report.Consumed = request.Serial
		} else {
			r.attempts++
			c.After(0)
		}
	}
	r.observe(c)
	report.Current, report.Context = r.current, r.context
	if request.Key != "" && !report.Failed {
		if r.current == request.Key {
			report.Consumed = request.Serial
		} else if r.attempts >= 3 {
			report.Consumed = request.Serial
			report.Failed = true
		} else {
			c.After(time.Millisecond)
		}
	}
	return report
}
