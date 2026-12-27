package app

// Cross-feature coordination. Compare live command and history projections on their owner
// thread.

import (
	"slices"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

func (a *App) uiStateToken() cmdkernel.StateToken { return a.observeUIState(false).Token }

// Builtins contribute only these four fields, in registry order, to the
// state fingerprint. User definitions retain their full dynamic schema.
type commandObservation struct {
	builtins [][4]string // ID, localized title, kind, disabled reason
	users    []UICommandSpec
}

func (o commandObservation) count() int { return len(o.builtins) + len(o.users) }

// The panel and navigator need labels and live availability, without a copy
// of every command's parameter tree and result contracts.
func (o commandObservation) choice(i int) (id, title, disabled string) {
	if i < len(o.builtins) {
		row := o.builtins[i]
		return row[0], row[1], row[3]
	}
	user := &o.users[i-len(o.builtins)]
	return user.ID, user.Title, user.Disabled
}

func (a *App) commandObservationSpecs() commandObservation {
	n := commandObservationCount()
	builtins := make([][4]string, n)
	for i := range n {
		d := commandObservationDefinition(i)
		kind := "action"
		if d.handler.query() {
			kind = "query"
		}
		builtins[i] = [4]string{d.ID, a.tr(d.Title), kind, a.commandDisabled(d)}
	}
	return commandObservation{builtins: builtins, users: a.userCommandSpecs()}
}

// Clone at the ownership boundary instead of decoding the complete snapshot
// again. Returned mutable containers must never alias application state.
func cloneUIQuery(q gitread.Query) gitread.Query {
	q.Tips = slices.Clone(q.Tips)
	q.Exact = slices.Clone(q.Exact)
	q.Filters = slices.Clone(q.Filters)
	return q
}
