package connections

import (
	"context"
	"fmt"
	"strconv"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// Kinds of shared profiles.
const (
	Connection = "connection"
	Execution  = "execution"
)

// ConnectionRequest changes the fields it names of a connection profile, or
// describes a new one.
type ConnectionRequest struct {
	Target string  `json:"target,omitempty"`
	Name   *string `json:"name,omitempty"`
	Host   *string `json:"host,omitempty"`
	User   *string `json:"user,omitempty"`
	Port   *string `json:"port,omitempty"`
	Token  string  `json:"projectionToken,omitempty"`
}

// ExecutionRequest does the same for an execution profile. Connection names the
// server to verify it on.
type ExecutionRequest struct {
	Target     string  `json:"target,omitempty"`
	Name       *string `json:"name,omitempty"`
	Kind       string  `json:"kind,omitempty"`
	Git        *string `json:"git,omitempty"`
	Python     *string `json:"python,omitempty"`
	Adapter    *string `json:"adapter,omitempty"`
	Connection string  `json:"connection,omitempty"`
	Token      string  `json:"projectionToken,omitempty"`
}

type RemoveRequest struct {
	Target string `json:"target"`
	Token  string `json:"projectionToken,omitempty"`
}

func set(target, value *string) {
	if value != nil {
		*target = *value
	}
}

func (r ConnectionRequest) profile(c repocatalog.Catalog) (repocatalog.ConnectionProfile, error) {
	var p repocatalog.ConnectionProfile
	if connectionform.Target(r.Target) != connectionform.NewProfile {
		var ok bool
		if p, ok = c.Connections[r.Target]; !ok {
			return p, fmt.Errorf("连接配置不存在")
		}
	}
	set(&p.Name, r.Name)
	set(&p.Host, r.Host)
	set(&p.User, r.User)
	if r.Port != nil {
		p.Port = 0
		if *r.Port != "" {
			n, err := strconv.Atoi(*r.Port)
			if err != nil {
				return p, fmt.Errorf("SSH 端口无效")
			}
			p.Port = n
		}
	}
	return p, gitread.SSHConfig{Host: p.Host, User: p.User, Port: p.Port}.Validate()
}

func (r ExecutionRequest) profile(c repocatalog.Catalog) (repocatalog.ExecutionProfile, error) {
	p := repocatalog.ExecutionProfile{Backend: repocatalog.LocalGit, Adapter: "local"}
	if connectionform.Target(r.Target) != connectionform.NewProfile {
		var ok bool
		if p, ok = c.Executions[r.Target]; !ok {
			return p, fmt.Errorf("执行配置不存在")
		}
	}
	set(&p.Name, r.Name)
	if r.Kind != "" {
		p.Backend = repocatalog.Kind(r.Kind)
	}
	set(&p.Git, r.Git)
	set(&p.Python, r.Python)
	if p.Backend == repocatalog.LocalGit {
		if r.Adapter != nil && *r.Adapter != "" && *r.Adapter != "local" {
			return p, fmt.Errorf("本地执行配置不接受 SSH 策略")
		}
		p.Adapter, p.Python = "local", ""
		var err error
		p.Git, err = gitread.NormalizeExecutable(p.Git)
		return p, err
	}
	if p.Backend != repocatalog.SSHGit {
		return p, fmt.Errorf("不支持的执行后端")
	}
	set(&p.Adapter, r.Adapter)
	if p.Adapter == "" || p.Adapter == "local" {
		p.Adapter = "ssh-helper"
	}
	if p.Adapter == "ssh-native" {
		p.Python = ""
	}
	if p.Python == "" && p.Adapter == "ssh-helper" {
		p.Python = "python3"
	}
	return p, gitread.SSHConfig{Host: "validation-host", Git: p.Git, Python: p.Python, Adapter: p.Adapter}.Validate()
}

// profiling is a command that verifies a shared profile, saves it or removes it.
type profiling struct {
	h        Host
	store    *repocatalog.Store
	kind     string
	target   string // as the window names it
	saves    bool
	removes  bool
	editing  Editing
	identity profileIdentity

	before, next      repocatalog.Catalog
	steps             []step
	completed         int
	first, generation uint64 // of the slot: for the command, and for the step that runs
	fact              ProfileSummary
	answer            feature.Answer
}

// step is one program that has to work before the profile is saved.
type step struct {
	connection string
	binding    *gitread.Binding
}

// profileIdentity is the catalog that a command changes, and the draft if it
// comes from the window. The query, the order, the list and the drafts of other
// profiles may change while it runs.
type profileIdentity struct {
	revision uint64
	window   string
}

// open begins a change of the catalog as it is now.
func open(h Host, kind, target, token string) (*profiling, error) {
	catalog := h.Catalog()
	if reason := catalog.Unavailable(); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if token != "" && token != catalog.Token() {
		return nil, fmt.Errorf("仓库管理状态已变化，请重新查询")
	}
	target = connectionform.Target(target)
	v := &profiling{h: h, store: catalog.Store(), kind: kind, target: target, before: catalog.Store().Snapshot(), first: catalog.Slot().Seq + 1, editing: catalog.Editing(kind, target)}
	v.next = v.before.Clone()
	return v, nil
}

// ready ends the preparation. The profile is known by its ID from here on.
func (v *profiling) ready(fact ProfileSummary) (feature.Intent[Host], error) {
	if len(v.steps) > 0 && !v.h.Windowed() {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	prior := describeProfile(v.before, v.kind, fact.ID)
	fact.Exists, fact.AppliedKey, fact.Total = prior.Exists, prior.AppliedKey, len(v.steps)
	v.fact, v.identity = fact, v.current()
	return v, nil
}

func prepareProbeConnection(h Host, args ConnectionRequest) (feature.Intent[Host], error) {
	v, err := open(h, Connection, args.Target, args.Token)
	if err != nil {
		return nil, err
	}
	p, err := args.profile(v.before)
	if err != nil {
		return nil, err
	}
	p.ID = connectionform.Target(p.ID)
	v.steps = []step{serverStep(p)}
	return v.ready(ProfileSummary{Kind: Connection, ID: p.ID, Endpoint: p.Endpoint(), Key: cmdkernel.Key(p)})
}

func prepareConfigureConnection(h Host, args ConnectionRequest) (feature.Intent[Host], error) {
	v, err := open(h, Connection, args.Target, args.Token)
	if err != nil {
		return nil, err
	}
	p, err := args.profile(v.before)
	if err != nil {
		return nil, err
	}
	if p.ID == "" {
		p.ID = repocatalog.NewProfileID(Connection)
	}
	if err := v.next.PutConnection(p); err != nil {
		return nil, err
	}
	if old, ok := v.before.Connections[p.ID]; !ok || old.Endpoint() != p.Endpoint() {
		v.steps = []step{serverStep(p)}
	}
	v.saves = true
	return v.ready(describeProfile(v.next, Connection, p.ID))
}

func serverStep(p repocatalog.ConnectionProfile) step {
	return step{p.ID, gitread.NewBinding(gitread.Executor{SSH: gitread.SSHConfig{Host: p.Host, User: p.User, Port: p.Port, Adapter: "ssh-native"}})}
}

func prepareConfigureExecution(h Host, args ExecutionRequest) (feature.Intent[Host], error) {
	v, err := open(h, Execution, args.Target, args.Token)
	if err != nil {
		return nil, err
	}
	p, err := args.profile(v.before)
	if err != nil {
		return nil, err
	}
	if p.ID == "" {
		p.ID = repocatalog.NewProfileID(Execution)
	}
	if err := v.next.PutExecution(p); err != nil {
		return nil, err
	}
	targets, err := v.before.ExecutionProbeTargets(p, args.Connection)
	if err != nil {
		return nil, err
	}
	for _, t := range targets {
		executor := gitread.Executor{Executable: t.Git}
		if t.Host != "" {
			executor = gitread.Executor{SSH: gitread.SSHConfig{Host: t.Host, User: t.User, Port: t.Port, Git: t.Git, Python: t.Python, Adapter: t.Adapter}}
		}
		v.steps = append(v.steps, step{t.ConnectionID, gitread.NewBinding(executor)})
	}
	v.saves = true
	return v.ready(describeProfile(v.next, Execution, p.ID))
}

func prepareRemoveConnection(h Host, args RemoveRequest) (feature.Intent[Host], error) {
	return removal(h, Connection, args, (*repocatalog.Catalog).RemoveConnection)
}

func prepareRemoveExecution(h Host, args RemoveRequest) (feature.Intent[Host], error) {
	return removal(h, Execution, args, (*repocatalog.Catalog).RemoveExecution)
}

func removal(h Host, kind string, args RemoveRequest, remove func(*repocatalog.Catalog, string) error) (feature.Intent[Host], error) {
	v, err := open(h, kind, args.Target, args.Token)
	if err != nil {
		return nil, err
	}
	if err := remove(&v.next, args.Target); err != nil {
		return nil, err
	}
	v.saves, v.removes = true, true
	return v.ready(describeProfile(v.next, kind, args.Target))
}

func (v *profiling) current() profileIdentity {
	var id profileIdentity
	catalog := v.h.Catalog()
	if store := catalog.Store(); store != nil {
		id.revision = store.Snapshot().Revision
	}
	if v.editing.Open {
		id.window = catalog.Editing(v.kind, v.target).Key
	}
	return id
}

func (v *profiling) owner() (feature.Answer, *cmdexec.Slot) { return v.answer, v.h.Catalog().Slot() }

func (v *profiling) valid() bool {
	store := v.h.Catalog().Store()
	return !v.h.Closing() && store != nil && store == v.store && v.current() == v.identity
}

func (v *profiling) changed() string { return "共享配置或草稿已变化" }

func (v *profiling) fence() cmdkernel.Guard {
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "shared-profile", Generation: v.first}}}
}

