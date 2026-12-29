package app

import (
	"reflect"
	"testing"

	"xggit/internal/feature/cli"
)

// A dispatcher can pass its opaque receiver only to the approved
// handlers. Passing App itself would make every exported operation
// obtainable through a Go interface assertion.
func TestCLIDispatchPortsExposeNoWindowOperations(t *testing.T) {
	var _ cli.Dispatcher[cliService] = automationRoutes
	var _ cli.UIRoutes[cliViewPort, cli.Scope] = automationUI
	for _, port := range []reflect.Type{reflect.TypeFor[cliService](), reflect.TypeFor[cliViewPort]()} {
		if port.Kind() != reflect.Struct || port.NumMethod() != 0 || reflect.PointerTo(port).NumMethod() != 0 {
			t.Fatal("method exposed", port)
		}
		for f := range port.Fields() {
			if f.IsExported() || f.Anonymous {
				t.Fatal("window access", port, f.Name)
			}
		}
	}
}
