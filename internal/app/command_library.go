package app

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"sort"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandview"
	"xggit/internal/feature"
)

const commandLibraryQueryLimit = 2048

type commandLibraryPanel struct {
	panelSession, listVersion, detailsVersion, revealSerial uint64
	open                                                    bool
	query, kind, selected, source                           string
	revision                                                uint64
	list, details                                           commandview.Reading
}
type savedCommandLibrary struct {
	Open                          bool
	Query, Kind, Selected, Source string
	ListY, DetailsY               float32
}
type UICommandLibraryState struct {
	ListY           float32  `json:"listY"`
	DetailsY        float32  `json:"detailsY"`
	Open            bool     `json:"open"`
	Query           string   `json:"query"`
	Kind            string   `json:"kind"`
	Source          string   `json:"source"`
	Selected        string   `json:"selected"`
	Token           string   `json:"token"`
	Total           int      `json:"total"`
	Matching        []string `json:"matching"`
	SelectedMissing bool     `json:"selectedMissing"`
}

func commandLibraryCommand(id string) bool {
	return id == "commands.library.open" || id == "commands.library.filter" || id == "commands.library.select"
}
func commandLibraryKind(kind string) string {
	if slices.Contains([]string{"query", "action", "preset", "composite"}, kind) {
		return kind
	}
	return "all"
}
func commandLibrarySource(source string) string {
	if slices.Contains([]string{"builtin", "user", "archived"}, source) {
		return source
	}
	return "all"
}
func (p *commandLibraryPanel) snapshot() savedCommandLibrary {
	selected := p.selected
	if selected == "" {
		selected = "ui.state"
	}
	return savedCommandLibrary{p.open, p.query, commandLibraryKind(p.kind), selected, commandLibrarySource(p.source), p.list.Y, p.details.Y}
}
func (p *commandLibraryPanel) restore(v savedCommandLibrary) {
	p.open, p.query, p.kind, p.selected, p.source = v.Open, v.Query, commandLibraryKind(v.Kind), v.Selected, commandLibrarySource(v.Source)
	if len(p.query) > commandLibraryQueryLimit {
		p.query = ""
	}
	if p.selected == "" || len(p.selected) > 128 {
		p.selected = "ui.state"
	}
	valid := func(y float32) float32 {
		if math.IsNaN(float64(y)) || math.IsInf(float64(y), 0) || y < 0 {
			return 0
		}
		return y
	}
	p.list.Y, p.details.Y = valid(v.ListY), valid(v.DetailsY)
	p.revealSerial = 0
	p.revision++
	p.panelSession++
	p.listVersion++
	p.detailsVersion++
}
func (a *App) libraryCommandsByID(specs []UICommandSpec) map[string]UICommandSpec {
	byID := make(map[string]UICommandSpec, len(specs)+len(a.commands.definitions.drafts))
	for _, s := range specs {
		byID[s.ID] = s
	}
	for id, d := range a.commands.definitions.drafts {
		if e := a.commands.definitions.entry(id); e != nil && (e.record != nil && e.record.Archived || !a.definitionDirty(d)) {
			continue
		}
		name := d.Name
		if strings.TrimSpace(name) == "" {
			name = a.tr("未命名命令")
		}
		byID[id] = UICommandSpec{ID: id, Title: name + " · " + a.tr("草稿"), Definition: UICommandDefinitionInfo{Version: 1, Origin: "draft", Kind: d.Kind, Undo: UICommandUndoPolicy{Mode: "none"}}, Disabled: a.tr("请先保存定义后再运行")}
	}
	return byID
}
func (a *App) libraryKnows(id string) bool {
	return builtinCommandExists(id) || a.commands.definitions.entry(id) != nil || a.commands.definitions.drafts[id] != nil
}
func (a *App) commandLibraryToken() string {
	p := &a.commands.library
	drafts := map[string]string{}
	for id, draft := range a.commands.definitions.drafts {
		drafts[id] = a.definitionDraftToken(draft)
	}
	return fmt.Sprintf("library:%s:%p:%d:%d:%d:%s:%s", a.commandRun(), a.commands.definitions.store, p.panelSession, p.revision, a.commands.definitions.revision, cmdkernel.Key(drafts), cmdkernel.Key(struct {
		Open                          bool
		Query, Kind, Selected, Source string
	}{p.open, p.query, commandLibraryKind(p.kind), p.selected, commandLibrarySource(p.source)}))
}
func libraryMatches(id, title string, words []string) bool {
	haystack := strings.ToLower(id + " " + title)
	for _, word := range words {
		if !strings.Contains(haystack, word) {
			return false
		}
	}
	return true
}
func (a *App) commandLibraryState() UICommandLibraryState {
	return a.commandLibraryStateFrom(a.commandObservationSpecs())
}
func (a *App) commandLibraryStateFrom(specs commandObservation) UICommandLibraryState {
	state, _ := a.matchCommandLibrary(specs, false)
	return state
}

