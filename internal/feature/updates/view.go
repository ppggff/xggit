package updates

import (
	"encoding/json"
	"fmt"
	"strings"
	"xggit/internal/updatesui"

	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/selfupdate"
	"xggit/internal/updatecheck"
	"xggit/internal/updatesview"
)

const notesLimit = 64 << 10

// Frame is what the application adds to draw the window.
type Frame struct {
	Text func(string) string
	// Disabled is why the control of a command cannot be used, or "".
	Disabled func(command string) string
	// Restart is the command that starts the new version, with the token it is
	// offered for.
	Restart Action
	// Style gives the colors of the main control.
	Style updatesview.Values
}

// Action is the command behind a control.
type Action struct {
	Command   string
	Arguments json.RawMessage
}

// Panel is the window as one frame offers it. A control works only while the
// window and the state are still the ones it was drawn for.
type Panel struct {
	Model   updatesview.Snapshot
	actions map[updatesview.ActionKind]Action
	keys    map[updatesview.ActionKind]string
}

func (u *Engine) scene(run string) string {
	return fmt.Sprintf("%s:update-panel:%d", run, u.State.session)
}

// Resolve returns the command of a control that was used in this frame.
func (p Panel) Resolve(h Host, kind updatesview.ActionKind, scene, token, key string) (Action, error) {
	u, v := h.Updates(), p.Model.Values()
	if h.Closing() || !u.State.open || u.scene(h.Run()) != v.Scene || scene != v.Scene {
		return Action{}, fmt.Errorf("原更新面板已变化")
	}
	if kind == updatesview.Close {
		return Action{"panel.close", cmdexec.EncodeArgs(controlInput{Panel: "updates"})}, nil
	}
	action, ok := p.actions[kind]
	if !ok || key != p.keys[kind] || token != v.Token || u.Token(h.Run()) != v.Token {
		return Action{}, fmt.Errorf("原更新动作已失效")
	}
	return action, nil
}

// panel collects what one frame shows.
type panel struct {
	Panel
	values updatesview.Values
	lines  []updatesview.Line
	frame  Frame
}

func (p *panel) add(line updatesview.Line) {
	if line.Text != "" {
		line.Small = line.Section == updatesview.Recovery
		p.lines = append(p.lines, line)
	}
}

func (p *panel) problem(text string) {
	p.add(updatesview.Line{Section: updatesview.Errors, Text: text, Danger: true})
}

func (p *panel) button(kind updatesview.ActionKind, label string, action Action) updatesview.Button {
	key := p.values.Scene + ":" + action.Command + ":" + cmdkernel.Key(action.Arguments)
	p.actions[kind], p.keys[kind] = action, key
	return updatesview.Button{Kind: kind, Key: key, Label: p.frame.Text(label), Reason: p.frame.Disabled(action.Command)}
}

// Panel describes the window and the commands of its controls.
func (u *Engine) Panel(h Host, f Frame) Panel {
	state, t := u.Summary(h), f.Text
	p := &panel{Panel: Panel{actions: map[updatesview.ActionKind]Action{}, keys: map[updatesview.ActionKind]string{}}, values: f.Style, frame: f}
	v := &p.values
	v.Scene, v.Token, v.Open, v.Busy = u.scene(h.Run()), state.Token, u.State.open, u.task.Busy
	v.Version, v.BuildLabel = "xggit "+buildinfo.Version, buildinfo.Label(h.Text)
	shown := Action{Arguments: cmdexec.EncodeArgs(controlInput{ProjectionToken: state.Token})}
	command := func(id string) Action { return Action{id, shown.Arguments} }

	switch {
	case u.State.unavailable != "":
		p.add(updatesview.Line{Section: updatesview.Status, Text: u.State.unavailableText(t), Danger: true})
		if tool := u.State.other.Recovery; tool != "" {
			p.add(updatesview.Line{Section: updatesview.Recovery, Text: t("恢复工具") + " · " + tool, Muted: true})
			p.add(updatesview.Line{Section: updatesview.Recovery, Text: t("恢复工具会把工作区和设置还原到那次更新之前，当前会话会另行保留。"), Muted: true})
		}
	case !state.Configured:
		p.add(updatesview.Line{Section: updatesview.Status, Text: t("此构建尚未配置更新源"), Muted: true})
	default:
		v.Feed = buildinfo.Feed
	}
	ready := state.Phase == "installed" || state.SwapOnExit || u.State.transaction.CanConfirm(buildinfo.Version)
	running := u.State.transaction.MatchesRunning(buildinfo.Version, buildinfo.Build)
	u.describeVersion(p, state, ready, running)
	if u.task.Busy {
		u.describeTask(p, state)
		label := "取消"
		if u.State.installing && state.CandidateBuild == "" {
			label = "取消下载"
		}
		v.Cancel = p.button(updatesview.Cancel, label, Action{CancelCommand, cmdexec.EncodeArgs(controlInput{TaskToken: state.CancelToken, ProjectionToken: state.Token})})
	}
	if state.LocalRejected {
		p.problem(t("已跳过无法验证的本地更新。请移走或替换 local-updates 中的清单和安装包后重试。"))
	}
	p.problem(state.Error)
	if u.State.actionSession == u.State.session && u.State.actionError != state.Error {
		p.problem(u.State.actionError)
	}
	p.problem(state.HealthError)
	p.problem(state.RecoveryError)
	// The tool is offered whenever one was kept. Whether it can be shown now is
	// for its command to decide.
	if selfupdate.RecoveryAvailable(u.State.transaction) {
		previous := state.From
		if state.FromBuild != "" {
			previous += " (" + state.FromBuild + ")"
		}
		p.add(updatesview.Line{Section: updatesview.Recovery, Text: t("已保留上一版本及升级前会话") + " · " + previous, Muted: true})
		v.Reveal = p.button(updatesview.Reveal, "打开恢复工具位置", command(RevealCommand))
	}
	v.Check = p.button(updatesview.Check, "检查更新", command(CheckCommand))
	offer, offered := u.control.Available()
	if ready && !running {
		v.Primary = p.button(updatesview.Restart, "重启并使用新版本", f.Restart)
		v.Primary.Primary = true
	} else if offered && !ready {
		label := "下载并安装"
		if offer.Build != "" {
			label = "安装本地更新"
		}
		v.Primary = p.button(updatesview.Install, label, command(InstallCommand))
		v.Primary.Primary = true
	}
	labels := map[string]string{}
	for _, key := range []string{"版本与更新", "更新说明", "关闭", "需要回退时，先退出应用，再运行恢复工具；当前会话会另行保留。"} {
		labels[key] = t(key)
	}
	p.Model = updatesview.New(p.values, p.lines, labels)
	return p.Panel
}

