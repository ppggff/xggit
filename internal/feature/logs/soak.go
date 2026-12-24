//go:build xggit_log_soak

package logs

import (
	"reflect"

	"xggit/internal/diagnostic"
)

// Entries are the records that the console has read.
func (l *Engine) Entries() []diagnostic.Entry { return l.content.entries }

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
