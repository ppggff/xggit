package favorites

import (
	"errors"
	"fmt"
	"slices"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

const undoFavorite feature.Undo = "favorite"

const changed = "favorite.applied"

var kinds = []string{"branch", "remote", "tag", "commit", "file", "blame", "stash"}

var errArguments = errors.New("偏好操作参数无效")

// Feature is everything favorites add to the application.
func Feature() feature.Feature[Host] {
	text := func(name, title string, required bool) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: required}
	}
	choice := func(name, title string, values ...string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: true, Enum: values}
	}
	kind, target, path, repository := choice("kind", "收藏对象类型", kinds...), text("target", "收藏对象目标", true), feature.From(text("path", "文件路径", false), feature.FromPath), text("repository", "仓库身份", false)
	return feature.Feature[Host]{
		Name: "favorites", Inverses: []feature.Inverse{Inverse{}}, Policies: []feature.UndoPolicy{{ID: undoFavorite, Kinds: []string{"favorite"}, Condition: "收藏成员实际变化后；移动顺序不产生此撤销项"}},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "favorite.set", Target: feature.TargetPolicy{Interrupt: feature.WithinRepository}, Outcomes: feature.Publishes("favorite.applied"), Sequence: feature.Grouped, Exports: feature.RepositoryExports(), Title: "设置对象收藏", Action: "favorite",
				Parameters: []feature.Parameter{kind, target, path, text("name", "显示名称", false), {Name: "enabled", Title: "收藏", Type: "boolean", Required: true}, repository},
				Needs:      feature.NeedsRepository, Uncovered: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase,
				State: feature.StateRepositoryPreferences, Result: feature.ResultPreferences, Undo: undoFavorite,
			}, prepareSet),
			feature.NewCommand(feature.Definition{
				ID: "favorite.move", Target: feature.TargetPolicy{Interrupt: feature.WithinRepository}, Outcomes: feature.Publishes("favorite.applied"), Exports: feature.RepositoryExports(), Title: "调整收藏顺序", Action: "favorite-move",
				Parameters: []feature.Parameter{kind, target, path, choice("direction", "移动方向", "up", "down", "first", "last"), repository},
				Needs:      feature.NeedsRepository, Uncovered: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase,
				State: feature.StateRepositoryPreferences, Result: feature.ResultPreferences,
			}, prepareMove),
		},
	}
}

// Set is the arguments of favorite.set. The application has already used
// Repository to find the repository.
type Set struct {
	Kind       string `json:"kind"`
	Target     string `json:"target"`
	Path       string `json:"path,omitempty"`
	Name       string `json:"name,omitempty"`
	Enabled    *bool  `json:"enabled"`
	Repository string `json:"repository,omitempty"`
}

// Move is the arguments of favorite.move.
type Move struct {
	Kind       string `json:"kind"`
	Target     string `json:"target"`
	Path       string `json:"path,omitempty"`
	Direction  string `json:"direction"`
	Repository string `json:"repository,omitempty"`
}

func known(b bookmark.Bookmark) bool { return slices.Contains(kinds, b.Kind) && b.Target != "" }

// plan is a change and its receipt. It has no kind when nothing changes.
type plan struct {
	change        Change
	before, after cmdkernel.Target
	kind          string
}

// change is one admitted command. It is planned again when it is carried out:
// what the command stopped may have put the favorites back.
type change struct {
	guard  cmdkernel.Guard
	target cmdkernel.Target
	action string // in the history, when the arguments decide it
	plan   func(Host) (plan, error)
}

func prepareSet(h Host, args Set) (feature.Intent[Host], error) {
	v := &change{action: "favorite-remove", plan: func(h Host) (plan, error) { return set(h, args) }}
	if args.Enabled != nil && *args.Enabled {
		v.action = "favorite-add"
	}
	return admit(h, v)
}

func prepareMove(h Host, args Move) (feature.Intent[Host], error) {
	return admit(h, &change{plan: func(h Host) (plan, error) { return move(h, args) }})
}

func admit(h Host, v *change) (feature.Intent[Host], error) {
	if err := h.Ready(); err != nil {
		return nil, err
	}
	p, err := v.plan(h)
	if err != nil {
		return nil, err
	}
	v.guard, v.target = h.Guard(), p.after
	return v, nil
}

