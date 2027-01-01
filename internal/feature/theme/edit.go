package theme

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/colors"
	"xggit/internal/feature"
	"xggit/internal/operation"
	"xggit/internal/themeedit"
)

// The arguments of the commands. Token is the draft that the caller has seen,
// if it has seen one.
type (
	Plain struct {
		Token string `json:"projectionToken,omitempty"`
	}
	// Choice names a theme; "" is the one in use.
	Choice struct {
		Target string `json:"target,omitempty"`
		Token  string `json:"projectionToken,omitempty"`
	}
	Role struct {
		Role  string `json:"role,omitempty"`
		Token string `json:"projectionToken,omitempty"`
	}
	Filter struct {
		Query        *string `json:"query,omitempty"`
		ModifiedOnly *bool   `json:"modifiedOnly,omitempty"`
		Token        string  `json:"projectionToken,omitempty"`
	}
	Move struct {
		Direction string `json:"direction"`
		Token     string `json:"projectionToken,omitempty"`
	}
	Group struct {
		Group string `json:"group"`
		Token string `json:"projectionToken,omitempty"`
	}
	Edit struct {
		Name  string `json:"name,omitempty"`
		Role  string `json:"role,omitempty"`
		Color string `json:"color,omitempty"`
		Token string `json:"projectionToken,omitempty"`
	}
	Preview struct {
		Visible *bool  `json:"visible"`
		Token   string `json:"projectionToken,omitempty"`
	}
)

var errChanged = errors.New("主题编辑会话已变化，请重新查询")

// change is a command that edits the draft, or chooses, saves or deletes a
// theme.
type change struct {
	identity string
	before   Summary
	after    Summary
	next     outcome
	saves    bool
}

func prepareFilter(h Host, args Filter) (feature.Intent[Host], error) {
	r := themeedit.Request{ID: "theme.filter"}
	if args.Query != nil {
		r.QuerySet, r.Query = true, *args.Query
	}
	if args.ModifiedOnly != nil {
		r.ModifiedSet, r.ModifiedOnly = true, *args.ModifiedOnly
	}
	return plan(h, args.Token, r)
}

func prepareSelect(h Host, args Role) (feature.Intent[Host], error) {
	return plan(h, args.Token, themeedit.Request{ID: "theme.role.select", Role: args.Role})
}

func prepareMove(h Host, args Move) (feature.Intent[Host], error) {
	return plan(h, args.Token, themeedit.Request{ID: "theme.role.move", Direction: args.Direction})
}

func prepareGroup(h Host, args Group) (feature.Intent[Host], error) {
	return plan(h, args.Token, themeedit.Request{ID: "theme.group", Group: args.Group})
}

func prepareEditor(h Host, args Choice) (feature.Intent[Host], error) {
	return plan(h, args.Token, themeedit.Request{ID: editorCommand, Target: definite(h, args.Target)})
}

func prepareDuplicate(h Host, args Choice) (feature.Intent[Host], error) {
	return plan(h, args.Token, themeedit.Request{ID: duplicateCommand, Target: definite(h, args.Target)})
}

// definite is the theme that can be edited for following the system.
func definite(h Host, target string) string {
	if target == "system" {
		return h.Settings().System()
	}
	return target
}

func prepareEdit(h Host, args Edit) (feature.Intent[Host], error) {
	return plan(h, args.Token, themeedit.Request{ID: "theme.edit", Name: args.Name, Role: args.Role, Color: args.Color})
}

func preparePreview(h Host, args Preview) (feature.Intent[Host], error) {
	if args.Visible == nil {
		return nil, fmt.Errorf("请提供预览状态")
	}
	return plan(h, args.Token, themeedit.Request{ID: "theme.preview", Visible: *args.Visible})
}

func prepareSave(h Host, args Plain) (feature.Intent[Host], error) {
	return plan(h, args.Token, themeedit.Request{ID: "theme.save", NewID: "custom:" + operation.Token()})
}

func prepareCancel(h Host, args Plain) (feature.Intent[Host], error) {
	return plan(h, args.Token, themeedit.Request{ID: cancelCommand})
}

func prepareReset(h Host, args Role) (feature.Intent[Host], error) {
	return plan(h, args.Token, themeedit.Request{ID: "theme.reset", Role: args.Role})
}

func prepareChoose(h Host, args Choice) (feature.Intent[Host], error) {
	return plan(h, args.Token, themeedit.Request{ID: "theme.select", Target: args.Target})
}

func prepareApply(h Host, args Choice) (feature.Intent[Host], error) {
	return plan(h, args.Token, themeedit.Request{ID: "theme.apply", Target: args.Target})
}

func prepareDelete(h Host, args Choice) (feature.Intent[Host], error) {
	return plan(h, args.Token, themeedit.Request{ID: "theme.delete", Target: args.Target})
}

func plan(h Host, token string, r themeedit.Request) (feature.Intent[Host], error) {
	if reason := unavailable(h, feature.Question{Command: r.ID}); reason != "" {
		return nil, errors.New(reason)
	}
	c := h.Themes()
	if err := c.checkToken(h, token); err != nil {
		return nil, err
	}
	p, err := themeedit.Prepare(c.State.editor, environment(h), r)
	if err != nil {
		return nil, err
	}
	return c.planned(h, p), nil
}

