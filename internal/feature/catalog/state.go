// Package catalog runs the window that manages the repositories: what it lists,
// and what the user has typed about a repository or a shared profile.
package catalog

import (
	"fmt"
	"maps"
	"math"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/connectionview"
	"xggit/internal/feature"
	"xggit/internal/stdwidgets"
)

// The sections of the window. An empty one is that of the repositories.
const (
	Repositories = "repositories"
	Connections  = "connections"
	Executions   = "executions"
)

// Window is what the window shows. Its fields are part of the workspace file and
// of the tokens that callers keep.
type Window struct {
	Section, ProfileSelected string
	Open                     bool
	Query, Mode, Selected    string
}

// ShowsRepositories reports whether the window is open for repositories.
func (w Window) ShowsRepositories() bool {
	return w.Open && (w.Section == "" || w.Section == Repositories)
}

// Profile is the profile that the window shows or would show.
func (w Window) Profile() (kind, target string) {
	kind = "execution"
	if w.Section == Connections {
		kind = "connection"
	}
	if id, ok := strings.CutPrefix(w.ProfileSelected, kind+"/"); ok {
		return kind, id
	}
	return kind, connectionform.NewProfile
}

// content is the window with its drafts. Drafts of a repository are kept by
// source; older files may also name an entry or a location.
type content struct {
	window   Window
	drafts   map[string]Draft
	profiles map[string]connectionform.Draft
	epoch    uint64 // counts the changes
}

func (v content) summary() feature.PanelSummary {
	return feature.PanelSummary{Panel: "catalog", Visible: v.window.Open, Category: v.window.Section, Selected: v.window.Selected, ProfileSelected: v.window.ProfileSelected, Mode: v.window.Mode, Session: v.epoch, Count: len(v.drafts) + len(v.profiles), Key: cmdkernel.Key(struct {
		State    Window
		Drafts   map[string]Draft
		Profiles map[string]connectionform.Draft
	}{v.window, v.drafts, v.profiles})}
}

// withDraft keeps a draft under its source.
func (v content) withDraft(key string, d Draft) content {
	v.drafts = with(v.drafts, key, d)
	return v
}

func (v content) withProfile(key string, d connectionform.Draft) content {
	v.profiles = with(v.profiles, key, d)
	return v
}

func (v content) withoutDraft(key string) content {
	v.drafts = without(v.drafts, key)
	return v
}

func with[T any](in map[string]T, key string, value T) map[string]T {
	out := maps.Clone(in)
	if out == nil {
		out = map[string]T{}
	}
	out[key] = value
	return out
}

func without[T any](in map[string]T, key string) map[string]T {
	out := maps.Clone(in)
	delete(out, key)
	return out
}

// Rename moves what the user was typing from the inputs of one draft to those of
// another.
type Rename struct{ from, to string }

func renameDraft(from, to string) Rename {
	return Rename{"catalog/" + from + "/", "catalog/" + to + "/"}
}

// Apply gives the new name of an input. A location can lie inside another, so
// only the fields of the draft itself are renamed.
func (r Rename) Apply(key string) string {
	field, ok := strings.CutPrefix(key, r.from)
	if !ok || field == "" || strings.Contains(field, "/") {
		return key
	}
	return r.to + field
}

// adopted moves a draft that is kept under another name of its source.
func (v content) adopted(name, source string) (content, []Rename) {
	d, old := v.drafts[name]
	if _, taken := v.drafts[source]; name == source || !old || taken {
		return v, nil
	}
	return v.withoutDraft(name).withDraft(source, d), []Rename{renameDraft(name, source)}
}

// State is the window, where it is read and what its last command came to.
// Methods that change something return a copy.
type State struct {
	content
	reading          connectionview.Reading
	path             string // of a repository to open, as typed while none is open
	session          uint64 // of the inputs; it changes when they are about something else
	problem, request string // of the last command, or the one that is running
}

