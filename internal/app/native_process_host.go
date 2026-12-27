package app

// Native mount. Connect restart and update handoff to native quit and relaunch callbacks.

import (
	"context"
	"path/filepath"
	"time"

	"xggit/internal/appexec"
	"xggit/internal/feature/restart"

	"github.com/egoist/mygo"
)

type nativeRestartRuntime struct{}

func (nativeRestartRuntime) OnQuit(fn func()) func() { return mygo.App.OnQuit(fn) }
func (nativeRestartRuntime) RequestQuit()            { mygo.App.Quit() }
func (nativeRestartRuntime) RequestUpdateRelaunch(token, stateDir string) {
	mygo.App.Relaunch(appexec.UpdateRelaunchArgs(token, stateDir)...)
}
func awaitRestartStartup() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := appexec.WaitForRestartParent(ctx)
	return err
}
func (a *App) initRestart() {
	service, err := appexec.NewNative(filepath.Dir(prefPath()))
	if err != nil {
		a.restarts.Refuse(err.Error())
		return
	}
	a.restarts.Allow(restart.NewAuthority(service, nativeRestartRuntime{}))
}
