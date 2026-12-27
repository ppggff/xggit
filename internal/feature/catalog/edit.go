package catalog

import (
	"errors"
	"fmt"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
)

var (
	// DraftFields are the fields of a repository that a form can fill.
	DraftFields = []string{"kind", "path", "name", "group", "favorite", "host", "user", "port", "git", "python", "adapter", "connection", "execution"}
	// ProfileFields are those of a shared profile.
	ProfileFields = []string{"name", "host", "user", "port", "mode", "git", "python", "adapter", "connection"}
)

// Fields change what has been typed about a source. A field that is missing
// stays as it is.
type Fields struct {
	Kind       *string `json:"kind,omitempty"`
	Path       *string `json:"path,omitempty"`
	Host       *string `json:"host,omitempty"`
	User       *string `json:"user,omitempty"`
	Port       *string `json:"port,omitempty"`
	Name       *string `json:"name,omitempty"`
	Group      *string `json:"group,omitempty"`
	Favorite   *bool   `json:"favorite,omitempty"`
	Git        *string `json:"git,omitempty"`
	Python     *string `json:"python,omitempty"`
	Connection *string `json:"connection,omitempty"`
	Execution  *string `json:"execution,omitempty"`
	Adapter    *string `json:"adapter,omitempty"`
}

// EditDraft is the arguments of catalog.draft.
type EditDraft struct {
	Repository string `json:"repository,omitempty"` // or else the selected one
	Fields
	ProjectionToken string `json:"projectionToken,omitempty"`
}

// EditProfile is the arguments of catalog.profile.draft.
type EditProfile struct {
	Kind            string  `json:"kind"`
	Target          string  `json:"target,omitempty"`
	Name            *string `json:"name,omitempty"`
	Host            *string `json:"host,omitempty"`
	User            *string `json:"user,omitempty"`
	Port            *string `json:"port,omitempty"`
	Mode            *string `json:"mode,omitempty"`
	Git             *string `json:"git,omitempty"`
	Python          *string `json:"python,omitempty"`
	Adapter         *string `json:"adapter,omitempty"`
	Connection      *string `json:"connection,omitempty"`
	ProjectionToken string  `json:"projectionToken,omitempty"`
}

func fill(to *string, from *string) {
	if from != nil {
		*to = *from
	}
}

// changeKind gives up the profiles, which are for the other kind.
func (d *Draft) changeKind(kind *string) {
	if kind != nil && *kind != d.Kind {
		d.Kind, d.Connection, d.Execution, d.Adapter = *kind, "", "", adapterOf(*kind)
	}
}

func (f Fields) into(d *Draft) {
	fill(&d.Kind, f.Kind)
	fill(&d.Path, f.Path)
	fill(&d.Host, f.Host)
	fill(&d.User, f.User)
	fill(&d.Port, f.Port)
	fill(&d.Name, f.Name)
	fill(&d.Group, f.Group)
	fill(&d.Git, f.Git)
	fill(&d.Python, f.Python)
	fill(&d.Connection, f.Connection)
	fill(&d.Execution, f.Execution)
	fill(&d.Adapter, f.Adapter)
	if f.Favorite != nil {
		d.Favorite = *f.Favorite
	}
}

func adapterOf(backend string) string {
	if backend == sshGit {
		return "ssh-native"
	}
	return "local"
}

// Edit is one change of a draft, before it is made.
type Edit struct {
	kind          string
	before, after cmdkernel.Target
	install       func(content) (content, []Rename)
	changes       bool
}

func editing[D any](c *Engine, panel, kind, was, now string, before, after D, install func(content) (content, []Rename)) *Edit {
	type drafted struct {
		Selected string
		Draft    D
	}
	b, n := cmdkernel.Key(drafted{was, before}), cmdkernel.Key(drafted{now, after})
	at := func(key string) cmdkernel.Target {
		return target(feature.PanelSummary{Panel: panel, Selected: now, Visible: c.State.window.Open, Key: key})
	}
	return &Edit{kind: kind, before: at(b), after: at(n), install: install, changes: b != n}
}

func editable(h Host) error {
	if busy(h) != "" {
		return fmt.Errorf("仓库配置当前不可编辑")
	}
	return nil
}

func checkDraft(h Host, token, panel, key string, draft any) error {
	if token != "" && token != feature.DraftToken(h.Run(), panel, key, draft) {
		return errors.New("草稿已变化，请重新查询")
	}
	return nil
}

