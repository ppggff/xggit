package history

import (
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

// Publication describes facts of this one read. The caller retains all
// command/task objects, performs the guarded commit and moves the undo stack.
type Publication struct {
	Command, Order      string
	More, Failed, Scope bool
	Count               int
}

func (v Publication) Configures() bool {
	return !v.Failed && !v.More && (v.Command == "history.order" || v.Command == "history.condition.remove" && !v.Scope)
}
func (v Publication) Effects(owner cmdkernel.Owner, before feature.LifecycleSummary, current *Window, next Window, configuration *feature.ConfigurationSummary) (feature.LifecycleSummary, []cmdkernel.Effect) {
	after := before
	status := "ready"
	if v.Failed {
		status = "failed"
	}
	before.Operation, after.Operation = v.Command, v.Command
	after.Phase, after.Revision, after.Path = "body-"+status, "", ""
	body := feature.BodySummary{Kind: "history", Status: status, Count: v.Count}
	fact := cmdkernel.Effect{Kind: "page.body." + status, Before: cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&before)}}, After: cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&after), feature.BodyFact.Of(&body)}}}
	if !v.Failed {
		HistoryWindowFact.Set(&fact.Before, current)
		HistoryWindowFact.Set(&fact.After, &next)
	}
	effects := []cmdkernel.Effect{fact}
	if v.Configures() {
		old := *configuration
		ordered := old
		ordered.Order = v.Order
		configured := before
		configured.Phase = "configured"
		effects = append(effects, cmdkernel.Effect{Kind: "reading.configuration.applied",
			Before: cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&before), feature.ConfigurationFact.Of(&old)}},
			After:  cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&configured), feature.ConfigurationFact.Of(&ordered)}}})
	}

	return after, effects
}

func ValidResult(err error, index *gitread.HistoryIndex, repo *gitread.Repo, q gitread.Query) bool {
	return err != nil || index.Matches(repo, q)
}
func ForUndo(kind string) bool { return kind == "filter" || kind == "scope" }
func ChangedFilter(before, requested Filter, q gitread.Query) (Filter, bool) {
	applied := InstalledFilter(q, requested)
	return applied, !SameFilter(before, applied)
}

type SnapshotStep uint8

const (
	InvalidSnapshot SnapshotStep = iota
	RetryExternal
	InstallExternal
	RestorePage
)

func SnapshotResult(err error, index *gitread.HistoryIndex, repo *gitread.Repo, q gitread.Query, external bool) SnapshotStep {
	if !ValidResult(err, index, repo, q) {
		return InvalidSnapshot
	}
	if !external {
		return RestorePage
	}
	if err != nil {
		return RetryExternal
	}
	return InstallExternal
}

// FilterChange is a successful, reversible edit. A read that failed
// or never requested history recording cannot create an undo entry.
type FilterChange struct {
	Kind          string
	Before, After Filter
}

func (w *PreparedWindow) FilterChange(failed bool, missingUndo func() bool) (*FilterChange, error) {
	if failed || !w.RecordUndo {
		return nil, nil
	}
	if missingUndo() || !ForUndo(w.UndoKind) {
		return nil, fmt.Errorf("缺少原历史撤销发布合同")
	}
	applied, changed := ChangedFilter(w.Before, w.Requested, w.Request.Query)
	if !changed {
		return nil, nil
	}
	return &FilterChange{Kind: w.UndoKind, Before: w.Before, After: applied}, nil
}
