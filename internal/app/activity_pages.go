package app

// Cross-feature coordination. Join the active repository, recent visits and running tasks for
// the activity panel.

import (
	"fmt"
	"strings"
	"time"
	"xggit/internal/feature/discussion"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/activity"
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
			v.Owner, v.Context = ref.page.id, strings.TrimPrefix(v.Context+" · "+a.taskPageTitle(ref), " · ")
		}
		out = append(out, v)
	}
	for _, s := range a.sessions.All() {
		if s.repo == nil || s.unavailable.Present() {
			continue
		}
		for _, p := range s.pages.All() {
			enrichment := p.enrich.state
			if label, action, mode := p.backgroundStatus(s, time.Now(), a.prefs.Language); label != "" && enrichment.Current(p.historyIndex) && !p.historyFilter().reading {
				request := a.backgroundRequest(s, p, mode)
				out = append(out, activity.Task{Identity: cmdkernel.Key([]any{p.id, enrichment.Progress().Generation, mode}), Icon: "refresh", Name: "history-enrich", Owner: p.id, Title: label, Context: repoName(s) + " · " + p.title + " " + enrichment.Progress().Failure, Generation: enrichment.Progress().Generation, Cancel: activityRequest(&request), Action: action})
			}
		}
	}
	return out
}

// taskPageTitle is the page of a task, with the file that is being read.
func (a *App) taskPageTitle(ref commandJobRef) string {
	p, title := ref.page, ref.page.title
	if p.kind == pagekind.Working {
		title = a.tr(discussion.ScopeLabel(p.Scope))
	}
	if ref.name == "file" && ref.owner != nil {
		path := p.currentPath
		if request := a.fileRequestState(ref.owner, p); request != nil && request.Status == "accepted" {
			path = request.Path
		}
		if path != "" && !strings.Contains(title, path) {
			title += " · " + path
		}
	}
	return title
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
