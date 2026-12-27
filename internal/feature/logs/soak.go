//go:build xggit_log_soak

package logs

import (
	"reflect"
	"slices"

	"xggit/internal/diagnostic"
)

// SoakTargets takes the same two keys the native probe can choose before
// submitting its filter commands. Do not pass the console's entries to it.
func (l *Engine) SoakTargets() (history, detail string) {
	for _, e := range slices.Backward(l.content.entries) {
		if history == "" && e.Kind == "app" && e.Operation == "load-history" {
			history = Key(e)
		}
		if detail == "" && e.Detail != nil {
			detail = Key(e)
		}
		if history != "" && detail != "" {
			break
		}
	}
	return history, detail
}

// LatestID is the last observed record of the native exercise's run.
func (l *Engine) LatestID(run string) uint64 {
	var latest uint64
	for _, e := range l.content.entries {
		if e.Run == run {
			latest = max(latest, e.ID)
		}
	}
	return latest
}

// Differences compares what the console shows with a full merge and a full
// filter of what it has read.
func (l *Engine) Differences(store *diagnostic.Store) []string {
	var found []string
	merged := diagnostic.MergeEntries(l.content.archive, l.content.live.memory, store.Run())
	if !reflect.DeepEqual(merged, l.content.entries) {
		found = append(found, "published merge differs from full reference")
	}
	want := filter(merged, conditionsOf(l.State.console, l.content.entries, store.Run()), diagnostic.ArchiveCapacity, false)
	if !reflect.DeepEqual(want, l.shown()) {
		found = append(found, "published filter differs from full reference")
	}
	return found
}
