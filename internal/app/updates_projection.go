package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/selfupdate"
	"xggit/internal/updatecheck"
	"xggit/internal/updatesview"
)

type updatesFrame struct {
	model    updatesview.Snapshot
	run      string
	session  uint64
	requests map[updatesview.ActionKind]UICommandRequest
	keys     map[updatesview.ActionKind]string
}

func (a *App) updatesScene() string {
	return fmt.Sprintf("%s:update-panel:%d", a.commandRun(), a.updates.panelSession)
}
func (a *App) updatesProjection(c *ui.Context) updatesFrame {
	f := updatesFrame{run: a.commandRun(), session: a.updates.panelSession, requests: map[updatesview.ActionKind]UICommandRequest{}, keys: map[updatesview.ActionKind]string{}}
	u := &a.updates
	state := a.updateUIState()
	t := func(key string) string { return localize(c.Locale(), key) }
	v := updatesview.Values{Scene: a.updatesScene(), Token: state.Token, Open: u.open, Busy: u.job.Busy, Version: "xggit " + buildinfo.Version, BuildLabel: buildinfo.Label(a.tr)}
	lines := []updatesview.Line{}
	add := func(section updatesview.Section, text string, danger, muted, bold bool) {
		if text != "" {
			lines = append(lines, updatesview.Line{Section: section, Text: text, Danger: danger, Muted: muted, Bold: bold, Small: section == updatesview.Recovery})
		}
	}
	button := func(kind updatesview.ActionKind, id, label string, args cmdexec.Args, primary bool) updatesview.Button {
		request := UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: "button"}
		key := v.Scene + ":" + id + ":" + cmdkernel.Key(request.Arguments)
		f.requests[kind], f.keys[kind] = request, key
		definition, _ := findCommand(id)
		return updatesview.Button{Kind: kind, Key: key, Label: t(label), Reason: a.commandDisabled(definition), Primary: primary}
	}
	if u.unavailable != "" {
		add(updatesview.Status, t(u.unavailable), true, false, false)
	} else if !state.Configured {
		add(updatesview.Status, t("此构建尚未配置更新源"), false, true, false)
	} else {
		v.Feed = buildinfo.Feed
	}
	ready := state.Phase == "installed" || state.SwapOnExit || u.transaction.CanConfirm(buildinfo.Version)
	if state.Pending && !ready && !u.job.Busy {
		add(updatesview.Status, t("上次更新尚未完成，请先退出应用并运行恢复工具"), true, false, false)
	}
	runningUpdate := u.transaction.MatchesRunning(buildinfo.Version, buildinfo.Build)
	if ready {
		label := "更新已安装，重启后使用"
		if state.SwapOnExit {
			label = "更新已准备，退出后安装"
		}
		if runningUpdate {
			label = "正在确认新版本可用"
			if state.HealthError != "" {
				label = "新版本尚未通过健康确认"
			}
		}
		add(updatesview.Status, t(label)+" · "+updatecheck.DisplayVersion(state.Version, state.Build), false, false, true)
	} else if state.Phase == "healthy" && runningUpdate {
		add(updatesview.Status, t("新版本已启动，会话已恢复"), false, true, false)
	}
	offer, offered := u.checkControl.Available()
	if offered && !ready {
		label := "可用版本"
		if offer.Build != "" {
			label = "本地更新已就绪"
		}
		add(updatesview.Status, t(label)+" · "+updatecheck.DisplayVersion(state.Candidate, state.CandidateBuild), false, false, true)
		v.NotesRevision = u.checkControl.OfferVersion()
		v.Notes = offer.Notes
		if len(v.Notes) > 64<<10 {
			v.Notes = strings.ToValidUTF8(v.Notes[:64<<10], "�")
			v.NotesNotice = t("更新说明过长，已截断")
		}
	} else if state.AvailableVersion != "" && !ready {
		add(updatesview.Status, fmt.Sprintf(t("上次发现可用版本 %s，请检查更新"), state.AvailableVersion), false, false, true)
	} else if u.checkControl.Checked() && state.LatestCheckOutcome == updatecheck.UpToDate && !state.Pending && !ready && !u.job.Busy && u.job.Err == "" {
		add(updatesview.Status, t("当前已是最新版本"), false, false, false)
	}
	if state.LatestCheckOutcome == updatecheck.Failed && !state.Pending && !ready && !u.job.Busy && u.job.Err == "" {
		add(updatesview.Status, t("上次检查失败，请点击“检查更新”重试"), false, false, true)
	}
	if u.job.Busy {
		label := "取消"
		v.ProgressText = t("正在检查更新…")
		if u.installing {
			label = "取消下载"
			v.ProgressText = t("正在备份与下载更新…")
			progressLabel := "已下载 %.1f / %.1f MiB"
			if state.CandidateBuild != "" {
				label = "取消"
				v.ProgressText = t("正在备份与读取本地更新…")
				progressLabel = "已读取 %.1f / %.1f MiB"
			}
			if state.Total > 0 {
				v.ProgressText = fmt.Sprintf(t(progressLabel), float64(state.Downloaded)/(1<<20), float64(state.Total)/(1<<20))
			}
			if state.Total > 0 && state.Downloaded >= state.Total {
				v.ProgressText = t("正在校验并安装，请稍候…")
			}
			if state.CancelRequested {
				v.ProgressText = t("已请求取消，请等待更新事务结算")
			}
			v.ShowProgress = true
			v.Progress = -1
			if state.Total > 0 {
				v.Progress = min(1, float64(state.Downloaded)/float64(state.Total))
			}
		}
		v.Cancel = button(updatesview.Cancel, "updates.cancel", label, cmdexec.Args{TaskToken: state.CancelToken, ProjectionToken: state.Token}, false)
	}
	if state.LocalRejected {
		add(updatesview.Errors, t("已跳过无法验证的本地更新。请移走或替换 local-updates 中的清单和安装包后重试。"), true, false, false)
	}
	add(updatesview.Errors, state.Error, true, false, false)
	if u.actionErrorSession == u.panelSession && u.actionError != state.Error {
		add(updatesview.Errors, u.actionError, true, false, false)
	}
	add(updatesview.Errors, state.HealthError, true, false, false)
	add(updatesview.Errors, state.RecoveryError, true, false, false)
	// Keep the original recovery visibility; availability/target validation belongs
	// to the formal recovery handler, not to an inferred UI predicate.
	if selfupdate.RecoveryAvailable(u.transaction) {
		previous := state.From
		if state.FromBuild != "" {
			previous += " (" + state.FromBuild + ")"
		}
		add(updatesview.Recovery, t("已保留上一版本及升级前会话")+" · "+previous, false, true, false)
		v.Reveal = button(updatesview.Reveal, "updates.recovery.reveal", "打开恢复工具位置", cmdexec.Args{ProjectionToken: state.Token}, false)
	}
	v.Check = button(updatesview.Check, "updates.check", "检查更新", cmdexec.Args{ProjectionToken: state.Token}, false)
	if ready && !runningUpdate {
		v.Primary = button(updatesview.Restart, "app.restart", "重启并使用新版本", cmdexec.Args{ProjectionToken: a.restartProjectionToken()}, true)
	} else if offered && !ready {
		label := "下载并安装"
		if offer.Build != "" {
			label = "安装本地更新"
		}
		v.Primary = button(updatesview.Install, "updates.install", label, cmdexec.Args{ProjectionToken: state.Token}, true)
	}
	v.PrimaryDecorated = widgetDecorated(c, "primary", a)
	v.PrimaryBackground, v.PrimaryHover, v.PrimaryPressed, v.PrimaryText = paletteWidget(c, "primary.background", a), paletteWidget(c, "primary.hover", a), paletteWidget(c, "primary.pressed", a), paletteWidget(c, "primary.text", a)
	labels := map[string]string{}
	for _, key := range []string{"版本与更新", "更新说明", "关闭", "需要回退时，先退出应用，再运行恢复工具；当前会话会另行保留。"} {
		labels[key] = t(key)
	}
	f.model = updatesview.New(v, lines, labels)
	return f
}
