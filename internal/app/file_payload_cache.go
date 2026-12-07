package app

import (
	"bytes"
	"container/list"
	"context"
	"sync"
	"time"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/detailread"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

const fileCacheBytes = 64 << 20
const fileCacheEntries = 64
const fileCacheFlights = 8

type payloadSourceKey struct{}

type filePayload struct {
	detailread.Payload
	uncacheable bool
}

type filePayloadKey struct {
	Source, Repository, Worktree, Configuration string
	Comparison                                  gitread.Comparison
	Path, OldPath, Status, OID, Mode            string
	View, Side, Limit                           int
}

type fileCacheFlightKey struct {
	Key   filePayloadKey
	Epoch uint64
}

type fileCacheEntry struct {
	key   filePayloadKey
	data  filePayload
	bytes int
}

type fileCacheFlight struct {
	done     chan struct{}
	cancel   context.CancelFunc
	readers  map[uint64]context.Context
	finished bool
	data     filePayload
	err      error
}

// App-owned, bounded raw data only. Readers receive independent byte slices;
// editors/bitmaps and Markdown resource bindings are always built per page.
type filePayloadCache struct {
	mu                        sync.Mutex
	items                     map[filePayloadKey]*list.Element
	lru                       list.List
	flights                   map[fileCacheFlightKey]*fileCacheFlight
	bytes, maxBytes, maxItems int
	epoch, readerID           uint64
	closed                    bool
	hits, misses, joins       uint64
	evictions, bypasses       uint64
	invalidations             uint64
}

type UIFilePayloadCache struct {
	MaxBytes      int    `json:"maxBytes"`
	MaxEntries    int    `json:"maxEntries"`
	Entries       int    `json:"entries"`
	Bytes         int    `json:"bytes"`
	InFlight      int    `json:"inFlight"`
	Subscribers   int    `json:"subscribers"`
	Hits          uint64 `json:"hits"`
	Misses        uint64 `json:"misses"`
	Coalesced     uint64 `json:"coalesced"`
	Evictions     uint64 `json:"evictions"`
	Bypasses      uint64 `json:"bypasses"`
	Invalidations uint64 `json:"invalidations"`
	Closed        bool   `json:"closed"`
}

func (c *filePayloadCache) limits() (int, int) {
	b, n := c.maxBytes, c.maxItems
	if b <= 0 {
		b = fileCacheBytes
	}
	if n <= 0 {
		n = fileCacheEntries
	}
	return b, n
}
func (c *filePayloadCache) snapshot() UIFilePayloadCache {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, n := c.limits()
	subscribers := 0
	for _, f := range c.flights {
		subscribers += len(f.readers)
	}
	return UIFilePayloadCache{b, n, len(c.items), c.bytes, len(c.flights), subscribers, c.hits, c.misses, c.joins, c.evictions, c.bypasses, c.invalidations, c.closed}
}

// Refresh/close invalidate globally. Existing readers can finish their captured
// task, but cannot repopulate this epoch or be joined by a later request.
func (c *filePayloadCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.epoch++
	c.invalidations++
	c.items = nil
	c.lru.Init()
	c.bytes = 0
}
func (c *filePayloadCache) close() {
	c.mu.Lock()
	c.closed = true
	c.epoch++
	c.items = nil
	c.lru.Init()
	c.bytes = 0
	for _, f := range c.flights {
		f.cancel()
	}
	c.mu.Unlock()
}
func (c *filePayloadCache) bypass() {
	c.mu.Lock()
	c.bypasses++
	c.mu.Unlock()
}

func cloneFilePayload(p filePayload) filePayload {
	clone := func(b []byte) []byte { out := make([]byte, len(b)); copy(out, b); return out }
	p.Raw, p.Patch, p.HeaderPatch = clone(p.Raw), clone(p.Patch), clone(p.HeaderPatch)
	if p.File.Stats != nil {
		stats := *p.File.Stats
		p.File.Stats = &stats
	}
	if p.Module != nil {
		module := *p.Module
		p.Module = &module
	}
	return p
}
func payloadBytes(p filePayload) int {
	return len(p.Raw) + len(p.Patch) + len(p.HeaderPatch) + len(p.File.Path) + len(p.File.OldPath) + len(p.Revision) + len(p.Path) + 512
}
func cacheableFilePayload(p filePayload) bool {
	if p.uncacheable || p.BlobError != nil || p.Module != nil || p.Large || p.MissingConflict || p.PatchLimited {
		return false
	}
	if len(p.Patch) == 0 {
		return true
	}
	full, e := editor.ParsePatch(string(p.Patch))
	if e != nil || len(full) != 1 {
		return false
	}
	headers, e := editor.ParsePatch(string(p.HeaderPatch))
	return e == nil && len(headers) == 1 && samePatchChanges(full[0], headers[0])
}

// load reports whether it validated/reused the candidate. The worker carries
// the origin's diagnostic/binding values, but not its cancellation/deadline.
// Each reader owns only its subscription; the last reader cancels the worker.
func (c *filePayloadCache) read(ctx context.Context, key filePayloadKey, load func(context.Context, *filePayload) (filePayload, error, bool)) (filePayload, error) {
	if err := ctx.Err(); err != nil {
		return filePayload{}, err
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return filePayload{}, context.Canceled
	}
	if c.items == nil {
		c.items = make(map[filePayloadKey]*list.Element)
	}
	if c.flights == nil {
		c.flights = make(map[fileCacheFlightKey]*fileCacheFlight)
	}
	fk := fileCacheFlightKey{key, c.epoch}
	f := c.flights[fk]
	if f == nil {
		if len(c.flights) >= fileCacheFlights {
			c.bypasses++
			c.mu.Unlock()
			p, err, _ := load(ctx, nil)
			return p, err
		}
		var candidate *filePayload
		entry := c.items[key]
		if entry != nil {
			p := entry.Value.(*fileCacheEntry).data
			candidate = &p
		}
		worker, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
		maxBytes, _ := c.limits()
		f = &fileCacheFlight{done: make(chan struct{}), cancel: cancel, readers: make(map[uint64]context.Context)}
		c.flights[fk] = f
		go func() {
			defer cancel()
			p, err, hit := load(worker, candidate)
			valid := err == nil && worker.Err() == nil && cacheableFilePayload(p)
			stored := p
			if valid && !hit && payloadBytes(p) <= maxBytes {
				// Potentially large copies never hold the snapshot/UI mutex.
				stored = cloneFilePayload(p)
			}
			c.mu.Lock()
			defer c.mu.Unlock()
			if err == nil && worker.Err() != nil {
				err = worker.Err()
			}
			f.data, f.err, f.finished = p, err, true
			active := false
			for _, reader := range f.readers {
				if reader.Err() == nil {
					active = true
					break
				}
			}
			if hit && err == nil {
				c.hits++
			} else {
				c.misses++
			}
			if fk.Epoch == c.epoch && !c.closed && active {
				if old := c.items[key]; old != nil {
					c.remove(old)
				}
				if valid && err == nil {
					c.store(key, stored)
				}
			}
			if c.flights[fk] == f {
				delete(c.flights, fk)
			}
			close(f.done)
		}()
	} else {
		c.joins++
	}
	c.readerID++
	readerID := c.readerID
	f.readers[readerID] = ctx
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(f.readers, readerID)
		if len(f.readers) == 0 && !f.finished {
			f.cancel()
			if c.flights[fk] == f {
				delete(c.flights, fk)
			}
		}
	}()
	select {
	case <-ctx.Done():
		return filePayload{}, ctx.Err()
	case <-f.done:
		if err := ctx.Err(); err != nil {
			return filePayload{}, err
		}
		return cloneFilePayload(f.data), f.err
	}
}
func (c *filePayloadCache) remove(e *list.Element) {
	entry := e.Value.(*fileCacheEntry)
	delete(c.items, entry.key)
	c.bytes -= entry.bytes
	c.lru.Remove(e)
}
func (c *filePayloadCache) store(key filePayloadKey, p filePayload) {
	b, n := c.limits()
	size := payloadBytes(p)
	if size > b {
		return
	}
	for c.lru.Len() >= n || c.bytes+size > b {
		c.remove(c.lru.Back())
		c.evictions++
	}
	c.items[key] = c.lru.PushFront(&fileCacheEntry{key, p, size})
	c.bytes += size
}
func fixedFileRevision(rev string) bool { return historyread.FixedRevision(rev) }

