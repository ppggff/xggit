package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/avatars"
	"xggit/internal/historyview"
	"xggit/internal/settingsview"
	"xggit/internal/typeface"
	"xggit/internal/updatecheck"
	"xggit/internal/viewstate"
	"xggit/internal/workspacesnapshot"
)

type settingsEditRequest struct {
	Category        string              `json:"category,omitempty"`
	Fields          []cmdexec.FormField `json:"fields,omitempty"`
	ProjectionToken string              `json:"projectionToken,omitempty"`
	Query           *string             `json:"query,omitempty"`
	Reveal          string              `json:"reveal,omitempty"`
}

func settingsDraftRoute() commandRoute {
	return requestCommandRoute(commandIDs("settings.edit"), []feature.ResultID{feature.ResultAuxiliary},
		(*App).resolveSettingsEdit,
		(*App).newAuxiliaryExecution, (*App).applyAuxiliary,
		func(*auxiliaryIntent, settingsEditRequest) commandInvocation { return commandInvocation{} })
}

var settingsDraftFields = slices.Concat([]string{"automationEnabled", "cliUsageRecording", "cliFeedback", "autoUpdateChecks", "autoUpdateCheckIntervalHours", "font", "fontSize", "tabWidth", "hashLength", "graphLaneSpacing", "historyBatch", "autoHistoryLimit", "diffContext", "diffMarkerPosition", "columns", "diffWrap", "sourceWrap", "blameWrap", "searchContextWrap", "markdownCodeWrap", "commandOutputWrap", "showWhitespace", "theme", "language", "hoverModifier", "avatarSource", "avatarDirectory", "avatarShape", "activityMotion", "toolbarSlots", "gitExecutable", "recordOperations", "logLevel", "logSave", "logCaptureGit", "logFileMiB", "logFiles", "logDays", "logOutputKiB"}, listHoverFields(), typeface.Fields())

// Keep the shared wrap field callable by older commands. The form displays the separate fields.
var settingsEditNames = append(slices.Clone(settingsDraftFields), "wrap")

type UISettingsFormState struct {
	Typefaces     map[string]workspacesnapshot.AppTypeface `json:"typefaces,omitempty"`
	Category      string                                   `json:"category"`
	Token         string                                   `json:"token"`
	Key           string                                   `json:"key"`
	Fields        []string                                 `json:"fields"`
	SearchQuery   string                                   `json:"searchQuery,omitempty"`
	RevealedField string                                   `json:"revealedField,omitempty"`
}
type settingsNavigation struct {
	session, revision, revealVersion uint64
	query, reveal                    string
}

func (a *App) activeSettingsNavigation() settingsNavigation {
	if !a.settings || a.settingsNavigation.session != a.settingsSession {
		return settingsNavigation{session: a.settingsSession}
	}
	return a.settingsNavigation
}

type UISettingsNumberState struct {
	Text  string `json:"text"`
	Valid bool   `json:"valid"`
}

