package app

// Cross-feature coordination. Join the panel to the registry, command activation and opaque
// workspace identities.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/sequence"
)

type UINavigatorCandidate = navigator.ObservedCandidate[UICommandRequest]
type UINavigatorState = navigator.ObservedState[UICommandRequest]

func (a *App) navigatorToken() string {
	focus := a.navigationFocus()
	return a.navigator.Token(a.commandRun(), focus.repository, focus.page, a.navigatorCandidateIdentity)
}
func navigatorActivation(v navCandidate) (string, feature.Destination) {
	id, args := navigatorCommand(v)
	return v.Activation(id, args, func(id string) navigator.FormPolicy {
		if sequence.UserCommand(id) {
			return navigator.FormPolicy{User: true}
		}
		d, ok := findCommand(id)
		if !ok {
			return navigator.FormPolicy{}
		}
		return navigator.FormPolicy{Known: true, Preview: d.form.previewState, Direct: d.form.navigatorDirect, NeedsForm: commandNeedsForm(d)}
	})
}
func (a *App) navigatorUIState() UINavigatorState {
	return navigator.Observe(a.navigator, a.navigatorToken(), func(m navCandidate) UICommandRequest {
		id, args := navigatorActivation(m)
		return UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: "palette"}
	})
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
	v, err := a.prepareVisit(command, repository, target)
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
	change, err := a.navigator.Prepare(request, a.navigatorToken, navigatorContext(owner), english.Text([]string{a.prefs.Language}), a.navigationSource)
	if err != nil {
		return nil, err
	}
	next, before, after := change.Next, change.Before, change.After
	v := &auxiliaryIntent{kind: change.Kind, changed: change.Applies, swap: func() { a.navigator = next }}
	feature.PanelFact.Set(&v.before, &before)
	feature.PanelFact.Set(&v.after, &after)
	return coordinateAuxiliary[navigator.Host](a, v), nil
}
