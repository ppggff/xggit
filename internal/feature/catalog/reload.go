package catalog

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/repocatalog"
)

// Reload selects the exact current page of every online source, preserving
// session order. No validation binding is acquired until all targets qualify.
func Reloads[S, P comparable, T any](sessions LiveSessions[S], ref repocatalog.Reference, current func(S) P, bind func(S, P) T) ([]T, error) {
	var targets []T
	var none P
	for _, s := range sessions.All {
		if actual, ok := sessions.Reference(s); !ok || actual != ref || sessions.Offline(s) {
			continue
		}
		if sessions.UndoBusy(s) {
			return nil, fmt.Errorf("请等待撤销或重做结束，原页面已保留")
		}
		p := current(s)
		if p == none {
			return nil, fmt.Errorf("仓库页面合同不完整")
		}
		targets = append(targets, bind(s, p))
	}
	return targets, nil
}

// A freshly installed source has already validated its selection. Existing
// pages also require the original command guard, selection and query.
type ReloadCheck struct {
	Prepared, Available, Busy bool
	Guard                     cmdkernel.Guard
	Selection                 uint64
	Query                     string
}

func (v ReloadCheck) Valid(live func() cmdkernel.Guard, selection func() uint64, query func() gitread.Query) bool {
	if !v.Available || v.Busy {
		return false
	}
	return v.Prepared || v.Guard.Matches(live()) && v.Selection == selection() && v.Query == cmdkernel.Key(query())
}

// ReloadFinished accounts for the completion currently being applied. Other
// slots must already have succeeded at the generation that was requested.
func ReloadFinished(tasks map[*cmdexec.Slot]*cmdexec.Task, active *cmdexec.Task) bool {
	if len(tasks) == 0 {
		return false
	}
	for j, task := range tasks {
		if task == nil || j.Seq != task.Generation || j.Busy || !j.Completed || j.Err != "" || task.Override != "" && task.Override != "ok" {
			return false
		}
		if task.Done && task.Kernel.State.Status != "ok" || !task.Done && task != active {
			return false
		}
	}
	return true
}

// ReloadProgress belongs to one target of one catalog operation.
// It holds only the task leases needed to distinguish registration from
// completion. No background worker can set a receipt or complete a page.
type ReloadProgress struct {
	generation                              uint64
	prepared, emptySearch, ready, completed bool
	tasks                                   map[*cmdexec.Slot]*cmdexec.Task
}

func (v *ReloadProgress) Expect(seq uint64) { v.generation = seq + 1 }
func (v *ReloadProgress) Owns(discovery bool, generation uint64) bool {
	return !discovery || generation == v.generation
}
func (v *ReloadProgress) Prepared() bool           { return v.prepared }
func (v *ReloadProgress) Install(emptySearch bool) { v.prepared, v.emptySearch = true, emptySearch }
func (v *ReloadProgress) Track(slot *cmdexec.Slot) {
	if v.tasks == nil {
		v.tasks = make(map[*cmdexec.Slot]*cmdexec.Task)
	}
	v.tasks[slot] = slot.Command
}
func (v *ReloadProgress) Release()       { v.tasks = nil }
func (v *ReloadProgress) Watching() bool { return v.prepared && !v.completed && !v.ready }

// ReadingDelivered is shared by activation and reloading. A local Todo
// or an empty search has no content task after its snapshot. All other
// pages must actually deliver content, including a restored Blame body.
func ReadingDelivered(page string, kind pagekind.Kind, emptySearch bool, receipts []cmdkernel.Receipt) bool {
	for _, receipt := range receipts {
		for _, effect := range receipt.Effects {
			r := feature.PublishedPage(effect)
			if r.ReadingFor(page) && (r.Ready || r.Delivery == feature.SnapshotDelivery && (emptySearch || kind == pagekind.Todo)) {
				return true
			}
		}
	}
	return false
}

func (v *ReloadProgress) Observe(page string, kind pagekind.Kind, receipts []cmdkernel.Receipt) {
	if v.Watching() {
		v.ready = ReadingDelivered(page, kind, v.emptySearch, receipts)
	}
}
func (v *ReloadProgress) WaitingForTasks() bool { return v.ready && !v.completed }

// Settle runs after continuation tasks have been registered and after
// the host has confirmed the original page is still live and ready.
func (v *ReloadProgress) Settle(active *cmdexec.Task) bool {
	if !v.WaitingForTasks() || !ReloadFinished(v.tasks, active) {
		return false
	}
	v.completed = true
	return true
}
func (r SourceResult) WithReload(total, completed int) SourceResult {
	r.ReadingReady = total > 0 && completed == total
	return r
}
