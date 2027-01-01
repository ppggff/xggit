package catalog

import (
	"errors"
	"fmt"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/repocatalog"
)

// OpenCommand also closes the window.
const OpenCommand = "catalog.open"

// AvailableWindow admits the commands of the window.
const AvailableWindow feature.AvailabilityID = "catalog-panel"

// Open is the arguments of catalog.open.
type Open struct {
	Visible         *bool  `json:"visible,omitempty"` // or else true
	ProjectionToken string `json:"projectionToken,omitempty"`
}

// Filter is the arguments of catalog.filter.
type Filter struct {
	Query           *string `json:"query,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	Sort            string  `json:"sort,omitempty"`
	ProjectionToken string  `json:"projectionToken,omitempty"`
}

// Select is the arguments of catalog.select.
type Select struct {
	Repository      string `json:"repository"`
	Mode            string `json:"mode,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

// ShowSection is the arguments of catalog.section.
type ShowSection struct {
	Mode            string `json:"mode"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

// SelectProfile is the arguments of catalog.profile.select.
type SelectProfile struct {
	Kind            string `json:"kind"`
	Target          string `json:"target"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

// windowUnavailable is why a command of the window cannot run now, or "".
func windowUnavailable(h Host, id string) string {
	c := h.Catalog()
	switch id {
	case OpenCommand:
		if !c.State.window.Open && h.Covered() {
			return errCovered.Error()
		}
		return ""
	case "catalog.filter":
		if !c.Available() {
			return missing
		}
		return ""
	}
	return busy(h)
}

func admitted(h Host, id, token string) error {
	if reason := windowUnavailable(h, id); reason != "" {
		return errors.New(reason)
	}
	return h.Catalog().checkToken(h, token)
}

// Change is one change of the window, before it is made.
type Change struct {
	companion     bool   // dismissing the window on a successful activation
	key           string // of the state it was prepared for
	before, after content
	was, now      feature.PanelSummary
	renames       []Rename
	order         string              // of the catalog, to be saved, or ""
	saved         repocatalog.Catalog // without that order
	generation    uint64              // of the slot
	opens         bool                // even a window that is open already
	stops         bool                // the work in the slot, which belongs to the window
	target        cmdkernel.Target
}

// prepared compares the content that a command asks for with what is there.
func (c *Engine) prepared(h Host, after content, renames ...Rename) *Change {
	v := &Change{key: c.key(h.Run()), before: c.State.content, after: after, renames: renames, generation: c.job.Seq}
	v.was, v.now = v.before.summary(), after.summary()
	if v.was.Key != v.now.Key {
		v.after.epoch++
		v.now.Session = v.after.epoch
	}
	v.target = target(v.now)
	return v
}

func prepareOpen(h Host, args Open) (feature.Intent[Host], error) {
	if args.Visible != nil && !*args.Visible {
		return Close(h, args.ProjectionToken)
	}
	if err := admitted(h, OpenCommand, args.ProjectionToken); err != nil {
		return nil, err
	}
	c := h.Catalog()
	next := c.State.content
	next.window.Open = true
	next, renames := c.selecting(next, next.window.Selected)
	v := c.prepared(h, c.showingProfile(next), renames...)
	v.opens = true
	return v, nil
}

// Activation can arrive at a page that was already selected. Closing an
// untouched window also retires its own pending work in the same commit.
func activationClose() feature.EffectPlan {
	return feature.EffectPlan{}.Companion("catalog", "panel.closed", "task.cancel.requested")
}

func CloseAfterActivation(h Host) (*Change, error) {
	v, err := Close(h, "")
	if err != nil {
		return nil, err
	}
	v.companion = true
	return v, nil
}

// Close closes the window, for any command that does so. The drafts stay.
func Close(h Host, token string) (*Change, error) {
	c := h.Catalog()
	if err := c.checkToken(h, token); err != nil {
		return nil, err
	}
	next := c.State.content
	next.window.Open = false
	v := c.prepared(h, next)
	v.stops = c.Stoppable()
	return v, nil
}

func prepareFilter(h Host, args Filter) (feature.Intent[Host], error) {
	if err := admitted(h, "catalog.filter", args.ProjectionToken); err != nil {
		return nil, err
	}
	c := h.Catalog()
	if args.Sort != "" {
		if c.job.Busy {
			return nil, fmt.Errorf("请等待仓库验证结束")
		}
		if !slices.Contains([]string{"recent", "name", "custom"}, args.Sort) {
			return nil, fmt.Errorf("未知仓库排序")
		}
	}
	next := c.State.content
	if args.Query != nil {
		next.window.Query = *args.Query
	}
	if args.Mode != "" {
		if !slices.Contains([]string{"normal", "archived", "all", "favorites"}, args.Mode) {
			return nil, fmt.Errorf("未知仓库范围")
		}
		next.window.Mode = args.Mode
	}
	v := c.prepared(h, next)
	if args.Sort == "" {
		return v, nil
	}
	v.saved = c.store.Snapshot()
	planned := feature.DescribeCatalog(v.saved)
	if args.Sort != v.saved.Sort {
		v.order = args.Sort
		next := v.saved.Clone()
		next.Sort = v.order
		next.Revision++
		planned = feature.DescribeCatalog(next)
	}
	feature.CatalogFact.Set(&v.target, &planned)
	return v, nil
}

func prepareSelect(h Host, args Select) (feature.Intent[Host], error) {
	if err := admitted(h, "catalog.select", args.ProjectionToken); err != nil {
		return nil, err
	}
	c := h.Catalog()
	if args.Repository != NewEntry {
		if _, _, _, err := c.store.Snapshot().Lookup(args.Repository); err != nil {
			return nil, err
		}
	}
	next := c.State.content
	if args.Mode != "" {
		if args.Mode != Repositories {
			return nil, fmt.Errorf("选择仓库时管理区域无效")
		}
		next.window.Section = args.Mode
	}
	next, renames := c.selecting(next, args.Repository)
	return c.prepared(h, next, renames...), nil
}

func prepareSection(h Host, args ShowSection) (feature.Intent[Host], error) {
	if err := admitted(h, "catalog.section", args.ProjectionToken); err != nil {
		return nil, err
	}
	if !slices.Contains([]string{Repositories, Connections, Executions}, args.Mode) {
		return nil, fmt.Errorf("未知管理区域")
	}
	c := h.Catalog()
	next := c.State.content
	next.window.Section = args.Mode
	return c.prepared(h, c.showingProfile(next)), nil
}

func prepareSelectProfile(h Host, args SelectProfile) (feature.Intent[Host], error) {
	if err := admitted(h, "catalog.profile.select", args.ProjectionToken); err != nil {
		return nil, err
	}
	c := h.Catalog()
	if err := knownProfile(c.store.Snapshot(), args.Kind, args.Target); err != nil {
		return nil, err
	}
	next, key := c.State.content, connectionform.Key(args.Kind, args.Target)
	next.window.ProfileSelected = key
	return c.prepared(h, next.withProfile(key, c.Profile(args.Kind, args.Target))), nil
}

func knownProfile(c repocatalog.Catalog, kind, target string) error {
	switch kind {
	case "connection":
		if _, ok := c.Connections[target]; !ok && target != connectionform.NewProfile {
			return fmt.Errorf("连接配置不存在")
		}
	case "execution":
		if _, ok := c.Executions[target]; !ok && target != connectionform.NewProfile {
			return fmt.Errorf("执行配置不存在")
		}
	default:
		return fmt.Errorf("未知配置类型")
	}
	return nil
}

// selecting shows the draft of a source, which it starts when there is none.
func (c *Engine) selecting(next content, key string) (content, []Rename) {
	source, d := c.Draft(key)
	next, renames := next.adopted(key, source)
	next.window.Selected = source
	return next.withDraft(source, d.begun(c.Snapshot(), source)), renames
}

// showingProfile starts the draft of the profile that the section shows.
func (c *Engine) showingProfile(next content) content {
	if next.window.Section != Connections && next.window.Section != Executions {
		return next
	}
	kind, target := next.window.Profile()
	return next.withProfile(connectionform.Key(kind, target), c.Profile(kind, target))
}

func (v *Change) Start(Host) (feature.Start, error) {
	return feature.Start{Target: v.target, Release: func() { *v = Change{} }}, nil
}

// Valid reports whether the window is still the one that the change was prepared
// for.
func (v *Change) Valid(h Host) bool {
	c := h.Catalog()
	return !h.Closing() && c.key(h.Run()) == v.key && c.job.Seq == v.generation
}

// Stops reports whether work of the window ends with the change.
func (v *Change) Stops() bool { return v.stops }

// Result is what the window comes to.
func (v *Change) Result() feature.PanelSummary { return v.now }

// Install makes the change, within the commit of a command.
func (v *Change) Install(h Host) {
	c := h.Catalog()
	c.State = c.State.showing(v.after)
	c.State.problem, c.State.request = "", ""
	h.Rename(slices.Clone(v.renames))
}

// Settle ends the work that belonged to the window, after the commit.
func (v *Change) Settle(h Host) {
	if c := h.Catalog(); v.stops && c.job.Seq == v.generation {
		c.job.Stop()
	}
}

// A sort and the filter shown with it are one write. A close or a
// selection change never goes through this persistence path.
var filterChanges = feature.Publishes("catalog.panel.changed", "catalog.sorted")

func (v *Change) Apply(h Host, e *cmdexec.Execution) error {
	if !v.Valid(h) {
		return errChanged
	}
	if v.order != "" {
		if err := filterChanges.BeforeWrite(e); err != nil {
			return err
		}
	}
	effects, err := v.saveOrder(h)
	if err != nil {
		return err
	}
	front := v.opens && !h.Front()
	if v.was != v.now || front {
		now := v.now
		now.FocusRequested = front
		kind := "catalog.panel.changed"
		switch {
		case v.after.window.Open && !v.before.window.Open:
			kind = "panel.opened"
		case v.before.window.Open && !v.after.window.Open:
			kind = "panel.closed"
		}
		effects = append(effects, cmdkernel.Effect{Kind: kind, Before: target(v.was), After: target(now)})
	}
	if v.stops {
		task := feature.TaskSummary{Name: "catalog", Generation: v.generation}
		stopped := task
		stopped.Requested = true
		effects = append(effects, cmdkernel.Effect{Kind: "task.cancel.requested", Before: taskTarget(task), After: taskTarget(stopped)})
	}
	if len(effects) > 0 {
		install := func() cmdkernel.StateToken {
			v.Install(h)
			if front {
				h.ShowFront()
			}
			return h.StateToken()
		}
		if v.companion {
			err = e.Kernel.CommitRelated("catalog", cmdkernel.Guard{}, cmdkernel.Guard{}, effects, install)
		} else {
			err = e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, effects, install)
		}
		if err != nil {
			return err
		}
	}
	v.Settle(h)
	if v.opens {
		h.Sessions().CloseOthers(e)
	}
	return nil
}

func (v *Change) saveOrder(h Host) ([]cmdkernel.Effect, error) {
	if v.order == "" {
		return nil, nil
	}
	store := h.Catalog().store
	if store == nil {
		return nil, errors.New(missing)
	}
	if err := store.Update(v.saved.Revision, nil, func(c *repocatalog.Catalog) error { c.Sort = v.order; return nil }); err != nil {
		return nil, err
	}
	return []cmdkernel.Effect{{Kind: "catalog.sorted", Before: catalogTarget(v.saved), After: catalogTarget(store.Snapshot())}}, nil
}

func catalogTarget(c repocatalog.Catalog) cmdkernel.Target {
	v := feature.DescribeCatalog(c)
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.CatalogFact.Of(&v)}}
}

func taskTarget(v feature.TaskSummary) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.TaskFact.Of(&v)}}
}
