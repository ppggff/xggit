package app

// Cross-feature coordination. Join the active repository, recent visits and running tasks for
// the activity panel.

import (
	"fmt"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/activity"
	"xggit/internal/feature/discussion"
	"xggit/internal/pagekind"
)

// activityHost serves the panel of running tasks and recent places. An
// observation passes the tasks that it has already looked up.
type activityHost struct {
	featureHost
	refs []commandJobRef
}

func (a *App) activityHost() activityHost { return activityHost{featureHost{a}, a.commandJobRefs()} }

func (h activityHost) Activity() *activity.Engine { return &h.a.activity }
func (h activityHost) Animated() bool             { return !h.a.prefs.ActivityMotionDisabled }
func (h activityHost) Updating() (offered, busy bool) {
	return h.a.updates.Offers(), h.a.updates.Task().Busy
}

func (h activityHost) Front() string {
	s := h.a.current()
	if s == nil {
		return ""
	}
	return fmt.Sprintf("%p:%d:%s", s, s.commandEpoch, h.a.repositoryCommandKey(s))
}

func (h activityHost) Raise(e *cmdexec.Execution) error {
	return h.a.coordinatePanelClose(e, "commands")
}

func (h activityHost) Recents() []activity.Recent {
	out := []activity.Recent{}
	for _, r := range h.a.activityRecents() {
		out = append(out, r.Recent)
	}
	return out
}

func (h activityHost) Tasks() []activity.Task {
	a, out := h.a, []activity.Task{}
	for _, ref := range h.refs {
		if !ref.job.Busy {
			continue
		}
		v := activity.Task{Identity: a.jobIdentity(ref), Name: ref.name, Generation: ref.job.Seq, Cancel: activityRequest(a.taskCancelRequest(ref))}
		if ref.owner != nil {
			v.Owner, v.Context = ref.owner.repo.Identity(), repoName(ref.owner)
		}
		if ref.page != nil {
			p := ref.page
			title := p.Title()
			if p.Kind() == pagekind.Working {
				title = a.tr(discussion.ScopeLabel(p.Scope()))
			}
			v = v.OnPage(p.ID(), title, func() activity.FileTask {
				if ref.owner == nil {
					return activity.FileTask{}
				}
				file := activity.FileTask{Current: p.CurrentPath()}
				if req := a.fileRequestState(ref.owner, p); req != nil {
					file.Status, file.Requested = req.Status, req.Path
				}
				return file
			})
		}
		out = append(out, v)
	}
	for _, s := range a.sessions.All() {
		if s.repo == nil || s.unavailable.Present() {
			continue
		}
		for _, p := range s.pages.All() {
			enrichment := p.enrich.state
			label, action, mode := p.backgroundStatus(s, time.Now(), a.prefs.Language)
			if activity.ShowEnrichment(label, func() bool { return enrichment.Current(p.historyIndex) }, func() bool { return p.historyFilter().Reading }) {
				request := a.backgroundRequest(s, p, mode)
				progress := enrichment.Progress()
				out = append(out, activity.Enrichment(p.ID(), progress.Generation, mode, repoName(s), p.Title(), progress.Failure, label, action, activityRequest(&request)))
			}
		}
	}
	return out
}

func activityRequest(v *UICommandRequest) *activity.Request {
	if v == nil {
		return nil
	}
	return &activity.Request{Version: v.Version, ID: v.ID, Arguments: v.Arguments, Source: v.Source}
}

func (a *App) setActivityWindow(open bool, session uint64) {
	a.activity.State = a.activity.State.WithOpen(open, session)
}
