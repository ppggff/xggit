package settings

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"xggit/internal/avatar"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/preferences"
	"xggit/internal/settingsview"
	"xggit/internal/typeface"
	"xggit/internal/updatecheck"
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
	if len(args.Fields) == 0 || len(args.Fields) > len(Fields) {
		return nil, errors.New("请提供有效的设置草稿")
	}
	next, err := c.State.typedInto(args.Fields, h.Text, h.Themes())
	if err != nil {
		return nil, err
	}
	before, after := panel(c.State, c.State.Key(h.Text)), panel(c.State, next.Key(h.Text))
	before.Fields, after.Fields = len(Fields), len(Fields)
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
		if !slices.Contains(Fields, args.Reveal) {
			return nil, errors.New("未知设置项")
		}
		target = settingsview.FieldCategory(args.Reveal)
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
		if !slices.Contains(editable, f.Name) || given[f.Name] {
			return s, fmt.Errorf("未知或重复的设置草稿：%s", f.Name)
		}
		given[f.Name] = true
		if n, ok := numberField(f.Name, s.form, text); ok {
			s.typeNumber(f, n)
			continue
		}
		if f.Name == "autoHistoryLimit" {
			s.limit = f.Value
			if n, ok := parseLimit(f.Value, text); ok {
				s.form.AutoHistoryLimit = n
			}
			continue
		}
		if !write(&s.form, f, given, themes) {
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
	value = math.Round(value)
	switch f.Name {
	case "fontSize":
		s.form.FontSize = float32(value)
	case "tabWidth":
		s.form.TabSize = int(value)
	case "hashLength":
		s.form.HashLength = int(value)
	case "graphLaneSpacing":
		s.form.GraphLaneSpacing = int(value)
	case "logFiles":
		s.form.Diagnostics.Files = int(value)
	}
}

var (
	logLevels  = []string{"off", "error", "warn", "info", "debug"}
	logSizes   = []int{1, 2, 4, 8}                  // MiB of one file
	logDays    = []int{1, 3, 7, 14, 30, 90, 0}      // 0 keeps them
	logOutputs = []int{8, 32, 64, 128, 256, 1024}   // KiB of one stream
	batches    = []int{100, 200, 500, 1000, 0}      // 0 reads all commits
	modifiers  = []string{"always", "shift", "alt"} // to see more about a commit
)

// write sets one field that needs no text of its own. It reports whether the
// value is one of those that the field can have.
func write(form *preferences.Form, f Field, given map[string]bool, themes []string) bool {
	if strings.HasPrefix(f.Name, "typeface.") {
		if form.Typefaces == nil {
			form.Typefaces = typeface.Set{}
		}
		return typeface.Edit(form.Typefaces, f.Name, f.Value)
	}
	on := f.Value == "true"
	toggled := on || f.Value == "false"
	toggle := func(field *bool) bool { *field = on; return toggled }
	optional := func(field **bool) bool { *field = &on; return toggled }
	option := func(field *string, options ...string) bool {
		*field = f.Value
		return slices.Contains(options, f.Value)
	}
	count := func(field *int, options []int) bool {
		n, err := strconv.Atoi(f.Value)
		*field = n
		return err == nil && slices.Contains(options, n)
	}
	if list := preferences.HoverList(f.Name); list != "" {
		form.ListHoverDisabled = preferences.WithListHover(form.ListHoverDisabled, list, on)
		return toggled
	}
	switch f.Name {
	case "font":
		form.Font = f.Value
		return true
	case "gitExecutable":
		form.GitExecutable = f.Value
		return true
	case "avatarDirectory":
		form.AvatarDirectory = f.Value
		return true
	case "avatarSource":
		return option(&form.AvatarSource, avatar.Sources()...)
	case "avatarShape":
		return option(&form.AvatarShape, avatar.Rounded, avatar.Circle)
	case "historyBatch":
		return count(&form.HistoryBatch, batches)
	case "diffContext":
		return option(&form.DiffContext, preferences.DiffContexts...)
	case "diffMarkerPosition":
		return option(&form.DiffMarkerPosition, preferences.MarkersFixed, preferences.MarkersNative)
	case "columns":
		form.Layout = 0
		if f.Value == "1" {
			form.Layout = 1
		}
		return f.Value == "1" || f.Value == "2"
	case "wrap":
		form.Wrap, form.SourceWrap = on, nil
		return toggled && !given["diffWrap"] && !given["sourceWrap"]
	case "diffWrap":
		form.SourceWrap = preferences.SourceWrap(on, preferences.SourceWraps(form.Wrap, form.SourceWrap))
		form.Wrap = on
		return toggled && !given["wrap"]
	case "sourceWrap":
		form.SourceWrap = preferences.SourceWrap(form.Wrap, on)
		return toggled && !given["wrap"]
	case "blameWrap":
		return toggle(&form.BlameWrap)
	case "searchContextWrap":
		return toggle(&form.SearchContextWrap)
	case "markdownCodeWrap":
		return toggle(&form.MarkdownCodeWrap)
	case "commandOutputWrap":
		return toggle(&form.CommandOutputWrap)
	case "showWhitespace":
		return toggle(&form.ShowWhitespace)
	case "theme":
		return option(&form.Theme, themes...)
	case "language":
		return option(&form.Language, "zh-Hans", "en")
	case "hoverModifier":
		return option(&form.HoverModifier, modifiers...)
	case "cliFeedback":
		return optional(&form.CLIFeedback)
	case "cliUsageRecording":
		return optional(&form.CLIUsageRecording)
	case "automationEnabled":
		return optional(&form.AutomationEnabled)
	case "activityMotion":
		return optional(&form.ActivityMotion)
	case "autoUpdateChecks":
		return optional(&form.AutoUpdateChecks)
	case "autoUpdateCheckIntervalHours":
		return count(&form.AutoUpdateCheckIntervalHours, updatecheck.Intervals())
	case "toolbarSlots":
		slots := 0
		valid := count(&slots, slotCounts)
		form.ToolbarSlots = &slots
		return valid
	case "recordOperations":
		return toggle(&form.RecordOperations)
	case "logLevel":
		return option(&form.Diagnostics.Level, logLevels...)
	case "logSave":
		return toggle(&form.Diagnostics.Save)
	case "logCaptureGit":
		return toggle(&form.Diagnostics.CaptureGit)
	case "logFileMiB":
		return count(&form.Diagnostics.FileMiB, logSizes)
	case "logDays":
		return count(&form.Diagnostics.Days, logDays)
	case "logOutputKiB":
		return count(&form.Diagnostics.OutputKiB, logOutputs)
	}
	return false
}