func (v *profiling) Start(h Host) (feature.Start, error) {
	var binding *gitread.Binding
	if len(v.steps) > 0 {
		binding = v.steps[0].binding
	}
	return feature.Start{Target: profileTarget(v.before, v.fact), Guard: v.fence(), Binding: binding, Release: func() {
		h.Connections().ended(v)
		v.store, v.steps = nil, nil
		v.before, v.next = repocatalog.Catalog{}, repocatalog.Catalog{}
	}}, nil
}

func (v *profiling) TaskGuard(generation uint64) cmdkernel.Guard {
	if !v.valid() || generation != v.generation || v.h.Catalog().Slot().Seq != generation {
		return feature.Gone()
	}
	live := v.fence()
	live.Requests = append(live.Requests, cmdkernel.RequestFence{Lane: "shared-profile-job", Generation: generation})
	return live
}

func profileSaved(kind string, remove bool) string {
	if remove {
		return kind + ".removed"
	}
	return kind + ".configured"
}

// Both kinds of profile share the same editing window. Saving its draft
// or removing the selected item can change the window in the same commit.
func profileWrite(kind string, remove bool) feature.EffectPlan {
	return feature.Publishes(profileSaved(kind, remove), "catalog.panel.changed")
}

func (v *profiling) Apply(h Host, e *cmdexec.Execution) error {
	if v.saves {
		if err := profileWrite(v.kind, v.removes).BeforeWrite(e); err != nil {
			return err
		}
	}
	v.answer = h.CommandWork().Answer(e)
	if !v.valid() {
		return fmt.Errorf("共享配置或草稿已变化，请重新查询")
	}
	if len(v.steps) > 0 {
		c := h.Connections()
		c.State = c.State.checked(nil)
		h.Catalog().Verifying(v.editing.Open)
		c.began(v)
	}
	err := v.advance(v.answer, h.CommandWork().Worker(e, h.Catalog().Slot()))
	if err != nil {
		fail(v.answer, err)
	}
	return err
}

