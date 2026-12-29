package navigator

import (
	"errors"
	"path/filepath"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/historyread"
	"xggit/internal/preferences"
)

func AdmitFixedFile(closing, current, dispatcher bool) error {
	if closing {
		return errors.New("应用正在关闭")
	}
	if !current {
		return errors.New("当前仓库已变化，请重新选择")
	}
	if !dispatcher {
		return errors.New("此命令需要应用窗口")
	}
	return nil
}

type FileReuse struct {
	NeedsBinding, Handoff, Restore bool
}

// Re-evaluate on completion: a different read may have installed the page
// while this command was fetching history.
func ReuseFile(available, ready, current bool) FileReuse {
	return FileReuse{NeedsBinding: !available || !ready, Handoff: !current || !ready, Restore: available && !ready}
}

// RecoverFile keeps an already parked reading. Otherwise prefer the snapshot
// associated with the primary job over a newly captured page.
func RecoverFile[T any](parked bool, capture func() T, waiting func() *T) *T {
	if parked {
		return nil
	}
	v := capture()
	if original := waiting(); original != nil {
		v = *original
	}
	return &v
}

func (v Record) FixedRequest(id, location string, batch, limit int) (historyread.FixedFileRequest, feature.LifecycleSummary) {
	request := historyread.FixedFileRequest{Location: location, Common: v.Common, Revision: v.Target, Path: v.Path, Kind: string(v.PageKind), Batch: preferences.HistoryPageSize(batch), AutoLimit: limit, All: batch == 0}
	return request, feature.LifecycleSummary{Operation: id, Phase: "requested", Location: location, Revision: v.Target, Path: v.Path}
}

func (v Record) FileTitle() string { return string(v.PageKind) + " · " + filepath.Base(v.Path) }

type FixedPublication struct {
	Created, Same, Blame bool
	Rows, Lines          int
	First                func() string
}

// FileActivation precedes any picker dismissal in the same publication.
// Reusing the current page produces no activation of its own.
func (v Record) FileActivation(owner cmdkernel.Owner, id string, before, after feature.LifecycleSummary, p FixedPublication) (feature.LifecycleSummary, []cmdkernel.Effect) {
	before.Operation, after.Operation = id, id
	kind := "page.activated"
	if p.Created {
		kind = "page.rebuilt"
		after.Phase = "rebuilt"
	} else if p.Same {
		return after, nil
	}
	base := cmdkernel.Effect{Kind: kind, Before: cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&before)}}, After: cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&after)}, Revision: v.Target, Path: v.Path}}
	if p.Created {
		bodyKind, count := "history", p.Rows
		if p.Blame {
			bodyKind, count = "blame", p.Lines
		}
		feature.BodyFact.Set(&base.After, &feature.BodySummary{Kind: bodyKind, Status: "ready", Revision: v.Target, Path: v.Path, Count: count})
		if p.Rows > 0 {
			base.After.ObjectIDs = []string{p.First()}
		}
	}
	return after, []cmdkernel.Effect{base}
}

// A newer navigation retires only this source's pending choices. A picker
// update instead rechecks the original choice, including its generation.
func RetireFile(published, sourceOnly, same bool, valid func() bool) string {
	if published {
		return ""
	}
	if sourceOnly {
		if same {
			return "后续导航已替换固定文件打开请求"
		}
		return ""
	}
	if !valid() {
		return "版本文件选择已变化"
	}
	return ""
}