// Action is what the history calls the command.
func (v *change) Action() string { return v.action }

func set(h Host, args Set) (plan, error) {
	b := bookmark.Bookmark{Kind: args.Kind, Target: args.Target, Label: args.Name, Path: args.Path}
	if !known(b) || args.Enabled == nil {
		return plan{}, errArguments
	}
	old := h.Favorites()
	next, at := slices.Clone(old), bookmark.Index(old, b)
	p := plan{}
	switch {
	case *args.Enabled && at < 0:
		p.kind = changed
		if b.Label == "" {
			b.Label = h.Label(b.Target)
		}
		next = append(next, b)
		p.change.Undo = &Undo{Bookmark: b, Index: len(old)}
	case !*args.Enabled && at >= 0:
		p.kind = changed
		next = slices.Delete(next, at, at+1)
		p.change.Undo = &Undo{Bookmark: old[at], Present: true, Index: at}
	}
	p.describe(h, old, next, b, Listing{})
	return p, nil
}

func move(h Host, args Move) (plan, error) {
	b := bookmark.Bookmark{Kind: args.Kind, Target: args.Target, Path: args.Path}
	old := h.Favorites()
	if !known(b) || bookmark.Index(old, b) < 0 || !slices.Contains([]string{"up", "down", "first", "last"}, args.Direction) {
		return plan{}, errArguments
	}
	shown := h.Listed()
	next := slices.Clone(shown.Items)
	at := slices.Index(shown.Visible, bookmark.Index(next, b))
	if at < 0 {
		return plan{}, fmt.Errorf("收藏不在当前侧栏范围内")
	}
	last := len(shown.Visible) - 1
	to := map[string]int{"up": max(0, at-1), "down": min(last, at+1), "first": 0, "last": last}[args.Direction]
	p := plan{}
	if at == to {
		p.describe(h, old, old, b, Listing{})
		return p, nil
	}
	// Those that the sidebar does not show keep their places.
	visible := make([]bookmark.Bookmark, 0, len(shown.Visible))
	for _, i := range shown.Visible {
		visible = append(visible, next[i])
	}
	item := visible[at]
	visible = slices.Insert(slices.Delete(visible, at, at+1), to, item)
	for n, i := range shown.Visible {
		next[i] = visible[n]
	}
	// Even an order that was kept already may not have been the one shown.
	p.kind, p.change.Arranged = changed, true
	p.describe(h, old, next, b, shown)
	return p, nil
}

// describe also says how the sidebar changes, when the listing does.
func (p *plan) describe(h Host, old, next []bookmark.Bookmark, b bookmark.Bookmark, shown Listing) {
	owner := h.Guard().Owner
	p.before = cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{FavoriteFact.Of(Describe(old, b)), shown.Before}}
	p.after = cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{FavoriteFact.Of(Describe(next, b)), shown.After}}
	p.change.List = next
}

func (v *change) Start(Host) (feature.Start, error) {
	return feature.Start{Target: v.target, Guard: v.guard, Release: func() { v.plan, v.target = nil, cmdkernel.Target{} }}, nil
}

func (v *change) Apply(h Host, e *cmdexec.Execution) error {
	live := h.Guard()
	if !v.guard.Matches(live) {
		return fmt.Errorf("仓库目标已变化，请重新选择")
	}
	p, err := v.plan(h)
	if err != nil || p.kind == "" {
		return err
	}
	if err := e.Kernel.RequireEffects(p.kind); err != nil {
		return err
	}
	install, err := h.Save(e, p.change)
	if err != nil {
		return fmt.Errorf("保存设置失败：%w", err)
	}
	if err := e.Kernel.CommitGuard(v.guard, live, []cmdkernel.Effect{{Kind: p.kind, Before: p.before, After: p.after}}, func() cmdkernel.StateToken {
		install()
		return h.StateToken()
	}); err != nil {
		return err
	}
	if err := h.Settle(); err != nil {
		return fmt.Errorf("收藏已应用，保存配对会话失败：%w", err)
	}
	return nil
}
