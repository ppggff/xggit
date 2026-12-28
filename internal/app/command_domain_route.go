package app

// Registration. Bind feature commands to their scoped hosts and the existing cross-feature
// read, selection and undo coordinators.

import (
	"context"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// featureAlone reports a feature's command that leaves the pages and their undo
// alone: it needs no repository and does not read a page anew.
func featureAlone(e *cmdexec.Execution) bool {
	id := e.Result.CommandID
	d, ok := findCommand(id)
	return ok && !d.repository && workspaceOf(e) == nil && lifecycleOf(e) == nil && selectionOf(e) == nil
}

// readsInBackground reports a feature's command that says what its results
// still belong to, or whose commit the application locates under its own guards.
func readsInBackground(e *cmdexec.Execution) bool {
	if v := undoOf(e); v != nil {
		return v.reads
	}
	if v := collaborationOf(e); v != nil {
		return v.page != nil && v.change.CanRead()
	}
	// Copying a summary row can require its full message or identity.
	// The page's metadata slot and the copy generation guard publication.
	if v := clipboardOf(e); v != nil {
		return v.summary.SummaryOnly && v.owner != nil && v.page != nil
	}
	if locateOf(e) != nil || lifecycleOf(e) != nil || selectionOf(e) != nil {
		return true
	}
	_, ok := cmdexec.IntentAs[feature.Reader](e)
	return ok
}

// transientCommand reports a command its feature keeps out of the history.
func transientCommand(e *cmdexec.Execution) bool {
	v, ok := cmdexec.IntentAs[feature.Transient](e)
	return ok && v.Transient()
}

// registeredFeature binds one feature to this window host.
type registeredFeature struct {
	name     string
	states   []feature.StateContract
	rules    []featureRule
	commands []featureCommand
	parts    []feature.Part
	inverses []feature.Inverse
	policies []feature.UndoPolicy
}

type featureRule struct {
	id               feature.AvailabilityID
	unavailable      func(availabilityContext, commandDefinition) string
	windowless       bool
	allowUnavailable bool
	first            bool
}

type featureCommand struct {
	feature.Definition
	route commandRoute
}

func (c featureCommand) command() commandDefinition {
	undo := undoNone
	if c.Undo != "" {
		undo = commandUndo(c.Undo)
	}
	return commandDefinition{handler: featureHandler(c.ID), pageForm: c.PageForm, argumentLimit: c.ArgumentLimit, contract: contract(c.Availability, c.State, c.Result), admission: c.Admission, undo: undo, async: c.Async, UICommandSpec: UICommandSpec{ID: c.ID, Title: c.Title, Parameters: c.Parameters}, repository: c.Needs != feature.NeedsNothing, page: c.Needs == feature.NeedsPage, action: c.Action}
}

func featureHandler(id string) commandHandler { return commandHandler("feature:" + id) }

// bindFeature gives the feature's functions their host. The host is made for the
// repository and page that a command names, or for the ones in front.
func bindFeature[H feature.Host](f feature.Feature[H], host func(availabilityContext) H) registeredFeature {
	out := registeredFeature{name: f.Name, states: f.States, parts: f.Parts, inverses: f.Inverses, policies: f.Policies}
	for _, rule := range f.Rules {
		if rule.Unavailable == nil {
			panic("availability rule without a condition: " + string(rule.ID))
		}
		out.rules = append(out.rules, featureRule{rule.ID, func(a availabilityContext, d commandDefinition) string {
			return rule.Unavailable(host(a), feature.Question{Command: d.ID, Arguments: a.args.DomainRaw})
		}, rule.Windowless, rule.AllowUnavailable, rule.First})
	}
	for _, c := range f.Commands {
		d := c.Definition()
		if c.Query() {
			out.commands = append(out.commands, featureCommand{Definition: d, route: commandRoute{arguments: c.Arguments(), id: d.ID, result: d.Result, query: func(a *App, before UIStateSnapshot, args commandInput) (any, *cmdkernel.Error) {
				target, err := a.commandTarget(d.Needs != feature.NeedsNothing, args)
				if err != nil {
					return nil, &cmdkernel.Error{Code: "invalid_target", Message: err.Error()}
				}
				target.before = &before
				return c.Answer(host(target), args.DomainRaw)
			}}})
			continue
		}
		out.commands = append(out.commands, featureCommand{Definition: d, route: commandRoute{candidate: d.Candidate, checkTypes: d.CheckTypes, arguments: c.Arguments(), id: d.ID, result: d.Result, prepare: func(a *App, req UICommandRequest, args commandInput) (*preparedCommand, error) {
			if a.closing && !d.CheckTargetFirst {
				return nil, fmt.Errorf("应用正在关闭")
			}
			if d.Uncovered && a.workspaceModalOpen() {
				return nil, fmt.Errorf("请先关闭当前面板")
			}
			target, err := a.commandTarget(d.Needs != feature.NeedsNothing && !d.FrontOnly, args)
			if err != nil {
				return nil, err
			}
			target.source = req.Source
			h := host(target)
			v, err := c.Prepare(h, req.Arguments)
			if err != nil {
				return nil, err
			}
			if d.CheckTargetFirst && a.closing {
				return nil, fmt.Errorf("应用正在关闭")
			}
			invocation := commandInvocation{applicationControl: d.ApplicationControl || d.FrontOnly, dismissNavigator: d.KeepsPalette}
			if d.Needs != feature.NeedsNothing && !d.FrontOnly {
				invocation.owner = target.owner
			}
			switch {
			case v.Copy != nil:
				return prepareTypedCommand(d.ID, a, featureCopy(*v.Copy), (*App).newClipboardExecution, (*App).applyClipboard, invocation)
			case v.Export != nil:
				invocation.dismissNavigator = true
				h, saving, err := target.saving(*v.Export)
				if err != nil {
					return nil, err
				}
				return prepareFeatureIntent(d.ID, h, saving, invocation), nil
			case v.Locate != nil:
				return prepareTypedCommand(d.ID, a, target.locating(v.Locate), (*App).newHistoryLocationExecution, (*App).applyHistoryLocation, invocation)
			case v.Intent != nil:
				if named, ok := v.Intent.(feature.Described); ok {
					invocation.action = named.Action()
				}
				if _, ok := v.Intent.(feature.PageReader); ok {
					invocation.owner = target.owner
					return target.readingPage(prepareFeatureIntent(d.ID, h, v.Intent, invocation)), nil
				}
				return prepareFeatureIntent(d.ID, h, v.Intent, invocation), nil
			}
			return nil, fmt.Errorf("missing formal target: %s", req.ID)
		}}})
	}
	return out
}

// readingPage lets a feature's command read its page anew. The reads are guarded,
// recorded and ended as those of the application's own commands.
func (t availabilityContext) readingPage(prepared *preparedCommand) *preparedCommand {
	id, begin := prepared.id, prepared.begin
	s, p := t.owner, t.page
	v := &readLifecycleIntent{
		id: id, route: id, location: p.repo.Location(), owner: s, origin: p, startFocus: t.navigationFocus(),
		activate: t.current() == s && (t.args.Page == "" || s.current() == p),
	}
	prepared.begin = func(result cmdexec.Result) (*cmdexec.Execution, error) {
		e, err := begin(result)
		if err != nil {
			return nil, err
		}
		if change := transitionOf(e); change != nil {
			v.reading = &readingTransitionIntent{change: change, nextMode: change.Mode(), nextSide: change.Side()}
		}
		v.guard = e.Kernel.Guard
		v.originGuard = v.guard
		v.state = feature.LifecycleSummary{Operation: id, Phase: "requested", Location: v.location}
		e.Attach(v)
		released := e.Kernel.OnTerminal
		e.Kernel.OnTerminal = func() {
			if v.reading != nil {
				v.reading.clearPending(v.origin)
				v.reading = nil
			}
			v.owner, v.origin, v.binding = nil, nil, nil
			if released != nil {
				released()
			}
		}
		return e, nil
	}
	return prepared
}

func featureCopy(c feature.Copy) *clipboardIntent {
	c.Summary.Bytes, c.Summary.Key = len(c.Text), cmdkernel.Key(c.Text)
	return &clipboardIntent{text: c.Text, target: cmdkernel.Target{Facts: cmdkernel.Facts{feature.ClipboardFact.Of(&c.Summary)}}}
}

// locating shows a commit in the history of the page that a command names. Only
// when that page is in front may the one that shows the commit come to the front.
func (t availabilityContext) locating(v *feature.Locate) *historyLocationIntent {
	guard := t.historyOwnerGuard(t.owner, t.page)
	return &historyLocationIntent{activate: t.current() == t.owner && t.owner.current() == t.page, from: v, owner: t.owner, source: t.page, origin: t.page, history: t.page, originGuard: guard, historyGuard: guard, oid: v.Commit}
}

// A page command can share the application's existing coordination with
// other features. Its task owner must be bound before the execution becomes
// visible to cancellation, undo and receipt observers.
type coordinatedIntent interface {
	commandContext() commandInvocation
	bindExecution(*cmdexec.Execution)
}

func prepareFeatureIntent[H feature.Host](id string, h H, intent feature.Intent[H], invocation commandInvocation) *preparedCommand {
	work, coordinated := intent.(coordinatedIntent)
	if coordinated {
		invocation = work.commandContext()
	}
	action := &preparedAction{
		id: id,
		begin: func(result cmdexec.Result) (*cmdexec.Execution, error) {
			v, err := intent.Start(h)
			if err != nil {
				return nil, err
			}
			k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Target: v.Target, Guard: v.Guard, Binding: v.Binding})
			if err != nil {
				return nil, err
			}
			k.OnTerminal = v.Release
			var target any = intent
			if f, ok := intent.(interface{ executionIntent() any }); ok {
				target = f.executionIntent()
			}
			e := cmdexec.New(result, k, target)
			if coordinated {
				work.bindExecution(e)
			}
			return e, nil
		},
		run: func(_ *App, e *cmdexec.Execution) error { return intent.Apply(h, e) },
	}
	return &preparedCommand{invocation: invocation, preparedAction: action}
}

