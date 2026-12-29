package app

import (
	"reflect"
	"testing"
	"xggit/internal/operation"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/updates"
	"xggit/internal/selfupdate"
	"xggit/internal/updatecheck"
	"xggit/internal/updatecontrol"
	"xggit/internal/updateexec"
)

// updatePart reaches a part that the engine keeps to itself. These tests run
// the whole application and still set up and check the controllers directly.
func updatePart[T any](a *App, name string) *T {
	v := reflect.ValueOf(&a.updates).Elem().FieldByName(name)
	if v.Type() != reflect.TypeFor[T]() {
		panic("unexpected update part: " + name)
	}
	return (*T)(v.Addr().UnsafePointer())
}

func updateControl(a *App) *updatecontrol.Controller {
	return updatePart[updatecontrol.Controller](a, "control")
}
func updateSchedule(a *App) *updatecheck.Schedule {
	return updatePart[updatecheck.Schedule](a, "checks")
}

func setUpdateManager(a *App, m *selfupdate.Manager) {
	a.updates.Start(m, *updatePart[*updates.Backend](a, "backend"))
}
func setUpdateBackend(a *App, b *updates.Backend) { a.updates.Start(a.updates.Manager(), b) }
func updateChecker(a *App) *updateCheckFixtureClient {
	return (*updatePart[*updates.Backend](a, "backend")).UpdateChecker().(*updateCheckFixtureClient)
}
func setRecoveryRevealer(a *App, revealer updateexec.Revealer) {
	setUpdateBackend(a, updates.NewBackend((*updatePart[*updates.Backend](a, "backend")).UpdateChecker(), revealer))
}

func openUpdates(a *App, open bool) {
	a.updates.State = a.updates.State.WithOpen(open, a.updates.State.Session())
}
func setUpdateTransaction(a *App, t selfupdate.Transaction) {
	a.updates.State = a.updates.State.WithTransaction(t)
}

func updateDisabled(a *App, id string) string { return a.updates.Unavailable(a.updatesHost(), id) }

// prepareUpdate admits a command without running it.
func prepareUpdate(a *App, id string, args formUpdateExample) (*preparedCommand, error) {
	d, _ := findCommand(id)
	return d.formalRoute.prepare(a, UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args)}, commandInput{Repository: args.Repository, Page: args.Page})
}

func startPrepared(t *testing.T, p *preparedCommand, id string) *cmdexec.Execution {
	t.Helper()
	e, err := p.start(cmdexec.Result{Version: UICommandSchema, RequestID: operation.Token(), CommandID: id, Status: "accepted"})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func taskGuardOf(e *cmdexec.Execution, generation uint64) cmdkernel.Guard {
	v, _ := cmdexec.IntentAs[feature.Reader](e)
	return v.TaskGuard(generation)
}