// advance verifies what is left, one program at a time, and then saves.
func (v *profiling) advance(answer feature.Answer, work func(feature.Work)) error {
	if !v.valid() {
		answer.Cancel("superseded", v.changed())
		return nil
	}
	if v.completed == len(v.steps) {
		return v.save(answer)
	}
	next := v.steps[v.completed]
	v.generation = v.h.Catalog().Slot().Seq + 1
	executor := next.binding.Executor()
	work(feature.Work{Name: "profile-verify", Binding: next.binding, Do: func(ctx context.Context) (func(feature.Answer), error) {
		version, err := probe(ctx, executor)
		if err != nil {
			return nil, err
		}
		return func(answer feature.Answer) {
			err := v.verified(answer, next.connection, executor, version)
			if err == nil && answer.Live() {
				err = v.advance(answer, work)
			}
			if err != nil {
				fail(answer, err)
			}
		}, nil
	}})
	return nil
}

func probe(ctx context.Context, executor gitread.Executor) (version string, err error) {
	if executor.SSH.Host != "" {
		info, err := gitread.ProbeSSH(ctx, executor.SSH)
		return info.GitVersion, err
	}
	info, err := gitread.ProbeExecutable(ctx, executor.Executable)
	return info.Version, err
}

func (v *profiling) verified(answer feature.Answer, connection string, executor gitread.Executor, version string) error {
	if !v.valid() {
		answer.Cancel("superseded", v.changed())
		return nil
	}
	after := v.fact
	after.Version, after.ConnectionID, after.Endpoint, after.Completed = version, connection, "", v.completed+1
	if executor.SSH.Host != "" {
		after.Endpoint = executor.SSH.ID()
	}
	return answer.Commit([]cmdkernel.Effect{{Kind: v.kind + ".probed", Before: cmdkernel.Target{Facts: cmdkernel.Facts{profileFact(v.fact)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{profileFact(after)}}}}, func() {
		v.completed, v.fact = after.Completed, after
		c := v.h.Connections()
		c.State = c.State.checked(&Check{Kind: v.kind, Target: after.ID, Version: version})
	})
}

func (v *profiling) save(answer feature.Answer) error {
	if !v.saves {
		return nil
	}
	catalog, c := v.h.Catalog(), v.h.Connections()
	if err := v.store.Update(v.before.Revision, nil, func(c *repocatalog.Catalog) error { *c = v.next.Clone(); return nil }); err != nil {
		return &failure{code: "catalog_save_failed", cause: err}
	}
	// The catalog is now the one this command has saved.
	v.identity = v.current()
	now := v.store.Snapshot()
	before, after := describeProfile(v.before, v.kind, v.fact.ID), v.fact
	after.Exists, after.AppliedKey = true, after.Key
	settled := Settlement{Kind: v.kind, Target: v.target, Saved: after.ID}
	if v.removes {
		after = describeProfile(v.next, v.kind, v.target)
		settled.Saved = ""
	}
	effects := []cmdkernel.Effect{}
	if feature.DescribeCatalog(v.before) != feature.DescribeCatalog(now) {
		effects = append(effects, cmdkernel.Effect{Kind: profileSaved(v.kind, v.removes), Before: profileTarget(v.before, before), After: profileTarget(now, after)})
	}
	// A command that did not come from the draft leaves it alone.
	settled.Owned = v.editing.Shown || v.removes
	window, settle := catalog.Settle(settled)
	effects = append(effects, window...)
	if len(effects) == 0 {
		return nil
	}
	return answer.Commit(effects, func() {
		settle()
		if check := c.State.check; v.removes && check != nil && check.Kind == v.kind && check.Target == v.target {
			c.State = c.State.checked(nil)
		}
	})
}

func profileFact(v ProfileSummary) cmdkernel.FactValue { return ProfileFact.Of(&v) }

func catalogTarget(c repocatalog.Catalog, more ...cmdkernel.FactValue) cmdkernel.Target {
	v := feature.DescribeCatalog(c)
	return cmdkernel.Target{Facts: append(cmdkernel.Facts{feature.CatalogFact.Of(&v)}, more...)}
}

func profileTarget(c repocatalog.Catalog, v ProfileSummary) cmdkernel.Target {
	return catalogTarget(c, profileFact(v))
}