// commandTarget is what a feature's command acts on: the page or repository its
// arguments name, or the foreground. Only a command that needs one names it
// there; for others these arguments mean something of their own.
func (a *App) commandTarget(needs bool, args commandInput) (availabilityContext, error) {
	if !needs || args.Page == "" && args.Repository == "" {
		target := availabilityContext{App: a, owner: a.current(), args: args}
		if target.owner != nil {
			target.page = target.owner.current()
		}
		return target, nil
	}
	if args.Page == "" {
		owner, err := a.commandOwner(args.Repository)
		if err == nil && owner == nil {
			err = fmt.Errorf("目标仓库或页面已关闭，请重新选择")
		}
		if err != nil {
			return availabilityContext{}, err
		}
		return availabilityContext{App: a, owner: owner, page: owner.current(), args: args}, nil
	}
	owner, page, err := a.commandOwnerPageByID(args.address(), func(*page) bool { return true })
	return availabilityContext{App: a, owner: owner, page: page, args: args}, err
}

// linkedCommand joins a feature's decision to one of the shared page
// operations. Only this registry can bind the underlying typed owner. The
// execution exists before any command steering or asynchronous job starts.
type linkedCommand[H feature.Host, T any] struct {
	value      *T
	invocation commandInvocation
	start      func(*T) (feature.Start, error)
	apply      func(*cmdexec.Execution) error
	release    func(*cmdexec.Execution)
}

