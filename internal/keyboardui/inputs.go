// Package keyboardui owns current-pass native input and global focus posture.
package keyboardui

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"xggit/internal/keyboardview"
)

type nativeInput struct {
	identity string
	element  ui.Element
}
type InputReport struct {
	Current                         string
	FocusRestored, FocusInterrupted bool
	Poses                           []keyboardview.InputPose
	Installed                       []string
}
type Runtime struct {
	inputs           map[string]nativeInput
	components       Components
	bindings         map[string]keyboardview.Binding
	overlays         map[string][]ui.Element
	retry            keyboardview.Request
	attempts         int
	current, context string
}

func New() *Runtime {
	return &Runtime{inputs: map[string]nativeInput{}, bindings: map[string]keyboardview.Binding{}, overlays: map[string][]ui.Element{}}
}
func (r *Runtime) Begin() {
	clear(r.inputs)
	clear(r.bindings)
	clear(r.overlays)
	r.components = Components{}
}
func (r *Runtime) RegisterInput(key, identity string, element ui.Element) {
	if key != "" && element.Valid() {
		r.inputs[key] = nativeInput{identity: identity, element: element}
	}
}
func (r *Runtime) InputKeys() []string {
	out := make([]string, 0, len(r.inputs))
	for key := range r.inputs {
		out = append(out, key)
	}
	return out
}
func (r *Runtime) InputFocused(key string) bool {
	entry, ok := r.inputs[key]
	return ok && entry.element.Valid() && entry.element.Focused()
}
func (r *Runtime) InputBounds(key string) (ui.Rect, bool) {
	entry, ok := r.inputs[key]
	if !ok || !entry.element.Valid() {
		return ui.Rect{}, false
	}
	return entry.element.Bounds(), true
}
func (r *Runtime) FocusInput(key, identity string) bool {
	entry, ok := r.inputs[key]
	if !ok || !entry.element.Valid() || identity != "" && entry.identity != identity {
		return false
	}
	entry.element.Focus()
	return true
}
func (r *Runtime) InstallInputs(install keyboardview.InputInstall) InputReport {
	report := InputReport{}
	focus := install.Focus()
	positions := map[string]keyboardview.InputPose{}
	for _, pose := range install.Positions() {
		positions[pose.Key] = pose
	}
	// Native events win over an unconsumed installation. They never submit
	// drafts here; each component already reports semantic edits separately.
	for key, entry := range r.inputs {
		if entry.element.Valid() && (entry.element.Changed() || entry.element.Clicked()) {
			delete(positions, key)
			report.Installed = append(report.Installed, key)
			report.FocusInterrupted = true
		}
	}
	if report.FocusInterrupted {
		focus = ""
	}
	for key, entry := range r.inputs {
		e := entry.element
		if !e.Valid() {
			continue
		}
		if pose, ok := positions[key]; ok {
			e.SetTextSelection(pose.Anchor, pose.Caret)
			report.Installed = append(report.Installed, key)
		}
		workspace := strings.HasPrefix(key, "page/") || strings.HasPrefix(key, "repo/")
		if key == focus && (!workspace || install.AllowWorkspace()) {
			e.Focus()
			report.FocusRestored = true
		}
		anchor, caret := e.TextAnchorCaret()
		// Persist the input target within this window, even while another app
		// is frontmost. Focused also requires an active native window and would
		// erase the cold-restore target on ordinary application deactivation.
		focused := e.FocusWithin()
		report.Poses = append(report.Poses, keyboardview.InputPose{Key: key, Anchor: anchor, Caret: caret, Focused: focused})
		if focused {
			report.Current = key
		}
	}
	return report
}
