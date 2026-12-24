package app

import (
	"fmt"
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

var navigatorCategories = []string{"all", "repositories", "worktrees", "branches", "remotes", "tags", "commits", "pages", "favorites", "recent", "commands"}

type UINavigatorCandidate struct {
	ID         string           `json:"id"`
	Kind       string           `json:"kind"`
	Title      string           `json:"title"`
	Disabled   string           `json:"disabledReason,omitempty"`
	Activation UICommandRequest `json:"activation"`
}
type UINavigatorState struct {
	FocusRequested     bool                   `json:"focusRequested"`
	Token              string                 `json:"token"`
	Open               bool                   `json:"open"`
	Query              string                 `json:"query"`
	Category           string                 `json:"category"`
	Selected           string                 `json:"selected"`
	RequestedSelection string                 `json:"requestedSelection"`
	Count              int                    `json:"count"`
	Total              int                    `json:"total"`
	Candidates         []UINavigatorCandidate `json:"candidates"`
}

func navigatorInputCommand(id string) bool {
	return id == "navigation.open" || id == "navigation.input" || id == "navigation.select"
}
func navigatorCategoryID(label string) string {
	if i := slices.Index(navCategories, label); i >= 0 {
		return navigatorCategories[i]
	}
	return "all"
}
func (a *App) navigatorToken() string {
	n := &a.navigator
	ids := []string{}
	for _, v := range n.results {
		ids = append(ids, v.Item.ID+":"+v.Item.Disabled+":"+a.navigatorCandidateIdentity(v.Item))
	}
	focus := a.navigationFocus()
	return fmt.Sprintf("navigator:%s:%d:%d:%d:%s", a.commandRun(), n.revision, focus.repository, focus.page, cmdkernel.Key(struct {
		Query, Category string
		IDs             []string
	}{n.query, n.category, ids}))
}
func navigatorActivation(v navCandidate) (string, cmdexec.Args) {
	id, args := navigatorCommand(v)
	if v.Kind == "command" {
		if sequenceCommandID(id) {
			return "commands.open", cmdexec.Args{Target: id}
		}
		if id == "commands.open" || id == "settings.open" {
			return id, args
		}
		d, ok := findCommand(id)
		if id == "ui.state" || ok && commandNeedsForm(d) && id != "commands.library.open" && id != "page.cancel" && id != "repo.close" && id != "page.close" && id != "page.refresh" && id != "page.query.retry" && v.Command != "search-history" && v.Command != "search-code" {
			return "commands.open", cmdexec.Args{Target: id}
		}
	}
	return id, args
}
func (a *App) navigatorUIState() UINavigatorState {
	n := &a.navigator
	v := UINavigatorState{Token: a.navigatorToken(), Open: a.palette, Query: n.query, Category: navigatorCategoryID(n.category), Selected: navigatorEffectiveSelection(n), RequestedSelection: n.selectedID, Count: len(n.results), Total: n.total, Candidates: []UINavigatorCandidate{}}
	v.FocusRequested = n.focus
	if a.palette {
		for _, m := range n.results {
			id, args := navigatorActivation(m.Item)
			v.Candidates = append(v.Candidates, UINavigatorCandidate{m.Item.ID, m.Item.Kind, m.Item.Title, m.Item.Disabled, UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: "palette"}})
		}
	}
	return v
}

