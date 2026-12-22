package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"

	"github.com/egoist/mygo"
	"xggit/internal/buildinfo"
	"xggit/internal/collaboration"
	"xggit/internal/selfupdate"
	"xggit/internal/updatecheck"
	"xggit/internal/updateexec"
)

type updateState struct {
	localRejected          bool
	checks                 updatecheck.Schedule
	currentRecovery        *updateRecoveryIntent
	revealJob              job
	backend                *updateBackend
	currentCheck           *updateCheckIntent
	currentInstall         *updateInstallIntent
	installationProgress   *updateDownloadProgress
	offerVersion           uint64
	open                   bool
	panelSession           uint64
	actionErrorSession     uint64
	actionError            string
	job                    job
	manager                *selfupdate.Manager
	unavailable            string
	candidate              *updateOffer
	stagedHere             string // transaction handed to MyGo by this process
	transaction            selfupdate.Transaction
	installing             bool
	checked, healthChecked bool
	health                 *updateHealthLifetime
	healthGeneration       uint64
	healthError            string
	downloaded, total      atomic.Int64
}

func (u *updateState) swapArmed() bool {
	return u.transaction.AwaitingSwap() && u.stagedHere != "" && u.stagedHere == u.transaction.ID
}

func (a *App) initUpdates() {
	if runtime.GOOS != "darwin" {
		a.updates.unavailable = "当前平台尚未验收原地更新"
		return
	}
	target, err := selfupdate.Target()
	if err != nil {
		a.updates.unavailable = "原地更新需要 macOS 应用包"
		return
	}
	m, err := selfupdate.Open(target, filepath.Dir(prefPath()), buildinfo.Identifier, buildinfo.Version, "darwin-"+runtime.GOARCH)
	if err != nil {
		a.updates.unavailable = "更新存储暂不可用"
		return
	}
	a.updates.manager = m
	native := updateexec.NewNative(m.Metadata().Target, m.Metadata().StateDir)
	a.updates.backend = &updateBackend{checker: native, revealer: native}
	t, err := m.Load()
	if err != nil {
		a.updates.unavailable = "更新恢复记录无法读取"
		return
	}
	a.updates.transaction = t
	a.updates.checks.Load(m.Metadata().StateDir)
}
func (a *App) updateCommandDisabled(id string) string {
	u := &a.updates
	if id == "updates.cancel" {
		if !u.job.busy || u.job.cancel == nil {
			return a.tr("当前没有可取消的更新任务")
		}
		if a.updateCancellationPending() {
			return a.tr("已请求取消，请等待更新事务结算")
		}
		if u.job.command == nil || u.job.command.execution == nil {
			return a.tr("缺少原更新执行及任务合同")
		}

		done, total := a.updateProgressValues()
		if u.installing && total > 0 && done >= total {
			return a.tr("正在校验并安装，请稍候…")
		}
		if _, err := a.prepareUpdateCancelTarget(); err != nil {
			return a.tr(err.Error())
		}
		return ""
	}
	if u.unavailable != "" {
		return a.tr(u.unavailable)
	}
	if u.manager == nil {
		return a.tr("更新存储暂不可用")
	}
	if id == "updates.recovery.reveal" {
		if u.revealJob.busy {
			return a.tr("请等待恢复工具定位结束")
		}
		if !selfupdate.RecoveryAvailable(u.transaction) {
			return a.tr("当前没有保留的恢复工具")
		}
		return ""
	}
	if u.job.busy {
		return a.tr("请等待更新任务结束")
	}
	if u.swapArmed() {
		return a.tr("更新已准备，退出后安装")
	}
	if selfupdate.Pending(u.transaction.Phase) || u.transaction.CanConfirm(buildinfo.Version) {
		if u.transaction.Phase == "installed" {
			return a.tr("请先重启并确认已安装的版本")
		}
		return a.tr("上次更新尚未完成，请先退出应用并运行恢复工具")
	}
	if buildinfo.Feed == "" || buildinfo.PublicKey == "" {
		return a.tr("此构建尚未配置更新源")
	}
	if id == "updates.install" && u.candidate == nil {
		return a.tr("请先检查可用更新")
	}
	if id == "updates.install" && (a.resume == nil || a.resume.blocked || a.resume.store == nil) {
		return a.tr("会话状态存储不可用，当前窗口已保留")
	}
	return ""
}
func (a *App) captureUpdateStateFiles() ([]selfupdate.StateFile, error) {
	workspace, err := a.workspaceSnapshot()
	if err != nil {
		return nil, err
	}
	pref := a.prefs
	pref.OpenSessions = nil
	pref.ActiveRepo = ""
	settings, err := json.MarshalIndent(pref, "", "  ")
	if err != nil {
		return nil, err
	}
	files := []selfupdate.StateFile{{Path: "settings.json", Data: settings, Exists: true}, {Path: "workspace/session.json", Data: workspace, Exists: true}}
	path := filepath.Join(workspacePath(), "window.json")
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	exists := err == nil
	if a.win != nil {
		bounds := a.win.Bounds()
		current := mygo.WindowState{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: bounds.Height, Maximized: a.win.IsMaximized(), FullScreen: a.win.IsFullScreen()}
		if (current.Maximized || current.FullScreen) && exists {
			var saved map[string]mygo.WindowState
			if json.Unmarshal(data, &saved) == nil {
				if v, ok := saved["main"]; ok {
					v.Maximized = current.Maximized
					v.FullScreen = current.FullScreen
					current = v
				}
			}
		}
		data, err = json.Marshal(map[string]mygo.WindowState{"main": current})
		if err != nil {
			return nil, err
		}
		exists = true
	}
	files = append(files, selfupdate.StateFile{Path: "workspace/window.json", Data: data, Exists: exists})
	// Preserve the exact catalog bytes, including a version this build cannot
	// interpret. Installing an update must not replace them with an empty model.
	data, err = os.ReadFile(filepath.Join(filepath.Dir(prefPath()), "catalog.json"))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	files = append(files, selfupdate.StateFile{Path: "catalog.json", Data: data, Exists: err == nil})
	collaborationBackup := selfupdate.StateFile{Path: collaboration.StorageFile}
	if store := a.collaboration.store; store != nil {
		collaborationBackup.WriteBackup = store.CaptureBackup()
		collaborationBackup.Exists = collaborationBackup.WriteBackup != nil
	} else if _, err := os.Stat(filepath.Join(filepath.Dir(prefPath()), collaboration.StorageFile)); !os.IsNotExist(err) {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("协作存储不可用，无法备份更新前的 Todo、评论和草稿")
	}
	files = append(files, collaborationBackup)
	return files, nil
}
