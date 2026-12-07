package app

import (
	"context"
	"reflect"
	"time"

	"xggit/internal/diagnostic"
)

type diagnosticSnapshotSource interface {
	Snapshot() []diagnostic.Entry
	Archive(context.Context) ([]diagnostic.Entry, error)
	Config() diagnostic.Config
	Status() diagnostic.DiskStatus
	Run() string
}

type diagnosticPoll struct {
	cache          diagnosticLiveCache
	archive        []diagnostic.Entry
	policy         diagnostic.Config
	dirty, rebased bool
	err            error
}

// Dirty survives quiet polls and failed reads. The archive barrier covers the
// first memory snapshot, not necessarily activity observed after that barrier.
// No UI-owned data is changed until the caller's sequenced task commits this.
func pollDiagnosticSnapshot(ctx context.Context, source diagnosticSnapshotSource, prior diagnosticLiveCache, archive, published []diagnostic.Entry, lastArchive time.Time, dirty bool, policy diagnostic.Config, now time.Time) diagnosticPoll {
	before := source.Snapshot()
	currentPolicy := source.Config()
	dirty = dirty || !reflect.DeepEqual(prior.memory, before) || policy != currentPolicy
	p := diagnosticPoll{archive: archive, policy: currentPolicy, dirty: dirty}
	memory := before
	if source.Status().Saving && !lastArchive.IsZero() && now.Sub(lastArchive) >= 30*time.Second && dirty {
		p.rebased = true
		var next []diagnostic.Entry
		next, p.err = source.Archive(ctx)
		memory = source.Snapshot()
		if p.err == nil {
			p.archive = next
			p.dirty = !reflect.DeepEqual(before, memory) || currentPolicy != source.Config()
		}
	}
	p.cache = mergeLiveDiagnostics(prior, p.archive, memory, published, source.Run())
	return p
}
