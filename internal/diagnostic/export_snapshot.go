package diagnostic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"time"
)

// ExportSnapshot owns its exact Store, policy and memory cut. Its capabilities
// belong to execution workers; only Metadata values may enter UI projections.
type ExportSnapshot struct {
	store      *Store
	sink       *diskSink
	memory     []Entry
	run        string
	cut        uint64
	captured   time.Time
	policy     Config
	storage    DiskStatus
	capability string
}

type ExportMetadata struct {
	Run      string
	Cut      uint64
	Captured time.Time
}

func (s *Store) CaptureExport(capability string, now time.Time) ExportSnapshot {
	s.mu.Lock()
	v := ExportSnapshot{store: s, sink: s.sink, run: s.run, cut: s.next, captured: now, policy: s.config, capability: capability, memory: s.snapshotLocked()}
	s.mu.Unlock()
	v.storage = s.Status()
	return v
}

func (v ExportSnapshot) Metadata() ExportMetadata {
	return ExportMetadata{Run: v.run, Cut: v.cut, Captured: v.captured}
}

func (v ExportSnapshot) current() bool {
	if v.store == nil {
		return false
	}
	v.store.mu.Lock()
	defer v.store.mu.Unlock()
	return v.store.sink == v.sink && v.store.config == v.policy
}

func (v ExportSnapshot) WriteBundle(ctx context.Context, out io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !v.current() {
		return errors.New("diagnostic export storage or policy changed")
	}
	archive, err := requestArchive(ctx, v.sink)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !v.current() {
		return errors.New("diagnostic export storage or policy changed")
	}
	// A delayed Save dialog cannot add later commands to the accepted export.
	// Disk is a best-effort retained archive read; the captured memory cut wins
	// over later completions of records already present in that cut.
	bounded := make([]Entry, 0, len(archive))
	for _, e := range archive {
		if e.Run == v.run && e.ID > v.cut {
			continue
		}
		bounded = append(bounded, e)
	}
	entries := MergeEntries(bounded, v.memory, v.run)
	header := ""
	if v.capability != "" {
		header = v.capability + "\n"
	}
	if _, err := fmt.Fprintf(out, "xggit diagnostic bundle / %s %s / %s\nSession: %s\n%sStorage: %+v\nArchive complete: true\nDetailed records may contain arguments, paths and content; environment and preferences are excluded. Policy: %+v; retained spans before request cut %d. Best effort archive; captured memory cut; interrupted does not prove a crash.\n\n", runtime.GOOS, runtime.GOARCH, v.captured.Format(time.RFC3339), v.run, header, v.storage, v.policy, v.cut); err != nil {
		return err
	}
	if err := WriteExport(ctx, out, entries, v.captured); err != nil {
		return err
	}
	if !v.current() {
		return errors.New("diagnostic export storage or policy changed")
	}
	return ctx.Err()
}
