package catalog

import (
	"errors"
	"maps"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/connectionview"
	"xggit/internal/feature"
	"xggit/internal/repocatalog"
)

// Host is what the catalog needs from the application.
type Host interface {
	feature.Host
	Catalog() *Engine
	Opening() bool // a repository is being opened, or waits for its turn
	Covered() bool // another panel or the palette is open
	// Front reports whether the management window shows the catalog once it is
	// open; ShowFront makes it do so.
	Front() bool
	ShowFront()
	// Reading is what the component on screen has scrolled to, and in which
	// drawing. There is none before it is drawn.
	Reading() (scene string, reading connectionview.Reading, ok bool)
	// Rename moves what the user was typing to other inputs.
	Rename([]Rename)
	Sessions() Sessions
}

// Engine is the catalog of this run and the window that manages it.
type Engine struct {
	State State
	store *repocatalog.Store // nil when there is none
	// legacy are files from before the catalog. The first change that is saved
	// keeps them as a backup.
	legacy map[string][]byte
	broken string // why the catalog could not be read or saved, or ""
	notice string // what the application was told about that
	// job verifies sources and profiles, one at a time.
	job        cmdexec.Slot
	fromWindow bool   // the window started it, so closing the window ends it
	scene      string // of the window that was drawn last
}

// Use installs the catalog of this run.
func (c *Engine) Use(store *repocatalog.Store, legacy map[string][]byte) {
	c.store, c.legacy = store, copyLegacy(legacy)
}

// Store is where the catalog is kept, or nil.
func (c *Engine) Store() *repocatalog.Store { return c.store }

func (c *Engine) Legacy() map[string][]byte { return copyLegacy(c.legacy) }

func copyLegacy(files map[string][]byte) map[string][]byte {
	out := maps.Clone(files)
	for key, data := range files {
		out[key] = slices.Clone(data)
	}
	return out
}

func (c *Engine) Slot() *cmdexec.Slot { return &c.job }

// Verifying tells whether the window has started the work in the slot.
func (c *Engine) Verifying(fromWindow bool) { c.fromWindow = fromWindow }

// Stoppable reports work that ends with the window.
func (c *Engine) Stoppable() bool { return c.fromWindow && c.job.Busy }

// Broken is why the catalog could not be read or saved, or "".
func (c *Engine) Broken() string { return c.broken }

func (c *Engine) Available() bool { return c.store != nil && c.broken == "" }

// Failed keeps why the catalog could not be read or saved. The application
// shows the new notice where it showed the old one, or nothing.
func (c *Engine) Failed(err error) (old, notice string) {
	old = c.notice
	c.broken, c.notice = err.Error(), "仓库目录未更新，原有浏览状态已保留："+err.Error()
	return old, c.notice
}

// MarkBroken keeps the catalog from being used in this run.
func (c *Engine) MarkBroken(reason string) { c.broken = reason }

// Recovered returns the notice that no longer holds.
func (c *Engine) Recovered() (old string) {
	old = c.notice
	c.broken, c.notice = "", ""
	return old
}

// Migrated drops the files that have been backed up.
func (c *Engine) Migrated() { c.legacy = nil }

// Snapshot is the catalog as it is now, or an empty one.
func (c *Engine) Snapshot() repocatalog.Catalog {
	if c.store == nil {
		return repocatalog.New()
	}
	return c.store.Snapshot()
}

// Home are the repositories that the application offers outside the window.
func (c *Engine) Home() []repocatalog.Entry {
	if c.store == nil {
		return nil
	}
	return Entries(c.store.Snapshot(), "", "normal")
}

// source is the name under which drafts are kept.
func (c *Engine) source(key string) string {
	if c.store == nil || key == NewEntry {
		return key
	}
	if ref, ok := c.store.ResolveFirst(key); ok {
		return ref.SourceID
	}
	return key
}

// Draft is what has been typed about a source, which can be named in any way
// that the catalog knows. The draft of a new repository is under NewEntry.
func (c *Engine) Draft(key string) (string, Draft) {
	if key == "" {
		key = NewEntry
	}
	source := c.source(key)
	d, ok := c.State.drafts[source]
	if !ok {
		d, ok = c.State.drafts[key]
	}
	if !ok {
		d = c.Fresh(source)
	}
	return source, d
}

// Fresh is the draft that a source starts with.
func (c *Engine) Fresh(key string) Draft { return newDraft(c.Snapshot(), key) }

// Profile is what has been typed about a shared profile.
func (c *Engine) Profile(kind, target string) connectionform.Draft {
	target = connectionform.Target(target)
	if d, ok := c.State.profiles[connectionform.Key(kind, target)]; ok {
		return d
	}
	return c.FreshProfile(kind, target)
}

// FreshProfile is the draft that a profile starts with.
func (c *Engine) FreshProfile(kind, target string) connectionform.Draft {
	if c.store == nil {
		return connectionform.NewDraft(repocatalog.Catalog{}, kind, target)
	}
	return connectionform.NewDraft(c.store.Snapshot(), kind, target)
}