func payloadKey(ctx context.Context, r *gitread.Repo, comp gitread.Comparison, mode, side int, scope string, f gitread.File, limit int, strict bool) (filePayloadKey, bool) {
	if scope != "" || comp.Scope != "" || !fixedFileRevision(comp.New) || mode == 0 && !fixedFileRevision(comp.Old) || f.Mode == "160000" || f.Status == "submodule" {
		return filePayloadKey{}, false
	}
	rev, _ := fileSource(r, comp, f, scope, side)
	if !fixedFileRevision(rev) {
		return filePayloadKey{}, false
	}
	source, _ := ctx.Value(payloadSourceKey{}).(string)
	return filePayloadKey{source, r.Identity(), r.Location(), gitread.BindingFromContext(ctx).Info().ConfigurationID, comp, f.Path, f.OldPath, f.Status, f.OID, f.Mode, mode, side, limit}, true
}

// A warm Diff needs both the current compact patch and the absence of
// replacement objects. Independent local Git reads share one cancellation
// context. Always join the worker before returning to the cache.
func validateDiffPayload(ctx context.Context, r *gitread.Repo, comp gitread.Comparison, file gitread.File) (replaced bool, header []byte, err error) {
	if r.Endpoint.Host != "" {
		replaced, err = r.HasReplacements(ctx)
		if err == nil && !replaced {
			header, err = r.Patch(ctx, comp, file)
		}
		return
	}
	type observation struct {
		replaced bool
		err      error
	}
	patchCtx, stopPatch := context.WithCancel(ctx)
	defer stopPatch()
	refs := make(chan observation, 1)
	go func() {
		replaced, err := r.HasReplacements(ctx)
		if err != nil || replaced {
			stopPatch()
		}
		refs <- observation{replaced, err}
	}()
	header, patchErr := r.Patch(patchCtx, comp, file)
	check := <-refs
	if check.err != nil || check.replaced {
		return check.replaced, nil, check.err
	}
	return false, header, patchErr
}

