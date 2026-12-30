package app

// Cross-feature coordination. Keep presentation and telemetry out of command
// targets. Only a form that operates on a report needs that report's version.

import (
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature/activity"
	"xggit/internal/feature/palette"
)

type commandSubject uint8

const (
	noSubject commandSubject = iota
	noticeSubject
	historySubject
	noticeTextSubject
	exportSubject
	reportSubject
	outputSubject
	operationSubject
	sequenceSubject
)

func (s commandSubject) fixed(palette.State) commandSubject { return s }

func (a *App) subjectVersion(p palette.State, state *UIStateSnapshot, output string) string {
	subject := commandFormFor(p.ID()).subject
	if subject == nil {
		return ""
	}
	switch subject(p) {
	case noSubject:
		return ""
	case noticeSubject:
		return state.Notifications.ActiveID
	case historySubject:
		return state.Notifications.HistoryToken
	case noticeTextSubject:
		id := p.Value("target")
		for i := range a.notices.Count() {
			if a.notices.At(i).ID == id {
				return state.Notifications.HistoryToken
			}
		}
		return state.Notifications.ActiveID
	case exportSubject:
		if p.Value("projectionToken") == "" {
			return state.ExportNotice
		}
		return cmdkernel.Key([2]string{state.ExportNotice, state.Notifications.ActiveID})
	case reportSubject:
		s := a.automation.server
		return fmt.Sprintf("report:%p:%d", s, s.ReportRevision())
	case outputSubject:
		return output
	case operationSubject:
		return state.Operations.Token
	case sequenceSubject:
		for _, run := range state.CommandSequences.Runs {
			if run.RequestID == p.Value("target") {
				return run.Status
			}
		}
		return ""
	}
	panic("unknown command subject")
}

// Consume only detached observation buffers. Target groups are declared once
// alongside their public JSON fields, so a new display field is opt-in. The
// compact selection and query fingerprints travel separately.
func (v *UIStateSnapshot) commandTargets() UIStateSnapshot {
	return UIStateSnapshot{
		windowCommandWorkspace:   v.windowCommandWorkspace,
		windowCommandForms:       v.windowCommandForms,
		windowCommandEnvironment: v.windowCommandEnvironment,
		windowCommandTools:       v.windowCommandTools,
		Drafts:                   UIAppDrafts{windowCommandDrafts: v.Drafts.windowCommandDrafts},
		RepositoryBrowser:        v.RepositoryBrowser, Catalog: v.Catalog, Collaboration: v.Collaboration,
		Restart: v.Restart, Jobs: v.Jobs, Automation: v.Automation.CommandAccess(),
		UserShortcuts: v.UserShortcuts, CommitMessage: v.CommitMessage,
		Activity: activity.Summary{Open: v.Activity.Open, AnimationEnabled: v.Activity.AnimationEnabled,
			UpdateAvailable: v.Activity.UpdateAvailable, Recent: v.Activity.Recent},
		SettingsSession: v.SettingsSession, CommandLibrary: v.CommandLibrary, CommandDefinitions: v.CommandDefinitions,
		CommandSequences: UISequenceState{Live: v.CommandSequences.Live}, Commands: v.Commands,
	}
}

func (r *UIRepositoryState) commandTargets() UIRepositoryState {
	for i := range r.Pages {
		p := &r.Pages[i]
		*p = UIPageState{
			pageCommandContext: p.pageCommandContext,
			pageCommandView:    p.pageCommandView,
			pageCommandReading: p.pageCommandReading,
			pageCommandContent: p.pageCommandContent,
		}
	}
	return UIRepositoryState{
		repositoryCommandChoices: r.repositoryCommandChoices,
		repositoryCommandContext: r.repositoryCommandContext,
		Pages:                    r.Pages,
	}
}
