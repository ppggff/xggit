package catalog

import (
	"fmt"
	"iter"

	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

// LiveSessions is a synchronous view of catalog membership. A matching source
// may be an unavailable placeholder. It still owns its saved reading.
type LiveSessions[S comparable] struct {
	All               iter.Seq2[int, S]
	Reference         func(S) (repocatalog.Reference, bool)
	Offline, UndoBusy func(S) bool
}
type Activation[S comparable, R any] struct {
	Owner, Placeholder S
	Saved              *R
}

// ActivationFor prefers the first matching live session or its placeholder.
// Consult closed readings only when there is no open match.
func ActivationFor[S comparable, R any](sessions LiveSessions[S], ref repocatalog.Reference, placeholder func(S) R, closed func(repocatalog.Reference) (R, bool), clone func(R) (R, error)) (Activation[S, R], error) {
	var target Activation[S, R]
	var reading R
	found := false
	for _, s := range sessions.All {
		if current, ok := sessions.Reference(s); !ok || current != ref {
			continue
		}
		if !sessions.Offline(s) {
			target.Owner = s
			return target, nil
		}
		target.Placeholder = s
		reading, found = placeholder(s), true
		break
	}
	if !found {
		reading, found = closed(ref)
	}
	if found {
		v, err := clone(reading)
		if err != nil {
			return Activation[S, R]{}, err
		}
		target.Saved = &v
	}
	return target, nil
}

// OpeningExecutor uses the originally registered source, even when the
// selected reading points at a different worktree of that repository.
func OpeningExecutor(store *repocatalog.Store, ref repocatalog.Reference, registered string, admitted *gitread.Executor, window bool, resolve func(string) (gitread.Executor, bool)) (gitread.Executor, error) {
	if !window {
		return gitread.Executor{}, fmt.Errorf("此命令需要应用窗口")
	}
	var executor gitread.Executor
	var ok bool
	if admitted == nil {
		executor, ok = resolve(registered)
	} else {
		var err error
		executor, err = sourceaccess.Executor(store.Snapshot(), ref, *admitted)
		ok = err == nil
	}
	if !ok {
		return gitread.Executor{}, fmt.Errorf("仓库执行合同不完整")
	}
	return executor, nil
}

// ActivationCurrent protects the original unavailable record until installation.
// A ready but background owner is valid as long as its page is still present.
func ActivationCurrent[S, P comparable](installed bool, placeholder, owner S, page P, contains func(S) bool, sameRecord func(S) bool, live func(S, P) bool) bool {
	var none S
	if placeholder != none && !installed && (!contains(placeholder) || !sameRecord(placeholder)) {
		return false
	}
	return owner == none || contains(owner) && live(owner, page)
}
