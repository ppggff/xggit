package app

// Cross-feature coordination. Keep the report of a crash in the state directory and tell
// the user about it at the next start.

import (
	"fmt"
	"path/filepath"
	"time"

	"xggit/internal/buildinfo"
	"xggit/internal/crashlog"
)

// crashReports is what the start of this run found about earlier ones.
type crashReports struct {
	log   *crashlog.Log
	found []string
	err   error
}

func openCrashReports(settings string) crashReports {
	if settings == "" {
		return crashReports{}
	}
	var r crashReports
	build := fmt.Sprintf("xggit %s (%s, %s)", buildinfo.Version, buildinfo.Build, buildinfo.Channel)
	r.log, r.found, r.err = crashlog.Open(filepath.Join(filepath.Dir(settings), "crash"), build, time.Now())
	return r
}

// announceCrashReports adds to the notification history, so the history of the
// workspace has to be installed already.
func (a *App) announceCrashReports(r crashReports) {
	if r.err != nil {
		a.feedback("application", a.tr("无法准备崩溃记录：")+r.err.Error())
	}
	if n := len(r.found); n > 0 {
		a.feedback("application", a.tr("上次运行意外退出，崩溃记录保存在：")+r.found[n-1])
	}
}