func prepareDraft(h Host, args EditDraft) (feature.Intent[Host], error) {
	if err := editable(h); err != nil {
		return nil, err
	}
	c, key := h.Catalog(), args.Repository
	if key == "" {
		key = c.State.window.Selected
	}
	if key != "" && key != NewEntry {
		if _, _, _, err := c.store.Snapshot().Lookup(key); err != nil {
			return nil, err
		}
	}
	return Fill(h, key, args.ProjectionToken, args.Fields)
}

// Fill changes the draft of a source and selects it. The names of profiles are
// text too: whether they are there matters once the draft is saved.
func Fill(h Host, name, token string, fields Fields) (*Edit, error) {
	c := h.Catalog()
	key, before := c.Draft(name)
	if err := checkDraft(h, token, "catalog", key, before); err != nil {
		return nil, err
	}
	next := before
	next.changeKind(fields.Kind)
	// Without its profile, a draft goes on with the programs that it had. The
	// same change can replace them.
	if fields.Execution != nil && *fields.Execution == "" && next.Execution != "" {
		if d, err := next.Resolved(c.Snapshot()); err == nil {
			next.Git, next.Python, next.Adapter = d.Git, d.Python, d.Adapter
		}
	}
	fields.into(&next)
	return editing(c, "catalog", "catalog.draft.applied", c.State.window.Selected, key, before, next, func(v content) (content, []Rename) {
		v, renames := v.adopted(name, key)
		v.window.Selected = key
		return v.withDraft(key, next), renames
	}), nil
}

func prepareProfileDraft(h Host, args EditProfile) (feature.Intent[Host], error) {
	if err := editable(h); err != nil {
		return nil, err
	}
	c := h.Catalog()
	target := connectionform.Target(args.Target)
	if err := knownProfile(c.store.Snapshot(), args.Kind, target); err != nil {
		return nil, err
	}
	key, before := connectionform.Key(args.Kind, target), c.Profile(args.Kind, target)
	if err := checkDraft(h, args.ProjectionToken, "profile", key, before); err != nil {
		return nil, err
	}
	next := before
	if args.Mode != nil {
		if *args.Mode != localGit && *args.Mode != sshGit {
			return nil, fmt.Errorf("执行后端无效")
		}
		if *args.Mode != next.Backend {
			next.Backend, next.Adapter = *args.Mode, adapterOf(*args.Mode)
		}
	}
	fill(&next.Name, args.Name)
	fill(&next.Host, args.Host)
	fill(&next.User, args.User)
	fill(&next.Port, args.Port)
	fill(&next.Git, args.Git)
	fill(&next.Python, args.Python)
	fill(&next.Adapter, args.Adapter)
	fill(&next.Connection, args.Connection)
	if args.Adapter != nil && !slices.Contains([]string{"", "local", "ssh-native", "ssh-helper"}, next.Adapter) {
		return nil, fmt.Errorf("执行策略无效")
	}
	return editing(c, "profile", "profile.draft.applied", c.State.window.ProfileSelected, key, before, next, func(v content) (content, []Rename) {
		v.window.ProfileSelected = key
		return v.withProfile(key, next), nil
	}), nil
}

func (v *Edit) Start(Host) (feature.Start, error) {
	return feature.Start{Target: v.after.Clone(), Release: func() { *v = Edit{} }}, nil
}

// Effects are what the edit adds to a receipt, or nothing when the draft and the
// selection stay.
func (v *Edit) Effects() []cmdkernel.Effect {
	if !v.changes {
		return nil
	}
	return []cmdkernel.Effect{{Kind: v.kind, Before: v.before.Clone(), After: v.after.Clone()}}
}

// Target is the draft as it will be.
func (v *Edit) Target() cmdkernel.Target { return v.after.Clone() }

// Install makes the edit, within the commit of a command.
func (v *Edit) Install(h Host) {
	c := h.Catalog()
	next, renames := v.install(c.State.content)
	next.epoch++
	c.State = c.State.showing(next)
	h.Rename(renames)
}

func (v *Edit) Apply(h Host, e *cmdexec.Execution) error {
	effects := v.Effects()
	if len(effects) == 0 {
		return nil
	}
	return e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, effects, func() cmdkernel.StateToken {
		v.Install(h)
		return h.StateToken()
	})
}
