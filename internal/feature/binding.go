package feature

// Handler identifies the single typed implementation installed for a command.
// It carries neither a callback nor a writable owner.
type Handler string

func HandlerFor(id string) Handler { return Handler("feature:" + id) }

// RouteInfo is the read-only part of an installed binding. The handler's
// actual ports decide whether it is a query, even for renamed commands.
type RouteInfo struct{ Valid, Query bool }

func DescribeRoute(id string, result ResultID, prepares, answers bool) RouteInfo {
	return RouteInfo{Valid: id != "" && result != "" && prepares != answers, Query: answers}
}