// Effective selection mirrors the read-only row highlight. A missing requested
// identity is retained until a semantic selection command publishes a new one.
func navigatorEffectiveSelection(n *navigatorState) string {
	if n.row >= 0 && n.row < len(n.results) {
		return n.results[n.row].Item.ID
	}
	return ""
}
func navAux(n *navigatorState, open bool) *feature.PanelSummary {
	return &feature.PanelSummary{Panel: "navigator", Visible: open, Key: cmdkernel.Key(struct{ Query, Category string }{n.query, n.category}), Category: navigatorCategoryID(n.category), Selected: n.selectedID, Count: len(n.results), FocusRequested: n.focus}
}
func (a *App) resolveNavigatorInput(id string, args cmdexec.Args) (*auxiliaryIntent, error) {
	n := &a.navigator
	if id != "navigation.open" && !a.palette {
		return nil, fmt.Errorf("请先打开快速跳转")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.navigatorToken() {
		return nil, fmt.Errorf("跳转候选已变化，请重新查询")
	}
	v := &auxiliaryIntent{kind: "navigator.input.applied"}
	feature.PanelFact.Set(&v.before, navAux(n, a.palette))
	if id == "navigation.open" {
		if a.palette {
			x := *feature.PanelFact.In(v.before)
			x.FocusRequested = true
			feature.PanelFact.Set(&v.after, &x)
			v.swap = func() { n.focus = true; n.focusSerial++ }
			v.changed = !n.focus
			v.kind = "navigator.focus.requested"
			return v, nil
		}
		x := navigatorState{category: "全部", row: -1, focus: true, context: a.current(), revision: n.revision + 1, inputSession: n.inputSession + 1, focusSerial: n.focusSerial + 1, readingVersion: n.readingVersion + 1, dirty: true}
		a.refreshNavigatorSource(&x)
		x.refresh(a.prefs.Language)
		feature.PanelFact.Set(&v.after, navAux(&x, true))
		v.kind = "panel.opened"
		v.changed = true
		v.swap = func() { a.navigator = x; a.palette = true }
		return v, nil
	}
	if id == "navigation.select" {
		row := -1
		if args.Target != "" {
			if args.Direction != "" {
				return nil, fmt.Errorf("请选择目标或方向")
			}
			for i, m := range n.results {
				if m.Item.ID == args.Target {
					row = i
					break
				}
			}
		} else if args.Direction == "next" || args.Direction == "previous" {
			delta := 1
			if args.Direction == "previous" {
				delta = -1
			}
			if len(n.results) > 0 {
				row = n.row
				for i := 0; i < len(n.results); i++ {
					row = (row + delta + len(n.results)) % len(n.results)
					if n.results[row].Item.Disabled == "" {
						break
					}
				}
			}
		} else {
			return nil, fmt.Errorf("请选择目标或方向")
		}
		if row < 0 || row >= len(n.results) || n.results[row].Item.Disabled != "" {
			return nil, fmt.Errorf("跳转候选不可用")
		}
		x := *feature.PanelFact.In(v.before)
		x.Selected = n.results[row].Item.ID
		feature.PanelFact.Set(&v.after, &x)
		v.kind = "navigator.selection.applied"
		v.changed = n.selectedID != x.Selected
		v.swap = func() {
			n.row = row
			n.selectedID = x.Selected
			n.revision++
			if args.Direction != "" {
				n.revealSerial++
				n.revealIndex = row
			}
		}
		return v, nil
	}
	if args.Query == nil && args.Category == "" {
		return nil, fmt.Errorf("请提供跳转输入或类型")
	}
	query, category := n.query, n.category
	if args.Query != nil {
		query = *args.Query
	}
	if args.Category != "" {
		i := slices.Index(navigatorCategories, args.Category)
		if i < 0 {
			return nil, fmt.Errorf("跳转类型无效")
		}
		category = navCategories[i]
	}
	x := navigatorState{query: query, category: category, lastQuery: n.lastQuery, lastCategory: n.lastCategory, selectedID: n.selectedID, source: n.source, commits: n.commits, sourceIncludesCommits: n.sourceIncludesCommits, context: n.context, row: n.row, revision: n.revision + 1, dirty: n.dirty}
	a.refreshNavigatorSource(&x)
	x.refresh(a.prefs.Language)
	feature.PanelFact.Set(&v.after, navAux(&x, true))
	v.changed = query != n.query || category != n.category || n.dirty
	v.swap = func() {
		n.query, n.category, n.lastQuery, n.lastCategory = query, category, x.lastQuery, x.lastCategory
		n.selectedID, n.row, n.total = x.selectedID, x.row, x.total
		n.source, n.commits, n.results, n.position = x.source, x.commits, x.results, x.position
		n.sourceIncludesCommits = x.sourceIncludesCommits
		n.readingVersion++
		n.revealSerial++
		n.revealIndex = x.row
		n.sourceHead = x.sourceHead
		n.revision = x.revision
		n.dirty = false
		n.err = ""
	}
	return v, nil
}
