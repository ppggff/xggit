package workspace

import (
	"errors"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Effects retain tab order. Each closed page needs its own identity and
// its own pair of detached facts, even when several close in one command.
func Effects[P any](v Change, before, after cmdkernel.Target, closed []P, describe func(P) (string, *feature.WorkspaceSummary, *feature.WorkspaceSummary)) []cmdkernel.Effect {
	if v.Action != ClosePage {
		return []cmdkernel.Effect{v.Effect(before, after)}
	}
	effects := make([]cmdkernel.Effect, 0, len(closed))
	for _, target := range closed {
		from, to := before.Clone(), after.Clone()
		id, previous, next := describe(target)
		from.DestinationPageID, to.DestinationPageID = id, id
		feature.WorkspaceFact.Set(&from, previous)
		feature.WorkspaceFact.Set(&to, next)
		effects = append(effects, v.Effect(from, to))
	}
	return effects
}

type Continuation uint8

const (
	NoFollowup Continuation = iota
	SaveSessions
	RestoreReading
	RememberHistory
	RememberPage
)

func (v Change) Followup(parked, offline, history bool) Continuation {
	if v.Action == CloseRepository {
		return SaveSessions
	}
	if v.Activates() && parked && !offline {
		return RestoreReading
	}
	if v.Action == ActivatePage {
		if history {
			return RememberHistory
		}
		return RememberPage
	}
	return NoFollowup
}

// Handoff describes the live resources affected by the same transition
// that produced the new tabs and effects. Closing during an inverse must
// not create another inverse entry.
type Handoff struct {
	CancelActive, StopPage, CloseTabs, RetireRepository, SaveClosed bool
}

func (v Change) Handoff(replaying bool, missingProjection func() bool) (Handoff, error) {
	switch v.Action {
	case ActivatePage:
		return Handoff{CancelActive: true, StopPage: true}, nil
	case ActivateRepository:
		return Handoff{CancelActive: true}, nil
	case ClosePage:
		if !replaying && missingProjection() {
			return Handoff{}, errors.New("缺少原关闭页面撤销发布合同")
		}
		return Handoff{CloseTabs: true, SaveClosed: !replaying}, nil
	case CloseRepository:
		return Handoff{RetireRepository: true}, nil
	}
	return Handoff{}, nil
}
