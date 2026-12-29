package connections

import (
	"context"
	"fmt"
	"iter"
	"maps"
	"slices"

	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// ServerRequest names an SSH server and the programs to use there.
type ServerRequest struct {
	Host    string `json:"host"`
	User    string `json:"user,omitempty"`
	Port    string `json:"port,omitempty"`
	Git     string `json:"git,omitempty"`
	Python  string `json:"python,omitempty"`
	Adapter string `json:"adapter,omitempty"`
}

// connecting is a command that tests an SSH server.
type connecting struct {
	h          Host
	config     gitread.SSHConfig
	window     windowIdentity
	fromWindow bool
	generation uint64
	binding    *gitread.Binding
	before     ProgramSummary
	answer     feature.Answer
}

// windowIdentity is the SSH window as a test has found it.
type windowIdentity struct {
	session uint64
	form    Form
}

func prepareConnect(h Host, args ServerRequest) (feature.Intent[Host], error) {
	if reason := unavailable(h, connectCommand); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	c := h.Connections()
	cfg, _, err := connectionform.Address{Host: args.Host, User: args.User, Port: args.Port, Git: args.Git, Python: args.Python, Adapter: args.Adapter}.Resolve()
	if err != nil {
		return nil, err
	}
	executor := c.State.Executor(h.Settings().Git())
	executor.SSH = cfg
	binding, err := h.Bind(executor)
	if err != nil {
		return nil, err
	}
	v := &connecting{h: h, config: cfg, fromWindow: c.State.Open(), generation: c.ssh.Seq + 1, binding: binding, before: describeServer(h)}
	v.window = v.identity()
	return v, nil
}

func (v *connecting) identity() windowIdentity {
	if !v.fromWindow {
		return windowIdentity{}
	}
	s := v.h.Connections().State
	return windowIdentity{s.session, s.form}
}

func (v *connecting) owner() (feature.Answer, *cmdexec.Slot) {
	return v.answer, &v.h.Connections().ssh
}

func (v *connecting) valid() bool     { return v.identity() == v.window }
func (v *connecting) changed() string { return "执行配置或草稿已变化" }

func (v *connecting) Start(h Host) (feature.Start, error) {
	target := v.before
	target.Endpoint = v.config.ID()
	return feature.Start{Target: programTarget(target), Guard: fence(v.generation), Binding: v.binding, Release: func() {
		h.Connections().ended(v)
		v.binding, v.config = nil, gitread.SSHConfig{}
	}}, nil
}

func (v *connecting) TaskGuard(generation uint64) cmdkernel.Guard {
	if v.h.Closing() || !v.valid() || generation != v.generation || v.h.Connections().ssh.Seq != generation {
		return feature.Gone()
	}
	return fence(generation)
}

func (v *connecting) Apply(h Host, e *cmdexec.Execution) error {
	c := h.Connections()
	v.answer = h.CommandWork().Answer(e)
	if h.Closing() || !v.valid() {
		return fmt.Errorf("执行配置或草稿已变化，请重新查询")
	}
	if c.ssh.Busy || c.ssh.Seq+1 != v.generation {
		return fmt.Errorf("探测任务已变化，请重新查询")
	}
	c.State = c.State.connecting(v.config, v.fromWindow)
	c.began(v)
	cfg := v.config
	h.CommandWork().Worker(e, &c.ssh)(feature.Work{Name: "probe-ssh", Binding: v.binding, Do: func(ctx context.Context) (func(feature.Answer), error) {
		info, err := gitread.ProbeSSH(ctx, cfg)
		if err != nil {
			return nil, err
		}
		return func(answer feature.Answer) {
			if err := v.publish(answer, info); err != nil {
				fail(answer, err)
			}
		}, nil
	}})
	return nil
}

func (v *connecting) publish(answer feature.Answer, info gitread.Capabilities) error {
	h, c := v.h, v.h.Connections()
	if h.Closing() || !v.valid() || c.ssh.Seq != v.generation {
		answer.Cancel("superseded", v.changed())
		return nil
	}
	settings := currentSettings(h)
	next := c.State.connected(info)
	before, after := c.State.serverSummary(settings), next.serverSummary(settings)
	if err := answer.Commit([]cmdkernel.Effect{{Kind: "ssh.probed", Before: programTarget(before), After: programTarget(after)}}, func() {
		c.State = next
	}); err != nil {
		return err
	}
	answer.Report(info)
	return nil
}

const guideURL = buildinfo.RepositoryURL + "/blob/main/README.md#open-a-repository-over-ssh"

// guide is a command that opens the page on how to set up SSH.
type guide struct{ session uint64 }

type GuideRequest struct{}

func windowClosed(h Host, _ feature.Question) string {
	if !h.Connections().State.Open() {
		return "请先打开 SSH 仓库窗口"
	}
	return ""
}

func prepareGuide(h Host, _ GuideRequest) (feature.Intent[Host], error) {
	if reason := windowClosed(h, feature.Question{}); reason != "" {
		return nil, fmt.Errorf("%s", h.Text(reason))
	}
	return guide{h.Connections().State.session}, nil
}

func (v guide) target() cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: "ssh", Visible: true, Session: v.session})}}
}