// describeVersion says which version is running, ready or can be installed.
func (u *Engine) describeVersion(p *panel, state Summary, ready, running bool) {
	t := p.frame.Text
	status := func(text string) updatesview.Line { return updatesview.Line{Section: updatesview.Status, Text: text} }
	bold := func(text string) {
		line := status(text)
		line.Bold = true
		p.add(line)
	}
	if state.Pending && !ready && !u.task.Busy {
		line := status(t("上次更新尚未完成，请先退出应用并运行恢复工具"))
		line.Danger = true
		p.add(line)
	}
	if ready {
		label := "更新已安装，重启后使用"
		switch {
		case running && state.HealthError != "":
			label = "新版本尚未通过健康确认"
		case running:
			label = "正在确认新版本可用"
		case state.SwapOnExit:
			label = "更新已准备，退出后安装"
		}
		bold(t(label) + " · " + updatecheck.DisplayVersion(state.Version, state.Build))
		return
	}
	if state.Phase == "healthy" && running {
		line := status(t("新版本已启动，会话已恢复"))
		line.Muted = true
		p.add(line)
	}
	idle := !state.Pending && !u.task.Busy && u.task.Err == ""
	if offer, offered := u.control.Available(); offered {
		label := "可用版本"
		if offer.Build != "" {
			label = "本地更新已就绪"
		}
		bold(t(label) + " · " + updatecheck.DisplayVersion(state.Candidate, state.CandidateBuild))
		p.values.NotesRevision, p.values.Notes = u.control.OfferVersion(), offer.Notes
		if len(offer.Notes) > notesLimit {
			p.values.Notes = strings.ToValidUTF8(offer.Notes[:notesLimit], "�")
			p.values.NotesNotice = t("更新说明过长，已截断")
		}
	} else if state.AvailableVersion != "" {
		bold(fmt.Sprintf(t("上次发现可用版本 %s，请检查更新"), state.AvailableVersion))
	} else if idle && u.control.Checked() && state.LatestCheckOutcome == updatecheck.UpToDate {
		p.add(status(t("当前已是最新版本")))
	}
	if idle && state.LatestCheckOutcome == updatecheck.Failed {
		bold(t("上次检查失败，请点击“检查更新”重试"))
	}
}

// describeTask says how far the running check or installation is.
func (u *Engine) describeTask(p *panel, state Summary) {
	v, t := &p.values, p.frame.Text
	if !u.State.installing {
		v.ProgressText = t("正在检查更新…")
		return
	}
	text, progress := "正在备份与下载更新…", "已下载 %.1f / %.1f MiB"
	if state.CandidateBuild != "" {
		text, progress = "正在备份与读取本地更新…", "已读取 %.1f / %.1f MiB"
	}
	v.ShowProgress, v.Progress, v.ProgressText = true, -1, t(text)
	if state.Total > 0 {
		v.Progress = min(1, float64(state.Downloaded)/float64(state.Total))
		v.ProgressText = fmt.Sprintf(t(progress), float64(state.Downloaded)/(1<<20), float64(state.Total)/(1<<20))
		if state.Downloaded >= state.Total {
			v.ProgressText = t("正在校验并安装，请稍候…")
		}
	}
	if state.CancelRequested {
		v.ProgressText = t("已请求取消，请等待更新事务结算")
	}
}

// controlInput carries only the choices this view can submit.
type controlInput struct {
	cmdexec.Empty
	TaskToken       string `json:"taskToken,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
	Panel           string `json:"panel,omitempty"`
}

func (p Panel) ResolveAction(h Host, action updatesui.Action) (Action, error) {
	if action.Source != "button" && (action.Source != "internal" || action.Kind != updatesview.Close) {
		return Action{}, fmt.Errorf("未知更新事件来源")
	}
	return p.Resolve(h, action.Kind, action.Scene, action.Token, action.Key)
}

func (s State) AfterAction(session uint64, result cmdexec.Result) State {
	if result.Error != nil {
		return s.WithActionError(session, result.Error.Message)
	}
	return s.WithActionError(session, "")
}
func (s State) ActionError() error {
	if s.actionError != "" {
		return fmt.Errorf("%s", s.actionError)
	}
	return nil
}
