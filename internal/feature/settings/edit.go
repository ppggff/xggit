package settings

import (
	"errors"
	"fmt"
	"math"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/settingsview"
)

// Edit is the arguments of settings.edit: values for the form, or one step to
// another place in the window.
type Edit struct {
	Category string  `json:"category,omitempty"`
	Fields   []Field `json:"fields,omitempty"`
	Token    string  `json:"projectionToken,omitempty"`
	Query    *string `json:"query,omitempty"`
	Reveal   string  `json:"reveal,omitempty"`
}

type Field = cmdexec.FormField

const searched = "settings.search.applied"

// change is an edit of the form, or a step to another place in the window.
type change struct {
	kind          string
	before, after feature.PanelSummary
	next          State
	program       bool // the form names another Git program
	changed       bool
}

func prepareEdit(h Host, args Edit) (feature.Intent[Host], error) {
	c := h.Settings()
	if h.Closing() {
		return nil, errors.New("应用正在关闭")
	}
	if !c.State.open {
		return nil, errors.New("请先打开设置")
	}
	if h.Git().Verifying() {
		return nil, errors.New("请等待设置探测完成")
	}
	if args.Token != "" && args.Token != c.Token(h) {
		return nil, errors.New("设置草稿已变化，请重新查询")
	}
	if args.Category != "" || args.Query != nil || args.Reveal != "" {
		return c.moved(args)
	}
	if len(args.Fields) == 0 || len(args.Fields) > len(catalog.visible) {
		return nil, errors.New("请提供有效的设置草稿")
	}
	next, err := c.State.typedInto(args.Fields, h.Text, h.Themes())
	if err != nil {
		return nil, err
	}
	before, after := panel(c.State, c.State.Key(h.Text)), panel(c.State, next.Key(h.Text))
	before.Fields, after.Fields = len(catalog.visible), len(catalog.visible)
	return &change{
		kind: "settings.draft.applied", before: before, after: after, next: next, changed: before != after,
		program: next.form.GitExecutable != c.State.form.GitExecutable,
	}, nil
}

// moved is the step to another category, or to what a search finds.
func (c *Engine) moved(args Edit) (*change, error) {
	steps := 0
	for _, given := range []bool{args.Category != "", args.Query != nil, args.Reveal != ""} {
		if given {
			steps++
		}
	}
	if steps != 1 || len(args.Fields) != 0 {
		return nil, errors.New("请提供一项设置导航操作")
	}
	at, category := c.State.placed(), c.State.Category()
	v := &change{kind: "settings.category.applied", next: c.State}
	next, target := at, category
	switch {
	case args.Query != nil:
		if len(*args.Query) > 1024 {
			return nil, errors.New("设置搜索内容过长")
		}
		next.query, next.field = *args.Query, ""
		v.kind = searched
	case args.Reveal != "":
		if args.Reveal == "wrap" {
			args.Reveal = "diffWrap"
		}
		d, ok := catalog.byName[args.Reveal]
		if !ok {
			return nil, errors.New("未知设置项")
		}
		target = d.category
		next.query, next.field = "", args.Reveal
		next.reveals++
		v.kind = "settings.reveal.applied"
	default:
		if settingsview.NormalizeCategory(args.Category) != args.Category {
			return nil, errors.New("无效设置分类")
		}
		target, next.query, next.field = args.Category, "", ""
	}
	v.changed = next != at || target != category
	v.before, v.after = panel(c.State, category), panel(c.State, target)
	v.before.Selected, v.after.Selected = at.field, next.field
	next.revision++
	v.next.place = next
	if target != category {
		v.next.category = target
		v.next.reading = Reading{Version: c.State.reading.Version + 1}
	}
	return v, nil
}

func (v *change) Start(Host) (feature.Start, error) {
	return feature.Start{Target: cmdkernel.Target{Facts: facts(v.after)}, Release: func() { v.next = State{} }}, nil
}

// Transient keeps the text of a search to the window.
func (v *change) Transient() bool { return v.kind == searched }

func (v *change) Apply(h Host, e *cmdexec.Execution) error {
	if !v.changed {
		return nil
	}
	return h.Answer(e).Commit(applied(v.kind, v.before, v.after), func() {
		h.Settings().State = v.next
		if v.program {
			h.Git().Forget()
		}
	})
}

func facts(s feature.PanelSummary) cmdkernel.Facts {
	return cmdkernel.Facts{feature.PanelFact.Of(&s)}
}

func applied(kind string, before, after feature.PanelSummary) []cmdkernel.Effect {
	return []cmdkernel.Effect{{Kind: kind, Before: cmdkernel.Target{Facts: facts(before)}, After: cmdkernel.Target{Facts: facts(after)}}}
}

// typedInto writes values into the form. Numbers and the history limit keep what
// was typed until it can be used.
func (s State) typedInto(fields []Field, text func(string) string, themes []string) (State, error) {
	s.form = s.form.Clone()
	s = s.numbered()
	given := map[string]bool{}
	for _, f := range fields {
		d, ok := catalog.byName[f.Name]
		if !ok || given[f.Name] {
			return s, fmt.Errorf("未知或重复的设置草稿：%s", f.Name)
		}
		given[f.Name] = true
		if d.number != nil {
			s.typeNumber(f, d.number.current(s.form, text))
			continue
		}
		if f.Name == "autoHistoryLimit" {
			s.limit = f.Value
			if n, ok := parseLimit(f.Value, text); ok {
				s.form.AutoHistoryLimit = n
			}
			continue
		}
		if !d.write(&s.form, input{Field: f, given: given, themes: themes}) {
			return s, fmt.Errorf("设置草稿选项无效：%s", f.Name)
		}
	}
	logs := &s.form.Diagnostics
	if given["logFileMiB"] && !given["logOutputKiB"] {
		logs.OutputKiB = min(logs.OutputKiB, logs.FileMiB*128)
	}
	if given["logOutputKiB"] && logs.OutputKiB > logs.FileMiB*128 {
		return s, errors.New("日志输出超过轮转文件限制")
	}
	return s, nil
}

// typeNumber writes to maps that belong to s alone.
func (s *State) typeNumber(f Field, field number) {
	n := s.numbers[field.key]
	n.Draft, n.Initialized = f.Value, true
	value, valid := field.parse(f.Value)
	n.Valid = valid
	s.numbers[field.key] = n
	if !valid {
		return
	}
	field.set(&s.form, int(math.Round(value)))
}