// key changes with everything that a command of the window goes by.
func (c *Engine) key(run string) string {
	revision := uint64(0)
	if c.store != nil {
		revision = c.store.Revision()
	}
	v := c.State.content
	return cmdkernel.Key(struct {
		Run             string
		State           Window
		Drafts          map[string]Draft
		Profiles        map[string]connectionform.Draft
		Revision, Epoch uint64
	}{run, v.window, v.drafts, v.profiles, revision, v.epoch})
}

// Token identifies what the window shows and what the catalog holds.
func (c *Engine) Token(run string) string { return "catalog-panel:" + c.key(run) }

var (
	errChanged = errors.New("仓库管理状态已变化，请重新查询")
	errCovered = errors.New("请先关闭当前面板")
)

func (c *Engine) checkToken(h Host, token string) error {
	if token != "" && token != c.Token(h.Run()) {
		return errChanged
	}
	return nil
}

const (
	missing  = "仓库目录不可用"
	verifies = "请等待仓库验证结束，或关闭管理窗口取消"
	opening  = "请等待仓库读取结束"
)

// busy is why nothing may change the catalog, or "".
func busy(h Host) string {
	c := h.Catalog()
	switch {
	case !c.Available():
		return missing
	case c.job.Busy:
		return verifies
	case h.Opening():
		return opening
	}
	return ""
}

// Unavailable is why no command may change the catalog now, or "".
func Unavailable(h Host) string {
	if h.Closing() {
		return "应用正在关闭"
	}
	return busy(h)
}

// Restore installs a saved window without repeating what led to it. Only the
// selected draft is given the name of its source: another one could otherwise
// take its place.
func (c *Engine) Restore(h Host, v SavedCatalog) {
	if c.Stoppable() {
		c.job.Stop()
	}
	next, catalog := c.State.restored(v), c.Snapshot()
	selected := c.source(next.window.Selected)
	content, renames := next.adopted(next.window.Selected, selected)
	content.window.Selected = selected
	for key, d := range content.drafts {
		content.drafts[key] = d.begun(catalog, key)
	}
	next.content = content
	c.State = next
	h.Rename(renames)
}

// Drawn remembers which drawing of the window the user sees.
func (c *Engine) Drawn(scene string) { c.scene = scene }

// Reading is where the list is scrolled to. What the component on screen knows
// is newer, as long as it shows this state.
func (c *Engine) Reading(h Host) connectionview.Reading {
	kept := c.State.reading
	if scene, live, ok := h.Reading(); ok && scene == c.scene && live.Version == kept.Version {
		return live
	}
	return kept
}

// Saved is the state with what the component on screen knows.
func (c *Engine) Saved(h Host) SavedCatalog {
	s := c.State
	s.reading = c.Reading(h)
	return s.Save()
}

// Settlement is a shared profile that has been saved or removed.
type Settlement struct {
	Kind, Target string // as the command named it
	Saved        string // its ID, unless it was removed
	Owned        bool   // its draft is the one the command has used up
}

// Settle drops the draft that has been used up and selects what was saved, or a
// new profile in place of the removed one. There are no effects when the window
// stays as it is.
func (c *Engine) Settle(v Settlement) ([]cmdkernel.Effect, func()) {
	key, next := connectionform.Key(v.Kind, v.Target), c.State.content
	if v.Saved != "" {
		next.window.ProfileSelected = connectionform.Key(v.Kind, v.Saved)
	} else if next.window.ProfileSelected == key {
		next.window.ProfileSelected = connectionform.Key(v.Kind, connectionform.NewProfile)
	}
	next.profiles = without(next.profiles, key)
	if !v.Owned {
		next = c.State.content
	}
	settled := c.settled(next)
	return settled.Effects(), func() { settled.install(c) }
}

func target(v feature.PanelSummary) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&v)}}
}

// EditingKey changes with the window, its selection and the draft of one
// profile. The search, the order, the list and other drafts do not matter to a
// command about that profile.
func (c *Engine) EditingKey(kind, target string) string {
	w := c.State.window
	d, exists := c.State.profiles[connectionform.Key(kind, target)]
	return cmdkernel.Key(struct {
		Open              bool
		Section, Selected string
		Exists            bool
		Draft             connectionform.Draft
	}{w.Open, w.Section, w.ProfileSelected, exists, d})
}

// ShowsProfile reports whether the window shows one profile.
func (c *Engine) ShowsProfile(kind, target string) bool {
	w := c.State.window
	shown, id := w.Profile()
	section := map[string]string{"connection": Connections, "execution": Executions}[kind]
	return w.Open && w.Section == section && shown == kind && id == target
}

// SyncGit writes the program that the application uses into the catalog.
func (c *Engine) SyncGit(executable string) (before, after repocatalog.Catalog, err error) {
	before = c.store.Snapshot()
	if current, ok := before.Executions[repocatalog.LocalDefaultExecution]; ok && current.Git == executable {
		return before, before, nil
	}
	if err := c.store.Update(before.Revision, nil, func(next *repocatalog.Catalog) error { return next.SetApplicationGit(executable) }); err != nil {
		return before, before, err
	}
	return before, c.store.Snapshot(), nil
}