// planned is the change that a plan makes.
func (c *Engine) planned(h Host, p themeedit.Plan) *change {
	now := c.now(h)
	v := &change{identity: c.basis(h), before: now.summary(h), next: now, saves: p.Persist}
	v.next.chosen, v.next.own = p.Applied, p.Saved
	v.next.form.Theme = p.SettingsTheme
	if p.SettingsVisible != now.form.Open {
		v.next.form.Open = p.SettingsVisible
		v.next.form.Session++
	}
	if p.NewSession || cmdkernel.Key(p.Editor) != v.before.EditorKey {
		v.next.state = now.state.with(p.Editor, p.NewSession)
	}
	if p.ResetScroll {
		v.next.state = v.next.state.scrolledUp()
	}
	v.after = v.next.summary(h)
	return v
}

func (v *change) Start(Host) (feature.Start, error) {
	return feature.Start{Target: cmdkernel.Target{Facts: facts(v.after)}, Release: func() { v.next = outcome{} }}, nil
}

const themeApplied = "theme.state.applied"

func (v *change) Apply(h Host, e *cmdexec.Execution) error {
	c := h.Themes()
	if h.Closing() || !e.Kernel.CheckContext() || c.basis(h) != v.identity {
		return errChanged
	}
	saved := func() {}
	if v.saves {
		if err := e.Kernel.RequireEffects(themeApplied); err != nil {
			return err
		}
		install, err := h.Settings().Save(v.next.chosen, v.next.own)
		if err != nil {
			return fmt.Errorf("保存主题失败：%w", err)
		}
		saved = install
	}
	if v.before != v.after {
		if err := h.CommandWork().Answer(e).Commit(applied(themeApplied, v.before, v.after), func() {
			saved()
			c.install(h, v.next)
		}); err != nil {
			return err
		}
	}
	if importing(h) { // canceling is all that goes on meanwhile
		h.Files().Slot().Stop()
	}
	h.Repaint()
	return nil
}

// Typing is the arguments of theme.draft: what was typed, which can be a color
// that is not complete yet.
type Typing struct {
	Fields []Field `json:"fields"`
	Role   string  `json:"role,omitempty"`
	Token  string  `json:"projectionToken,omitempty"`
}

type Field struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type typing struct {
	before, after cmdkernel.Target
	next          themeedit.State
	changed       bool
}

func prepareTyping(h Host, args Typing) (feature.Intent[Host], error) {
	c := h.Themes()
	if !c.State.Open() || h.Files().Slot().Busy {
		return nil, fmt.Errorf("请先打开可编辑的主题")
	}
	if args.Token != "" && args.Token != c.token(h) {
		return nil, fmt.Errorf("草稿已变化，请重新查询")
	}
	if err := checkFields(args.Fields); err != nil {
		return nil, err
	}
	next := themeedit.CloneState(c.State.editor)
	if args.Role != "" {
		_, roles := colors.Defaults(next.Draft.Base)
		i := slices.IndexFunc(roles, func(r themeedit.Role) bool { return r.ID == args.Role })
		if i < 0 || !slices.ContainsFunc(args.Fields, func(f Field) bool { return f.Name == "hex" }) {
			return nil, fmt.Errorf("颜色角色需要对应的颜色草稿")
		}
		next.Role, next.Group = args.Role, roles[i].Group
	}
	for _, f := range args.Fields {
		if f.Name == "name" {
			next.Draft.Name = f.Value
			continue
		}
		next.Hex = f.Value
		if themeedit.ValidateColor(f.Value) == nil {
			next.Draft.Colors[next.Role] = strings.ToLower(f.Value)
		}
	}
	next.Error = ""
	if err := themeedit.ValidateColor(next.Hex); err != nil {
		next.Error = err.Error()
	}
	v := &typing{next: next}
	v.before, v.after = panel(c.State.editor), panel(next)
	v.changed = feature.PanelFact.In(v.before).Key != feature.PanelFact.In(v.after).Key
	return v, nil
}

func checkFields(fields []Field) error {
	if len(fields) == 0 || len(fields) > len(Fields) {
		return fmt.Errorf("请提供有效的表单草稿")
	}
	seen := map[string]bool{}
	for _, f := range fields {
		if seen[f.Name] || !slices.Contains(Fields, f.Name) {
			return fmt.Errorf("未知或重复的草稿字段：%s", f.Name)
		}
		seen[f.Name] = true
	}
	return nil
}

func panel(e themeedit.State) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: "theme", Selected: e.Draft.ID, Visible: e.Open, Key: cmdkernel.Key(e)})}}
}

func (v *typing) Start(Host) (feature.Start, error) {
	return feature.Start{Target: v.after, Release: func() { v.next = themeedit.State{} }}, nil
}

func (v *typing) Apply(h Host, e *cmdexec.Execution) error {
	if !v.changed {
		return nil
	}
	c := h.Themes()
	return h.CommandWork().Answer(e).Commit([]cmdkernel.Effect{{Kind: "theme.draft.applied", Before: v.before, After: v.after}}, func() {
		c.State = c.State.with(v.next, false)
		h.Repaint()
	})
}