func (c *filePayloadCache) load(ctx context.Context, r *gitread.Repo, request detailread.FileRequest) (filePayload, error) {
	comp, mode, side, scope, f, limit, strict := request.Comparison, request.Mode, request.Side, request.Scope, request.File, request.Limit, request.Strict
	read := func(ctx context.Context, strict bool) (filePayload, error) {
		req := request
		req.Strict = strict
		data, err := detailread.ReadFile(ctx, r, req)
		return filePayload{Payload: data}, err
	}
	key, eligible := payloadKey(ctx, r, comp, mode, side, scope, f, limit, strict)
	if !eligible {
		c.bypass()
		return read(ctx, strict)
	}
	p, err := c.read(ctx, key, func(work context.Context, candidate *filePayload) (filePayload, error, bool) {
		var replaced bool
		var header []byte
		var err error
		if candidate == nil && strict && mode == 0 && f.Status == "M" && r.FixedLocalComparison(comp) {
			// Read original objects while checking cache eligibility. An active
			// replacement discards this data and takes the uncached read below.
			original, stop := context.WithCancel(r.WithOriginalObjects(work))
			defer stop()
			checked := make(chan struct{})
			go func() {
				defer close(checked)
				replaced, err = r.HasReplacements(work)
				if replaced || err != nil {
					stop()
				}
			}()
			cold, readErr := read(original, false)
			<-checked
			if err == nil && !replaced {
				return cold, readErr, false
			}
		} else if candidate != nil && mode == 0 {
			replaced, header, err = validateDiffPayload(work, r, comp, f)
		} else {
			replaced, err = r.HasReplacements(work)
		}
		if err != nil {
			return filePayload{}, err, false
		}
		if replaced {
			c.bypass()
			p, err := read(work, false)
			p.uncacheable = true
			return p, err, false
		}
		if candidate != nil {
			if mode != 0 {
				return *candidate, nil, true
			}
			// A fresh authoritative compact patch validates attributes, driver
			// configuration, modes and changed ranges. Identical compact output
			// plus fixed blob IDs permits reuse of the full-context payload.
			if bytes.Equal(header, candidate.HeaderPatch) {
				return *candidate, nil, true
			}
		}
		p, err := read(work, false)
		return p, err, false
	})
	// Strictness controls the subscriber's error handling, not successful bytes.
	// A non-strict reader may show a diff plus a blob error; a strict selector
	// must retain its previous file. Such error-bearing data is never cached.
	if err == nil && strict && p.BlobError != nil {
		err = p.BlobError
	}
	return p, err
}
