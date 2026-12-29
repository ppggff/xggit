package detail

import (
	"errors"

	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

func MissingParent(mode int, target readtarget.ReadingTarget, shallow bool) bool {
	return mode == 0 && target.Scope == "" && shallow && target.Comparison.Old == ""
}

// PrepareList chooses the remembered file only when the caller changed
// mode without naming a path. Opening a single file takes precedence.
func (plan Read) PrepareList(v List, kind pagekind.Kind, only, shallow bool, previous func() string) Read {
	plan.PreserveOnFileError = v.Changing
	if v.Changing && v.Path == "" {
		v.Path = previous()
	}
	v.Only = kind == pagekind.File && only
	v.Shallow = MissingParent(plan.Mode, plan.ReadingTarget, shallow)
	return plan.ForList(v)
}

func (plan Read) SideRequest(mode, side int, file gitread.File) (Read, error) {
	if file.Path == "" {
		return Read{}, errors.New("文件版本缺少实际文件目标")
	}
	return plan.ForSide(mode, side, file), nil
}

// LocalMerge is the only list whose paths and statistics can be installed
// in stages, sharing a repository-local cache across requests.
func (plan Read) LocalMerge(kind pagekind.Kind, parents, selected int, remote bool) bool {
	return plan.MergeStats == nil && plan.Kind == Changes && kind == pagekind.History && parents > 1 && selected == 1 && plan.Mode == 0 && plan.Scope == "" && plan.ListRequest.RestorePath == "" && !remote
}
func (plan Read) Immediate(selected gitread.Commit) bool {
	return plan.Kind == Shallow && !selected.SummaryOnly
}
func (plan Read) NeedsEndpoints(result Result) bool { return plan.Pair && result.Failure == nil }
func (plan Read) NeedsInputHandoff(r Result, changing bool) bool {
	return plan.MergeStats == nil && (r.Failure == nil || plan.Kind != Side && !changing)
}

// CanBegin permits unbound work only for an immediate shallow notice.
// A captured setup error is delivered through the original task.
func (plan *Read) CanBegin(snapshot, bound bool, setup error) bool {
	return plan.Kind >= Changes && plan.Kind <= Shallow && (bound || setup != nil || !snapshot && plan.Kind == Shallow)
}

// RetryHead only retries a stale background refresh while the original
// page, generation and comparison are still current.
func RetryHead(external bool, err error, current func() bool) bool {
	return external && errors.Is(err, gitread.ErrReadHeadChanged) && current()
}
