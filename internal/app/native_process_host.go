package app

import (
	"context"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"xggit/internal/appexec"
)

type nativeRestartHost struct{}

func (nativeRestartHost) OnQuit(fn func()) func() { return mygo.App.OnQuit(fn) }
func (nativeRestartHost) RequestQuit()            { mygo.App.Quit() }
func (nativeRestartHost) RequestUpdateRelaunch(token, stateDir string) {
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
		a.restarts.unavailable = err.Error()
		return
	}
	a.restarts.authority = &restartAuthority{service: service, host: nativeRestartHost{}}
}
