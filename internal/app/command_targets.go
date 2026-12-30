package app

// Cross-feature coordination. Keep presentation and telemetry out of command
// targets. Only a form that operates on a report needs that report's version.

import (
	"fmt"
	"slices"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
	"xggit/internal/feature/activity"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/sequence"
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
	jobsSubject
)

func (s commandSubject) fixed(commandInput) commandSubject { return s }

func (a *App) subjectVersion(subject commandSubject, value func(string) string, state *UIStateSnapshot, output string) string {
	switch subject {
	case noSubject:
		return ""
	case noticeSubject:
		return state.Notifications.ActiveID
	case historySubject:
		return state.Notifications.HistoryToken
	case noticeTextSubject:
		id := value("target")
		for i := range a.notices.Count() {
			if a.notices.At(i).ID == id {
				return state.Notifications.HistoryToken
			}
		}
		return state.Notifications.ActiveID
	case exportSubject:
		if value("projectionToken") == "" {
			return state.ExportNotice
		}
		return cmdkernel.Key([2]string{state.ExportNotice, state.Notifications.ActiveID})
	case reportSubject:
		if state.Automation.ReportVersion.Listener == 0 {
			return ""
		}
		return reportKey(state.Automation.ReportVersion)
	case outputSubject:
		return output
	case operationSubject:
		return state.Operations.Token
	case jobsSubject:
		return cmdkernel.Key(state.Jobs)
	case sequenceSubject:
		for _, run := range state.CommandSequences.Runs {
			if run.RequestID == value("target") {
				return run.Status
			}
		}
		return ""
	}
	panic("unknown command subject")
}

type operationTargets struct {
	version, disabled string
	report            reportTarget
	pages             []addressedPage
}

// Extra pages are dependencies of the current form, never of the command
// chooser. Only detached state and local instance identity enter this key.
type addressedPage struct {
	Repository, ID, Lifetime string
	Page                     *UIPageState
	Collections              pageCollections
}

func (t operationTargets) boundPage(id string) *addressedPage {
	for i := range t.pages {
		if t.pages[i].ID == id {
			return &t.pages[i]
		}
	}
	return nil
}

func (a *App) operationTargets(p palette.State, state *UIStateSnapshot, output string, choices commandObservation) operationTargets {
	var targets operationTargets
	// Both the displayed form and a prepared leaf supply the selectors used
	// by admission. Resolving one selector set avoids copying the panel state.
	user := sequence.UserCommand(p.ID())
	observe := func(id string, value func(string) string) {
		rule := commandFormFor(id)
		input := commandInput{Repository: value("repository"), Page: value("page"), Panel: value("panel"), Kind: value("kind"), Scope: value("scope")}
		_, disabled, _ := choices.Find(id)
		var version string
		if rule.subject != nil {
			subject := rule.subject(input)
			// All report leaves operate on the same admitted snapshot.
			if subject != reportSubject || !targets.report.bound {
				version = a.subjectVersion(subject, value, state, output)
			}
			if subject == reportSubject {
				targets.report = bindReport(state.Automation.ReportVersion)
			}
		}
		if !user {
			targets.version, targets.disabled = version, disabled
		} else if disabled != "" || version != "" {
			targets.version = cmdkernel.Key([4]string{targets.version, id, version, disabled})
		}
		if input.Page == "" && input.Repository == "" {
			return
		}
		if rule.page != nil && !input.NeedsPage(false, rule.page) {
			return
		}
		s, page, err := a.commandOwnerPage(input.Address(), func(p *page) bool { return p != nil })
		if err != nil || s == a.current() && page == s.current() {
			return
		}
		if targets.boundPage(page.ID()) != nil {
			return
		}
		targets.pages = append(targets.pages, addressedPage{
			Repository: s.repo.Identity(), ID: page.ID(),
			Lifetime: fmt.Sprintf("%p:%d:%p:%d", s, s.commandEpoch, page, page.commandInstance),
		})
	}
	if !user {
		observe(p.ID(), p.Value)
		return targets
	}
	a.commandBook.Operands(p.ID(), func(op commandschema.Operand) {
		observe(op.Command, func(name string) string { return op.Value(name, p.Value) })
	})
	return targets
}

// Scope only the detached panel projection after the public observation has
// been fingerprinted. The collections use the original flattened tab order.
// Leave the foreground for the chooser. Editing or executing the displayed
// form additionally needs the pages named by its resolved arguments.
func (t operationTargets) scope(observed *uiStateObservation) string {
	state := &observed.State
	collections := observed.Collections
	observed.Collections = nil
	offset := 0
	for i := range state.Repositories {
		repo := &state.Repositories[i]
		pages := repo.Pages
		repo.Pages = nil
		for j := range pages {
			p := &pages[j]
			if repo.Active && p.Active {
				repo.Pages = pages[j : j+1]
				observed.Collections = collections[offset : offset+1]
			} else if target := t.boundPage(p.ID); target != nil {
				target.Page, target.Collections = p, collections[offset]
			}
			offset++
		}
	}
	foreground := func(owner string) bool {
		return owner == "" || owner == state.ActiveRepository || owner == state.ActivePage
	}
	var bound string
	if len(t.pages) != 0 {
		// Borrow jobs from the detached snapshot until the key is complete.
		// Compacting the foreground first would overwrite the borrowed entries.
		jobs := make([]*UIJobState, 0, len(state.Jobs))
		for i := range state.Jobs {
			id := state.Jobs[i].Owner
			if foreground(id) {
				continue
			}
			for _, target := range t.pages {
				if id == target.ID || id == target.Repository {
					jobs = append(jobs, &state.Jobs[i])
					break
				}
			}
		}
		bound = cmdkernel.Key(struct {
			Pages []addressedPage
			Jobs  []*UIJobState
		}{t.pages, jobs})
	}
	state.Jobs = slices.DeleteFunc(state.Jobs, func(job UIJobState) bool {
		return !foreground(job.Owner)
	})
	return bound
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
