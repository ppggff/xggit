package filecontent

import (
	"bytes"
	"container/list"
	"context"
	"sync"
	"time"

	"xggit/internal/detailread"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

const defaultBytes = 64 << 20
const defaultEntries = 64
const maxFlights = 8

type sourceKey struct{}

// WithSource names the repository entry that a read belongs to, so entries of
// one repository opened from two sources never share contents.
func WithSource(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, sourceKey{}, id)
}

// SourceOf is the name WithSource gave, or empty.
func SourceOf(ctx context.Context) string {
	id, _ := ctx.Value(sourceKey{}).(string)
	return id
}

type payload struct {
	detailread.Payload
	uncacheable bool
}

type payloadKey struct {
	Source, Repository, Worktree, Configuration string
	Comparison                                  gitread.Comparison
	Path, OldPath, Status, OID, Mode            string
	View, Side, Limit                           int
}

type flightKey struct {
	Key   payloadKey
	Epoch uint64
}

type entry struct {
	key   payloadKey
	data  payload
	bytes int
}

type flight struct {
	done     chan struct{}
	cancel   context.CancelFunc
	readers  map[uint64]context.Context
	finished bool
	data     payload
	err      error
}

// Cache holds raw data only, within a bound. Its zero value is ready. Readers
// receive independent byte slices; editors, bitmaps and Markdown resource
// bindings are always built per page.
type Cache struct {
	mu                        sync.Mutex
	items                     map[payloadKey]*list.Element
	lru                       list.List
	flights                   map[flightKey]*flight
	bytes, maxBytes, maxItems int
	epoch, readerID           uint64
	closed                    bool
	hits, misses, joins       uint64
	evictions, bypasses       uint64
	invalidations             uint64
}

// Usage is what the state query shows of a cache.
type Usage struct {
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

func (c *Cache) limits() (int, int) {
	b, n := c.maxBytes, c.maxItems
	if b <= 0 {
		b = defaultBytes
	}
	if n <= 0 {
		n = defaultEntries
	}
	return b, n
}
func (c *Cache) Usage() Usage {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, n := c.limits()
	subscribers := 0
	for _, f := range c.flights {
		subscribers += len(f.readers)
	}
	return Usage{b, n, len(c.items), c.bytes, len(c.flights), subscribers, c.hits, c.misses, c.joins, c.evictions, c.bypasses, c.invalidations, c.closed}
}

// Clear invalidates globally, for a refresh or a close. Existing readers can finish their captured
// task, but cannot repopulate this epoch or be joined by a later request.
func (c *Cache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.epoch++
	c.invalidations++
	c.items = nil
	c.lru.Init()
	c.bytes = 0
}
func (c *Cache) Close() {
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
func (c *Cache) bypass() {
	c.mu.Lock()
	c.bypasses++
	c.mu.Unlock()
}

func clonePayload(p payload) payload {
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
func payloadBytes(p payload) int {
	return len(p.Raw) + len(p.Patch) + len(p.HeaderPatch) + len(p.File.Path) + len(p.File.OldPath) + len(p.Revision) + len(p.Path) + 512
}
func cacheable(p payload) bool {
	if p.uncacheable || p.BlobError != nil || p.Module != nil || p.Large || p.MissingConflict || p.PatchLimited {
		return false
	}
	if len(p.Patch) == 0 {
		return true
	}
	_, _, err := p.parsedPatches()
	return err == nil
}

// load reports whether it validated/reused the candidate. The worker carries
// the origin's diagnostic/binding values, but not its cancellation/deadline.
// Each reader owns only its subscription; the last reader cancels the worker.
func (c *Cache) read(ctx context.Context, key payloadKey, load func(context.Context, *payload) (payload, error, bool)) (payload, error) {
	if err := ctx.Err(); err != nil {
		return payload{}, err
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return payload{}, context.Canceled
	}
	if c.items == nil {
		c.items = make(map[payloadKey]*list.Element)
	}
	if c.flights == nil {
		c.flights = make(map[flightKey]*flight)
	}
	fk := flightKey{key, c.epoch}
	f := c.flights[fk]
	if f == nil {
		if len(c.flights) >= maxFlights {
			c.bypasses++
			c.mu.Unlock()
			p, err, _ := load(ctx, nil)
			return p, err
		}
		var candidate *payload
		found := c.items[key]
		if found != nil {
			p := found.Value.(*entry).data
			candidate = &p
		}
		worker, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
		maxBytes, _ := c.limits()
		f = &flight{done: make(chan struct{}), cancel: cancel, readers: make(map[uint64]context.Context)}
		c.flights[fk] = f
		go func() {
			defer cancel()
			p, err, hit := load(worker, candidate)
			valid := err == nil && worker.Err() == nil && cacheable(p)
			stored := p
			if valid && !hit && payloadBytes(p) <= maxBytes {
				// Potentially large copies never hold the snapshot/UI mutex.
				stored = clonePayload(p)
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
		return payload{}, ctx.Err()
	case <-f.done:
		if err := ctx.Err(); err != nil {
			return payload{}, err
		}
		return clonePayload(f.data), f.err
	}
}
func (c *Cache) remove(e *list.Element) {
	old := e.Value.(*entry)
	delete(c.items, old.key)
	c.bytes -= old.bytes
	c.lru.Remove(e)
}
func (c *Cache) store(key payloadKey, p payload) {
	b, n := c.limits()
	size := payloadBytes(p)
	if size > b {
		return
	}
	for c.lru.Len() >= n || c.bytes+size > b {
		c.remove(c.lru.Back())
		c.evictions++
	}
	c.items[key] = c.lru.PushFront(&entry{key, p, size})
	c.bytes += size
}
func keyFor(ctx context.Context, r *gitread.Repo, comp gitread.Comparison, mode, side int, scope string, f gitread.File, limit int, strict bool) (payloadKey, bool) {
	if scope != "" || comp.Scope != "" || !historyread.FixedRevision(comp.New) || mode == 0 && !historyread.FixedRevision(comp.Old) || f.Mode == "160000" || f.Status == "submodule" {
		return payloadKey{}, false
	}
	rev, _ := detailread.FileSource(r, comp, f, scope, side)
	if !historyread.FixedRevision(rev) {
		return payloadKey{}, false
	}
	return payloadKey{SourceOf(ctx), r.Identity(), r.Location(), gitread.BindingFromContext(ctx).Info().ConfigurationID, comp, f.Path, f.OldPath, f.Status, f.OID, f.Mode, mode, side, limit}, true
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

func (c *Cache) load(ctx context.Context, r *gitread.Repo, request detailread.FileRequest) (payload, error) {
	comp, mode, side, scope, f, limit, strict := request.Comparison, request.Mode, request.Side, request.Scope, request.File, request.Limit, request.Strict
	read := func(ctx context.Context, strict bool) (payload, error) {
		req := request
		req.Strict = strict
		data, err := detailread.ReadFile(ctx, r, req)
		return payload{Payload: data}, err
	}
	key, eligible := keyFor(ctx, r, comp, mode, side, scope, f, limit, strict)
	if !eligible {
		c.bypass()
		return read(ctx, strict)
	}
	p, err := c.read(ctx, key, func(work context.Context, candidate *payload) (payload, error, bool) {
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
			return payload{}, err, false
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