func cloneReadingPrefs(d readingPrefs) readingPrefs {
	d.Typefaces = maps.Clone(d.Typefaces)
	d.ListHoverDisabled = slices.Clone(d.ListHoverDisabled)
	d.SourceWrap = sourceWrapOverride(d.Wrap, sourceWrapValue(d.Wrap, d.SourceWrap))
	if d.CLIFeedback != nil {
		x := *d.CLIFeedback
		d.CLIFeedback = &x
	}
	if d.CLIUsageRecording != nil {
		x := *d.CLIUsageRecording
		d.CLIUsageRecording = &x
	}
	if d.AutomationContentRead != nil {
		x := *d.AutomationContentRead
		d.AutomationContentRead = &x
	}
	if d.LegacyAutomation != nil {
		x := *d.LegacyAutomation
		d.LegacyAutomation = &x
	}
	if d.AutomationEnabled != nil {
		x := *d.AutomationEnabled
		d.AutomationEnabled = &x
	}
	if d.ActivityMotion != nil {
		x := *d.ActivityMotion
		d.ActivityMotion = &x
	}
	if d.AutoUpdateChecks != nil {
		x := *d.AutoUpdateChecks
		d.AutoUpdateChecks = &x
	}
	if d.ToolbarSlots != nil {
		x := *d.ToolbarSlots
		d.ToolbarSlots = &x
	}
	return d
}
func cloneNumberDrafts(in map[string]*viewstate.NumberInput) map[string]*viewstate.NumberInput {
	out := maps.Clone(in)
	for k, v := range in {
		if v != nil {
			x := *v
			out[k] = &x
		}
	}
	return out
}
func (a *App) settingsNumbers() map[string]UISettingsNumberState {
	return a.settingsNumbersFor(a.settingsDraft, a.numberDrafts)
}
func (a *App) settingsNumbersFor(d readingPrefs, numbers map[string]*viewstate.NumberInput) map[string]UISettingsNumberState {
	out := map[string]UISettingsNumberState{}
	for _, name := range []string{"fontSize", "tabWidth", "hashLength", "graphLaneSpacing", "logFiles"} {
		key, _, _, _, ok := a.settingsNumberSpec(name, d)
		if ok {
			if n := numbers[key]; n != nil && n.Initialized {
				out[name] = UISettingsNumberState{n.Draft, n.Valid}
			}
		}
	}
	return out
}
func (a *App) settingsFormState() UISettingsFormState {
	key := a.settingsDraftKey(a.settingsDraft, a.numberDrafts)
	category := settingsview.NormalizeCategory(a.settingsCategory)
	navigation := a.activeSettingsNavigation()
	return UISettingsFormState{Category: category, Token: fmt.Sprintf("settings:%s:%d:%s:%s:%d", a.commandRun(), a.settingsSession, category, key, navigation.revision), Key: key, Fields: slices.Clone(settingsDraftFields),
		SearchQuery: navigation.query, RevealedField: navigation.reveal, Typefaces: maps.Clone(a.settingsDraft.Typefaces)}
}
func (a *App) settingsDraftKey(d readingPrefs, numbers map[string]*viewstate.NumberInput) string {
	return cmdkernel.Key(struct {
		Draft   readingPrefs
		Limit   string
		Numbers map[string]UISettingsNumberState
	}{d, d.autoLimitText, a.settingsNumbersFor(d, numbers)})
}
func (a *App) settingsNumberSpec(name string, d readingPrefs) (key string, value, lo, hi float64, ok bool) {
	switch name {
	case "fontSize":
		return "font-size", float64(d.FontSize), 9, 30, true
	case "tabWidth":
		return a.tr("Tab 宽度"), float64(d.TabSize), 1, 16, true
	case "hashLength":
		return a.tr("短 hash 长度"), float64(d.HashLength), 7, 64, true
	case "graphLaneSpacing":
		return "graph-lane-spacing", float64(historyview.NormalizeGraphLaneSpacing(d.GraphLaneSpacing)), historyview.MinGraphLaneSpacing, historyview.MaxGraphLaneSpacing, true
	case "logFiles":
		return a.tr("保留文件数"), float64(d.Diagnostics.Files), 1, 8, true
	}
	return
}
func (a *App) resolveSettingsEdit(_ string, args settingsEditRequest) (*auxiliaryIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	return a.resolveSettingsFields(args, true)
}
func (a *App) resolveSettingsFields(args settingsEditRequest, requireOpen bool) (*auxiliaryIntent, error) {
	if requireOpen && !a.settings {
		return nil, fmt.Errorf("请先打开设置")
	}
	if requireOpen && a.connections.VerifiesSettings() {
		return nil, fmt.Errorf("请等待设置探测完成")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.settingsFormState().Token {
		return nil, fmt.Errorf("设置草稿已变化，请重新查询")
	}
	if args.Category != "" || args.Query != nil || args.Reveal != "" {
		if !requireOpen {
			return nil, fmt.Errorf("无效设置操作")
		}
		return a.resolveSettingsNavigation(args)
	}
	if len(args.Fields) == 0 || len(args.Fields) > len(settingsDraftFields) {
		return nil, fmt.Errorf("请提供有效的设置草稿")
	}
	d := cloneReadingPrefs(a.settingsDraft)
	numbers := cloneNumberDrafts(a.numberDrafts)
	if numbers == nil {
		numbers = map[string]*viewstate.NumberInput{}
	}
	seen := map[string]bool{}
	gitChanged := false
	for _, f := range args.Fields {
		if !slices.Contains(settingsEditNames, f.Name) || seen[f.Name] {
			return nil, fmt.Errorf("未知或重复的设置草稿：%s", f.Name)
		}
		seen[f.Name] = true
		if strings.HasPrefix(f.Name, "typeface.") {
			if d.Typefaces == nil {
				d.Typefaces = typeface.Set{}
			}
			if !typeface.Edit(d.Typefaces, f.Name, f.Value) {
				return nil, fmt.Errorf("设置草稿选项无效：%s", f.Name)
			}
			continue
		}
		if key, _, lo, hi, ok := a.settingsNumberSpec(f.Name, d); ok {
			n := numbers[key]
			if n == nil {
				n = &viewstate.NumberInput{}
				numbers[key] = n
			}
			n.Draft, n.Initialized = f.Value, true
			v, valid := settingsNumberValue(f.Value, lo, hi)
			n.Valid = valid
			if n.Valid {
				v = math.Round(v)
				switch f.Name {
				case "fontSize":
					d.FontSize = float32(v)
				case "tabWidth":
					d.TabSize = int(v)
				case "hashLength":
					d.HashLength = int(v)
				case "graphLaneSpacing":
					d.GraphLaneSpacing = int(v)
				case "logFiles":
					d.Diagnostics.Files = int(v)
				}
			}
			// The framework keeps marked text, selection and focus. Command edits
			// replace only its draft; selection restoration is owned by the view.
			continue
		}
		b := f.Value == "true"
		be := f.Value != "true" && f.Value != "false"
		n, ne := strconv.Atoi(f.Value)
		invalid := false
		if list := listHoverList(f.Name); list != "" {
			if be {
				return nil, fmt.Errorf("设置草稿选项无效：%s", f.Name)
			}
			d.ListHoverDisabled = setListHover(d.ListHoverDisabled, list, b)
			continue
		}
		switch f.Name {
		case "font":
			d.Font = f.Value
		case "gitExecutable":
			gitChanged = d.GitExecutable != f.Value
			d.GitExecutable = f.Value
		case "autoHistoryLimit":
			d.autoLimitText = f.Value
			if v, ok := parseAutoLimit(f.Value, a.prefs.Language); ok {
				d.AutoHistoryLimit = v
			}
		case "historyBatch":
			invalid = ne != nil || !slices.Contains([]int{0, 100, 200, 500, 1000}, n)
			d.HistoryBatch = n
		case "diffContext":
			invalid = !slices.Contains(diffContextChoices, f.Value)
			d.DiffContext = f.Value
		case "diffMarkerPosition":
			invalid = f.Value != diffMarkerFixed && f.Value != diffMarkerNative
			d.DiffMarkerPosition = f.Value
		case "columns":
			invalid = f.Value != "1" && f.Value != "2"
			d.Layout = 0
			if f.Value == "1" {
				d.Layout = 1
			}
		case "wrap":
			invalid = be || seen["diffWrap"] || seen["sourceWrap"]
			d.Wrap, d.SourceWrap = b, nil
		case "diffWrap":
			invalid = be || seen["wrap"]
			d.SourceWrap = sourceWrapOverride(b, sourceWrapValue(d.Wrap, d.SourceWrap))
			d.Wrap = b
		case "sourceWrap":
			invalid = be || seen["wrap"]
			d.SourceWrap = sourceWrapOverride(d.Wrap, b)
		case "blameWrap":
			invalid, d.BlameWrap = be, b
		case "searchContextWrap":
			invalid, d.SearchContextWrap = be, b
		case "markdownCodeWrap":
			invalid, d.MarkdownCodeWrap = be, b
		case "commandOutputWrap":
			invalid, d.CommandOutputWrap = be, b
		case "showWhitespace":
			invalid = be
			d.ShowWhitespace = b
		case "theme":
			valid := false
			for _, t := range a.themeList(a.prefs.Language) {
				valid = valid || t.ID == f.Value
			}
			invalid = !valid
			d.Theme = f.Value
		case "language":
			invalid = f.Value != "zh-Hans" && f.Value != "en"
			d.Language = f.Value
		case "hoverModifier":
			invalid = !slices.Contains([]string{"shift", "alt", "always"}, f.Value)
			d.HoverModifier = f.Value
		case "avatarSource":
			invalid = avatars.Settings{Source: f.Value}.Known().Source != f.Value
			d.AvatarSource = f.Value
		case "avatarDirectory":
			d.AvatarDirectory = f.Value
		case "avatarShape":
			invalid = avatars.Settings{Shape: f.Value}.Known().Shape != f.Value
			d.AvatarShape = f.Value
		case "cliFeedback":
			invalid = be
			d.CLIFeedback = &b
		case "cliUsageRecording":
			invalid = be
			d.CLIUsageRecording = &b
		case "automationEnabled":
			invalid = be
			d.AutomationEnabled = &b
		case "activityMotion":
			invalid = be
			d.ActivityMotion = &b
		case "autoUpdateChecks":
			invalid = be
			d.AutoUpdateChecks = &b
		case "autoUpdateCheckIntervalHours":
			invalid = ne != nil || !slices.Contains(updatecheck.Intervals(), n)
			d.AutoUpdateCheckIntervalHours = n
		case "toolbarSlots":
			invalid = ne != nil || n < 0 || n > 5
			d.ToolbarSlots = &n
		case "recordOperations":
			invalid = be
			d.RecordOperations = b
		case "logLevel":
			invalid = !slices.Contains([]string{"off", "error", "warn", "info", "debug"}, f.Value)
			d.Diagnostics.Level = f.Value
		case "logSave":
			invalid = be
			d.Diagnostics.Save = b
		case "logCaptureGit":
			invalid = be
			d.Diagnostics.CaptureGit = b
		case "logFileMiB":
			invalid = ne != nil || !slices.Contains([]int{1, 2, 4, 8}, n)
			d.Diagnostics.FileMiB = n
		case "logDays":
			invalid = ne != nil || !slices.Contains([]int{0, 1, 3, 7, 14, 30, 90}, n)
			d.Diagnostics.Days = n
		case "logOutputKiB":
			invalid = ne != nil || !slices.Contains([]int{8, 32, 64, 128, 256, 1024}, n)
			d.Diagnostics.OutputKiB = n
		}
		if invalid {
			return nil, fmt.Errorf("设置草稿选项无效：%s", f.Name)
		}
	}
	if seen["logFileMiB"] && !seen["logOutputKiB"] {
		d.Diagnostics.OutputKiB = min(d.Diagnostics.OutputKiB, d.Diagnostics.FileMiB*128)
	}
	if seen["logOutputKiB"] && d.Diagnostics.OutputKiB > d.Diagnostics.FileMiB*128 {
		return nil, fmt.Errorf("日志输出超过轮转文件限制")
	}
	before := a.settingsFormState()
	nextKey := a.settingsDraftKey(d, numbers)
	v := &auxiliaryIntent{kind: "settings.draft.applied", changed: before.Key != nextKey}
	feature.PanelFact.Set(&v.before, &feature.PanelSummary{Panel: "settings", Visible: a.settings, Key: before.Key, Fields: len(settingsDraftFields), SettingsSession: a.settingsSession})
	x := *feature.PanelFact.In(v.before)
	x.Key = nextKey
	feature.PanelFact.Set(&v.after, &x)
	v.swap = func() {
		a.settingsDraft = d
		a.numberDrafts = numbers
		if gitChanged {
			a.connections.ForgetProgram()
		}
	}
	return v, nil
}
func (a *App) editSetting(name, value, source string) {
	a.submitSettingsEdit(source, settingsEditRequest{Fields: []cmdexec.FormField{{Name: name, Value: value}}})
}

func (a *App) resolveSettingsNavigation(args settingsEditRequest) (*auxiliaryIntent, error) {
	present := 0
	for _, set := range []bool{args.Category != "", args.Query != nil, args.Reveal != ""} {
		if set {
			present++
		}
	}
	if present != 1 || len(args.Fields) != 0 {
		return nil, fmt.Errorf("请提供一项设置导航操作")
	}
	before := a.activeSettingsNavigation()
	next := before
	category := settingsview.NormalizeCategory(a.settingsCategory)
	nextCategory := category
	kind := "settings.category.applied"
	switch {
	case args.Query != nil:
		if len(*args.Query) > 1024 {
			return nil, fmt.Errorf("设置搜索内容过长")
		}
		next.query, next.reveal = *args.Query, ""
		kind = "settings.search.applied"
	case args.Reveal != "":
		if args.Reveal == "wrap" {
			args.Reveal = "diffWrap"
		}
		if !slices.Contains(settingsDraftFields, args.Reveal) {
			return nil, fmt.Errorf("未知设置项")
		}
		nextCategory = settingsview.FieldCategory(args.Reveal)
		next.query, next.reveal = "", args.Reveal
		next.revealVersion++
		kind = "settings.reveal.applied"
	default:
		if settingsview.NormalizeCategory(args.Category) != args.Category {
			return nil, fmt.Errorf("无效设置分类")
		}
		nextCategory, next.query, next.reveal = args.Category, "", ""
	}
	v := &auxiliaryIntent{kind: kind, changed: next != before || category != nextCategory}
	feature.PanelFact.Set(&v.before, &feature.PanelSummary{Panel: "settings", Visible: a.settings, Key: category, Selected: before.reveal, SettingsSession: a.settingsSession})
	after := *feature.PanelFact.In(v.before)
	after.Key, after.Selected = nextCategory, next.reveal
	feature.PanelFact.Set(&v.after, &after)
	v.swap = func() {
		next.revision++
		a.settingsNavigation = next
		if category != nextCategory {
			a.settingsCategory = nextCategory
			a.settingsScroll.X, a.settingsScroll.Y = 0, 0
			a.settingsScroll.Version++
		}
	}
	return v, nil
}

func (a *App) submitSettingsEdit(source string, args settingsEditRequest) cmdexec.Result {
	raw, _ := json.Marshal(args)
	return a.invokeRawCommand("settings.edit", source, raw)
}

func settingsDraftDefinition() commandDefinition {
	str := func(name, title string, required bool) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: required}
	}
	choice := func(name, title string, values ...string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: true, Enum: values}
	}
	def := func(id string, handler commandHandler, admission feature.Admission, undo commandUndo, contract commandContract, title, action string, repo, page, async bool, args ...feature.Parameter) commandDefinition {
		return commandDefinition{handler: handler, contract: contract, admission: admission, undo: undo, UICommandSpec: UICommandSpec{ID: id, Title: title, Parameters: args}, repository: repo, page: page, async: async, action: action}
	}
	return def("settings.edit", handleSettingsDraft, feature.AdmitResolved, undoNone, contract(availableBase, stateSettingsDraft, feature.ResultAuxiliary), "编辑设置草稿", "settings-draft", false, false, false, feature.Parameter{Name: "fields", Title: "设置草稿", Type: "object[]", Fields: []feature.Parameter{choice("name", "设置字段", settingsEditNames...), str("value", "草稿值", true)}}, str("projectionToken", "设置草稿版本", false), feature.Parameter{Name: "category", Title: "设置分类", Type: "string", Enum: []string{"general", "reading", "typefaces", "list-hover", "repository", "connection", "diagnostics"}}, str("query", "搜索设置项", false), feature.Parameter{Name: "reveal", Title: "定位设置项", Type: "string", Enum: settingsEditNames})
}