func (v guide) Start(Host) (feature.Start, error) { return feature.Start{Target: v.target()}, nil }

func (v guide) Apply(h Host, e *cmdexec.Execution) error {
	s := h.Connections().State
	if h.Closing() || !s.Open() || s.session != v.session || !e.Kernel.CheckContext() {
		return fmt.Errorf("%s", h.Text("SSH 窗口已变化"))
	}
	const effect = "ssh.help.opened"
	if err := e.Kernel.RequireEffects(effect); err != nil {
		return err
	}
	open := h.Browser()
	if open == nil {
		return fmt.Errorf("%s", h.Text("无法打开浏览器"))
	}
	if err := open(guideURL); err != nil {
		return fmt.Errorf("%s: %w", h.Text("无法打开浏览器"), err)
	}
	return h.CommandWork().Answer(e).Commit([]cmdkernel.Effect{{Kind: effect, After: v.target()}}, func() {})
}

// Plain is the part of a configuration that identifies a server and the programs
// to use there.
func Plain(cfg gitread.SSHConfig) gitread.SSHConfig {
	return connectionform.ServerOf(cfg).Config()
}

// prepareServer saves a server that has opened a repository, so that the windows
// offer it again. It returns the effect and what installs it, or no effect when
// nothing changes.
func prepareServer(h Host, cfg gitread.SSHConfig) ([]cmdkernel.Effect, func(), error) {
	settings, id := h.Settings(), cfg.ID()
	old := settings.Servers()
	servers := maps.Clone(old)
	if servers == nil {
		servers = map[string]gitread.SSHConfig{}
	}
	servers[id] = cfg
	before, after := describeSaved(old, id), describeSaved(servers, id)
	if before == after {
		return nil, nil, nil
	}
	install, err := settings.SaveServers(servers)
	if err != nil {
		return nil, nil, err
	}
	target := func(v ServerSummary) cmdkernel.Target {
		return cmdkernel.Target{Facts: cmdkernel.Facts{ServerFact.Of(&v)}}
	}
	return []cmdkernel.Effect{{Kind: "ssh.connection.saved", Before: target(before), After: target(after)}}, install, nil
}

// Known lists remembered servers in a fixed order.
func Known(servers map[string]gitread.SSHConfig) []gitread.SSHConfig {
	list := []gitread.SSHConfig{}
	for _, id := range repocatalog.SortedIDs(servers) {
		list = append(list, servers[id])
	}
	return list
}

// Remember persists settings first. Only an actual change goes through the
// original host publication. Save and publication failures remain distinct.
func Remember(h Host, cfg gitread.SSHConfig, commit func([]cmdkernel.Effect, func()) error) *feature.Rejection {
	effects, install, err := prepareServer(h, cfg)
	if err != nil {
		return &feature.Rejection{Code: "settings_save_failed", Message: fmt.Sprintf("保存 SSH 连接失败：%v", err)}
	}
	if len(effects) == 0 {
		return nil
	}
	if err := commit(effects, install); err != nil {
		return &feature.Rejection{Code: "publication_failed", Message: err.Error()}
	}
	return nil
}

// OpeningReceipt selects only the page named by the original installation.
// A later worktree in the same Git repository cannot stand in for it.
type OpeningReceipt struct{ repository, location, page string }

func OpenedPage(effect cmdkernel.Effect, repository, location string) (OpeningReceipt, bool) {
	fact := feature.LifecycleFact.In(effect.After)
	if fact == nil || fact.Repository != repository || fact.Location != location || !slices.Contains([]string{"repository.installed", "repository.activated", "repository.worktree.applied"}, effect.Kind) {
		return OpeningReceipt{}, false
	}
	return OpeningReceipt{repository, location, fact.PageID}, true
}
func (v OpeningReceipt) Matches(repo *gitread.Repo) bool {
	return repo != nil && repo.Identity() == v.repository && repo.Location() == v.location
}
func (v OpeningReceipt) Page(id string) bool { return id == v.page }

// OpenedTargets yields the first exact page of each matching session,
// in workspace order. An earlier tab with the same common Git directory
// cannot stand in for a different worktree. The host binds each receipt
// to its actual lifetime, retaining the last one when sessions coincide.
func OpenedTargets[S, P any](target OpeningReceipt, sessions iter.Seq2[int, S], repo func(S) *gitread.Repo, pages func(S) iter.Seq2[int, P], id func(P) string) iter.Seq2[S, P] {
	return func(yield func(S, P) bool) {
		for _, owner := range sessions {
			if !target.Matches(repo(owner)) {
				continue
			}
			for _, page := range pages(owner) {
				if target.Page(id(page)) {
					if !yield(owner, page) {
						return
					}
					break
				}
			}
		}
	}
}