func (w *linkedCommand[H, T]) commandContext() commandInvocation { return w.invocation }
func (w *linkedCommand[H, T]) bindExecution(e *cmdexec.Execution) {
	e.Attach(w.value)
	if w.release != nil {
		done := e.Kernel.OnTerminal
		e.Kernel.OnTerminal = func() { w.release(e); done() }
	}
}
func (w *linkedCommand[H, T]) Start(H) (feature.Start, error) {
	v, err := w.start(w.value)
	if err != nil {
		return feature.Start{}, err
	}
	release := v.Release
	v.Release = func() {
		if release != nil {
			release()
		}
		*w = linkedCommand[H, T]{}
	}
	return v, nil
}
func (w *linkedCommand[H, T]) Apply(_ H, e *cmdexec.Execution) error { return w.apply(e) }
func coordinateDiscussion[H feature.Host](a *App, v *collaborationIntent) feature.Intent[H] {
	return &linkedCommand[H, collaborationIntent]{value: v, invocation: commandInvocation{owner: v.owner, applicationControl: true}, start: a.beginCollaboration, apply: a.applyCollaboration}
}
func coordinateAuxiliary[H feature.Host](a *App, v *auxiliaryIntent) feature.Intent[H] {
	return &linkedCommand[H, auxiliaryIntent]{value: v, invocation: commandInvocation{applicationControl: v.catalogClosure != nil || v.step != nil}, start: a.beginAuxiliary, apply: a.applyAuxiliary}
}
func coordinateClipboard[H feature.Host](a *App, v *clipboardIntent) feature.Intent[H] {
	return &linkedCommand[H, clipboardIntent]{value: v, invocation: commandInvocation{owner: v.owner}, start: a.beginClipboard, apply: a.applyClipboard}
}