// The visible list requests titles with the same draft precedence and
// filtering as its state token. A state-only query never builds the title map.
func (a *App) matchCommandLibrary(specs commandObservation, withTitles bool) (UICommandLibraryState, map[string]string) {
	p := &a.commands.library
	v := UICommandLibraryState{ListY: p.list.Y, DetailsY: p.details.Y, Open: p.open, Query: p.query, Kind: commandLibraryKind(p.kind), Source: commandLibrarySource(p.source), Selected: p.snapshot().Selected, Token: a.commandLibraryToken()}
	// Only user entries and drafts can override an existing ID. Keep the
	// registry in its compact form even when editing a command.
	var overrides map[string]UICommandSpec
	if len(specs.users) != 0 || len(a.commands.definitions.drafts) != 0 {
		overrides = a.libraryCommandsByID(specs.users)
	}
	capacity := len(overrides)
	if v.Source != "user" && v.Source != "archived" {
		capacity += len(specs.builtins)
	}
	v.Matching = make([]string, 0, capacity)
	var titles map[string]string
	if withTitles {
		titles = make(map[string]string, capacity)
	}
	words := strings.Fields(strings.ToLower(p.query))
	add := func(id, title, kind, origin string, archived bool) {
		v.Total++
		if (v.Source == "archived") != archived || v.Source == "builtin" && origin != "builtin" || v.Source == "user" && origin == "builtin" {
			return
		}
		if v.Kind != "all" && v.Kind != kind {
			return
		}
		if len(words) == 0 || libraryMatches(id, title+" "+a.tr(title), words) {
			v.Matching = append(v.Matching, id)
			if withTitles {
				titles[id] = title
			}
		}
	}
	for _, b := range specs.builtins {
		if _, shadowed := overrides[b[0]]; !shadowed {
			add(b[0], b[1], b[2], "builtin", false)
		}
	}
	for id, spec := range overrides {
		e := a.commands.definitions.entry(id)
		add(id, spec.Title, spec.Definition.Kind, spec.Definition.Origin, e != nil && e.record != nil && e.record.Archived)
	}
	sort.Strings(v.Matching)
	v.SelectedMissing = !a.libraryKnows(v.Selected)
	return v, titles
}
func libraryAux(v savedCommandLibrary) *feature.PanelSummary {
	return &feature.PanelSummary{Panel: "command-library", Visible: v.Open, Key: cmdkernel.Key(struct{ Query, Kind, Source string }{v.Query, v.Kind, v.Source}), Category: v.Kind, Selected: v.Selected}
}
func (a *App) resolveCommandLibrary(id string, args cmdexec.Args) (*auxiliaryIntent, error) {
	p := &a.commands.library
	if id != "commands.library.open" && !p.open {
		return nil, fmt.Errorf("请先打开命令库")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.commandLibraryToken() {
		return nil, fmt.Errorf("命令库状态已变化，请重新查询")
	}
	before := p.snapshot()
	after := before
	effect := "command.library.filtered"
	if id == "commands.library.open" || id == "commands.library.filter" {
		if err := prepareCommandLibraryFilter(&after, args); err != nil {
			return nil, err
		}
		if before.Query != after.Query || before.Kind != after.Kind || before.Source != after.Source {
			after.ListY = 0
		}
	}
	switch id {
	case "commands.library.open":
		after.Open = true
		if args.Target != "" {
			if !a.libraryKnows(args.Target) {
				return nil, fmt.Errorf("未知命令")
			}
			after.Selected = args.Target
			if before.Selected != after.Selected {
				after.DetailsY = 0
			}
		}
		effect = "panel.opened"
	case "commands.library.filter":
		if args.Query == nil && args.Kind == "" && args.Source == "" {
			return nil, fmt.Errorf("请提供命令搜索或类型")
		}
	case "commands.library.select":
		if !slices.Contains(a.commandLibraryState().Matching, args.Target) {
			return nil, fmt.Errorf("命令不在当前列表中")
		}
		after.Selected = args.Target
		if before.Selected != after.Selected {
			after.DetailsY = 0
		}
		effect = "command.library.selected"
	}
	token, store := a.commandLibraryToken(), a.commands.definitions.store
	beforeFact, afterFact := libraryAux(before), libraryAux(after)
	beforeFact.Session, afterFact.Session = p.panelSession, p.panelSession
	if !before.Open && after.Open {
		afterFact.Session++
	}
	return &auxiliaryIntent{kind: effect, before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(beforeFact)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(afterFact)}}, changed: !reflect.DeepEqual(before, after), validate: func() error {
		if a.commands.definitions.store != store || a.commandLibraryToken() != token {
			return fmt.Errorf("原命令库目标已变化")
		}
		return nil
	}, swap: func() {
		if before.Query != after.Query || before.Kind != after.Kind || before.Source != after.Source {
			p.listVersion++
		}
		if before.Selected != after.Selected {
			p.detailsVersion++
		}
		if (id == "commands.library.open" && args.Target != "") || id == "commands.library.select" {
			p.revealSerial++
		}
		p.panelSession = afterFact.Session
		p.open, p.query, p.kind, p.selected, p.source = after.Open, after.Query, after.Kind, after.Selected, after.Source
		p.list.Y, p.details.Y = after.ListY, after.DetailsY
		p.revision++
		if id == "commands.library.select" || id == "commands.library.open" {
			if a.commands.definitions.drafts[p.selected] != nil {
				a.commands.definitions.editing = p.selected
			}
		}
	}}, nil
}

func prepareCommandLibraryFilter(after *savedCommandLibrary, args cmdexec.Args) error {
	if args.Query != nil {
		if len(*args.Query) > commandLibraryQueryLimit {
			return fmt.Errorf("命令搜索超过上限")
		}
		after.Query = *args.Query
	}
	if args.Kind != "" {
		if !slices.Contains([]string{"all", "action", "query", "preset", "composite"}, args.Kind) {
			return fmt.Errorf("命令类型无效")
		}
		after.Kind = args.Kind
	}
	if args.Source != "" {
		if !slices.Contains([]string{"all", "builtin", "user", "archived"}, args.Source) {
			return fmt.Errorf("命令来源无效")
		}
		after.Source = args.Source
	}
	return nil
}
