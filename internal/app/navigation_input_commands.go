package app

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/sequence"
)

// Cross-feature coordination. Join the panel to the registry, command
// activation and opaque workspace identities.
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

func (a *App) navigatorToken() string {
	n := a.navigator
	ids := []string{}
	for i := range n.Count() {
		v := n.Candidate(i)
		ids = append(ids, v.ID+":"+v.Disabled+":"+a.navigatorCandidateIdentity(v))
	}
	focus := a.navigationFocus()
	return fmt.Sprintf("navigator:%s:%d:%d:%d:%s", a.commandRun(), n.Revision(), focus.repository, focus.page, cmdkernel.Key(struct {
		Query, Category string
		IDs             []string
	}{n.Query(), n.Category(), ids}))
}
func navigatorActivation(v navCandidate) (string, cmdexec.Args) {
	id, args := navigatorCommand(v)
	if v.Kind == "command" {
		if sequence.UserCommand(id) {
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
	n := a.navigator
	v := UINavigatorState{Token: a.navigatorToken(), Open: a.navigator.Open(), Query: n.Query(), Category: navigator.CategoryID(n.Category()), Selected: n.EffectiveSelection(), RequestedSelection: n.SelectedID(), Count: n.Count(), Total: n.Total(), Candidates: []UINavigatorCandidate{}}
	v.FocusRequested = n.Focus()
	if a.navigator.Open() {
		for i := range n.Count() {
			m := n.Candidate(i)
			id, args := navigatorActivation(m)
			v.Candidates = append(v.Candidates, UINavigatorCandidate{m.ID, m.Kind, m.Title, m.Disabled, UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: "palette"}})
		}
	}
	return v
}

type navigatorHost struct {
	featureHost
	owner *session
}

func (h navigatorHost) CanStep(delta int) bool {
	return h.owner != nil && h.owner.navigation.Can(delta)
}
func (h navigatorHost) Visit(command, repository, target string) (feature.Intent[navigator.Host], error) {
	a := h.a
	v, err := a.resolveReadLifecycle(command, cmdexec.Args{Repository: repository, Target: target})
	if err != nil {
		return nil, err
	}
	return coordinateRead[navigator.Host](a, v), nil
}
func (h navigatorHost) Panel(request navigator.Request) (feature.Intent[navigator.Host], error) {
	a := h.a
	owner := a.navigator.Context()
	if request.Open {
		owner = a.current()
	}
	change, err := a.navigator.Prepare(request, a.navigatorToken, navigatorContext(owner), localeText([]string{a.prefs.Language}), a.navigationSource)
	if err != nil {
		return nil, err
	}
	next, before, after := change.Next, change.Before, change.After
	v := &auxiliaryIntent{kind: change.Kind, changed: change.Applies, swap: func() { a.navigator = next }}
	feature.PanelFact.Set(&v.before, &before)
	feature.PanelFact.Set(&v.after, &after)
	return &linkedCommand[navigator.Host, auxiliaryIntent]{value: v, start: a.beginAuxiliary, apply: a.applyAuxiliary}, nil
}