func coordinateCancellation[H feature.Host](a *App, v *taskCancelIntent) feature.Intent[H] {
	return &linkedCommand[H, taskCancelIntent]{value: v, invocation: commandInvocation{owner: v.ref.owner}, start: a.beginTaskCancel, apply: a.applyTaskCancel}
}

func coordinateRead[H feature.Host](a *App, v *readLifecycleIntent) feature.Intent[H] {
	return &linkedCommand[H, readLifecycleIntent]{value: v, invocation: lifecycleInvocation(v), start: a.beginReadLifecycle, apply: a.applyReadLifecycle}
}
func coordinateSelection[H feature.Host](a *App, v *historySelectionIntent) feature.Intent[H] {
	invocation := commandInvocation{owner: v.owner}
	if len(v.chosen) == 2 {
		invocation.action = "compare-commits"
	}
	return &linkedCommand[H, historySelectionIntent]{value: v, invocation: invocation, start: a.beginHistorySelection, apply: func(e *cmdexec.Execution) error { return a.applyHistorySelection(e, v) }}
}
func coordinateLocation[H feature.Host](a *App, v *historyLocationIntent) feature.Intent[H] {
	return coordinateLocationAction[H](a, v, "")
}
func coordinateLocationAction[H feature.Host](a *App, v *historyLocationIntent, action string) feature.Intent[H] {
	return &linkedCommand[H, historyLocationIntent]{value: v, invocation: commandInvocation{owner: v.owner, action: action}, start: a.beginHistoryLocation, apply: a.applyHistoryLocation, release: v.release}
}

// A tree or sidebar command may resolve to another feature. Keep the
// destination's original typed intent on the single execution, so readers,
// cancellation and undo see precisely the same owner as a direct invocation.
type forwardedIntent[H, T feature.Host] struct {
	host       T
	target     feature.Intent[T]
	invocation commandInvocation
}

func forwardIntent[H, T feature.Host](h T, v feature.Intent[T], owner *session, action string) feature.Intent[H] {
	invocation := commandInvocation{owner: owner, action: action}
	return &forwardedIntent[H, T]{host: h, target: v, invocation: invocation}
}
func (v *forwardedIntent[H, T]) commandContext() commandInvocation { return v.invocation }
func (v *forwardedIntent[H, T]) executionIntent() any              { return v.target }
func (v *forwardedIntent[H, T]) bindExecution(e *cmdexec.Execution) {
	if work, ok := v.target.(coordinatedIntent); ok {
		work.bindExecution(e)
	}
}
func (v *forwardedIntent[H, T]) Start(H) (feature.Start, error) { return v.target.Start(v.host) }
func (v *forwardedIntent[H, T]) Apply(_ H, e *cmdexec.Execution) error {
	return v.target.Apply(v.host, e)
}

func linkSidebar[H feature.Host](a *App, v *sidebarInteractionIntent) feature.Intent[H] {
	return &linkedCommand[H, sidebarInteractionIntent]{value: v, invocation: commandInvocation{owner: v.owner, applicationControl: true}, start: a.beginSidebarInteraction, apply: a.applySidebarInteraction}
}

func coordinateUndo[H feature.Host](a *App, v *undoReplayIntent) feature.Intent[H] {
	return &linkedCommand[H, undoReplayIntent]{value: v, invocation: commandInvocation{owner: v.owner, applicationControl: true}, start: a.beginUndoReplay, apply: a.applyUndoReplay, release: v.release}
}

// Resolve inverse actions from the very same registrations as the commands.
func registerInverses(features []registeredFeature) inverseCatalog {
	var actions []inverseAction
	var policies []feature.UndoPolicy
	for _, f := range features {
		policies = append(policies, f.policies...)
		for _, item := range f.inverses {
			actions = append(actions, bindInverse(item))
		}
	}
	return makeInverseCatalog(actions, policies)
}

func coordinateWorkspace[H feature.Host](a *App, v *workspaceIntent) feature.Intent[H] {
	return &linkedCommand[H, workspaceIntent]{value: v, invocation: commandInvocation{owner: v.owner}, start: a.beginWorkspace, apply: a.applyWorkspace}
}

func checkpointParts(features []registeredFeature) []feature.Part {
	var out []feature.Part
	for _, f := range features {
		out = append(out, f.parts...)
	}
	return out
}