// SavedCatalog is the state in the workspace file.
type SavedCatalog struct {
	Catalog   SavedWindow
	PathInput string
}

// SavedWindow is the part about the window. The query of the application's state
// shows it in the same form.
type SavedWindow struct {
	Window
	ProfileDrafts    map[string]*connectionform.Draft
	Drafts           map[string]*Draft
	Position         stdwidgets.ListPosition
	ScrollX, ScrollY float32
}

var saved = feature.NewPart("AppSavedPanels", func(v SavedCatalog) State { return State{}.restored(v) })

func (s State) Save() SavedCatalog {
	return SavedCatalog{PathInput: s.path, Catalog: SavedWindow{Window: s.window, ProfileDrafts: pointers(s.profiles), Drafts: pointers(s.drafts), Position: s.reading.Position, ScrollX: s.reading.X, ScrollY: s.reading.Y}}
}

func pointers[T any](in map[string]T) map[string]*T {
	out := make(map[string]*T, len(in))
	for key, value := range in {
		out[key] = &value
	}
	return out
}

func values[T any](in map[string]*T) map[string]T {
	if in == nil {
		return nil
	}
	out := make(map[string]T, len(in))
	for key, value := range in {
		if value != nil {
			out[key] = *value
		}
	}
	return out
}

// restored is a new state of the window, so nothing drawn before belongs to it.
func (s State) restored(v SavedCatalog) State {
	return State{
		content: content{window: v.Catalog.Window, drafts: values(v.Catalog.Drafts), profiles: values(v.Catalog.ProfileDrafts), epoch: s.epoch + 1},
		reading: connectionview.Reading{Position: v.Catalog.Position, X: v.Catalog.ScrollX, Y: v.Catalog.ScrollY, Version: s.reading.Version + 1},
		path:    v.PathInput,
		session: s.session + 1,
	}
}

func (s State) Shown() Window                 { return s.window }
func (s State) Path() string                  { return s.path }
func (s State) Session() uint64               { return s.session }
func (s State) Summary() feature.PanelSummary { return s.summary() }

func (s State) WithPath(path string) State {
	s.path = path
	return s
}

// showing puts other content into the window. The inputs start again when they
// are about something else.
func (s State) showing(v content) State {
	was, now := s.window, v.window
	if was.Open != now.Open || was.Selected != now.Selected || was.ProfileSelected != now.ProfileSelected || was.Section != now.Section {
		s.session++
	}
	s.content = v
	return s
}

// Lifetime tells one editing of an input from the next.
func (s State) Lifetime(run string) string {
	return fmt.Sprintf("%s:catalog:%d:%s", run, s.session, s.window.Section)
}

// KeepReading keeps where the list has been scrolled to, unless it was reported
// for a state that has been replaced.
func (c *Engine) KeepReading(version uint64, r connectionview.Reading) error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	if r.Version != version || r.X < 0 || r.Y < 0 || r.Position.Row < 0 || r.Position.Offset < 0 || !finite(float64(r.X)) || !finite(float64(r.Y)) || !finite(r.Position.Offset) {
		return fmt.Errorf("无效仓库管理阅读状态")
	}
	c.State.reading = connectionview.Reading{Position: r.Position, X: r.X, Y: r.Y, Version: c.State.reading.Version}
	return nil
}

// WithResult keeps what the window tells about the command it has just run.
func (s State) WithResult(result cmdexec.Result) State {
	s.problem, s.request = "", ""
	if result.Status == "accepted" {
		s.request = result.RequestID
	}
	if result.Error != nil && result.Status != "canceled" {
		s.problem = result.Error.Message
	}
	return s
}

// Problem is why the last command of the window failed, or "". The application
// knows how a command that was still running has ended.
func (s State) Problem(ended func(request string) string) string {
	if s.problem != "" || s.request == "" {
		return s.problem
	}
	return ended(s.request)
}
