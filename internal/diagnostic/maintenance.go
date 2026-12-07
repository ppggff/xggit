package diagnostic

import (
	"context"
	"errors"
	"sync"
	"time"
)

var ErrMaintenanceChanged = errors.New("diagnostic maintenance target changed")

// MaintenanceScope is an execution-owned capability. Capture is pure; Prepare
// requests the original writer, and only an admitted owner may commit its lease.
type MaintenanceScope struct {
	store                      *Store
	sink                       *diskSink
	policy                     Config
	mode                       string
	version, epoch, generation uint64
}

type MaintenanceMetadata struct {
	Run, Mode                  string
	Version, Epoch, Generation uint64
	Disk                       bool
}

type MaintenanceOutcome struct {
	Run, Mode                       string
	Version, Epoch, Cut, Generation uint64
	Disk                            bool
	MemoryCleared                   bool
	MemoryRecords                   int
	Files                           []FileEffect
	Complete                        bool
	Recovered                       bool
}

func (s *Store) CaptureMaintenance(mode string) (MaintenanceScope, error) {
	if mode != "all" && mode != "expired" {
		return MaintenanceScope{}, errors.New("invalid diagnostic maintenance mode")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r := MaintenanceScope{store: s, sink: s.sink, policy: s.config, mode: mode, version: s.maintenanceVersion}
	if r.sink != nil {
		r.epoch, r.generation = r.sink.epoch.Load(), r.sink.generation.Load()
	}
	return r, nil
}

func (r MaintenanceScope) Metadata() MaintenanceMetadata {
	if r.store == nil {
		return MaintenanceMetadata{}
	}
	return MaintenanceMetadata{Run: r.store.run, Mode: r.mode, Version: r.version, Epoch: r.epoch, Generation: r.generation, Disk: r.sink != nil}
}

func (r MaintenanceScope) currentLocked() bool {
	return r.store != nil && r.store.sink == r.sink && r.store.config == r.policy && r.store.maintenanceVersion == r.version && (r.sink == nil || r.sink.epoch.Load() == r.epoch && r.sink.generation.Load() == r.generation)
}
func (r MaintenanceScope) Current() bool {
	if r.store == nil {
		return false
	}
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	return r.currentLocked()
}

// The same captured sink and policy must still own a committed result. This
// fence is for subsequent reads; completed IO facts remain true if it expires.
func (r MaintenanceScope) CurrentAfter(outcome MaintenanceOutcome) bool {
	if r.store == nil || outcome.Run != r.store.run || outcome.Mode != r.mode || outcome.Version != r.version+1 || outcome.Generation != r.generation {
		return false
	}
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	return r.store.sink == r.sink && r.store.config == r.policy && r.store.maintenanceVersion == outcome.Version && (r.sink == nil || r.sink.epoch.Load() == outcome.Epoch && r.sink.generation.Load() == r.generation)
}

type maintenanceRequest struct {
	scope MaintenanceScope
	ctx   context.Context
	reply chan maintenanceReply
}
type maintenanceReply struct {
	lease *MaintenanceLease
	err   error
}

func (r MaintenanceScope) Prepare(ctx context.Context) (*MaintenanceLease, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !r.Current() {
		return nil, ErrMaintenanceChanged
	}
	if r.sink == nil {
		l := newMaintenanceLease(r, nil)
		if err := l.claim(ctx); err != nil {
			l.Discard()
			return nil, err
		}
		return l, nil
	}
	request := &maintenanceRequest{scope: r, ctx: ctx, reply: make(chan maintenanceReply, 1)}
	select {
	case r.sink.queue <- diskMessage{maintenance: request}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-r.sink.done:
		return nil, ErrMaintenanceChanged
	}
	select {
	case reply := <-request.reply:
		if reply.err != nil {
			return nil, reply.err
		}
		if err := reply.lease.claim(ctx); err != nil {
			reply.lease.Discard()
			return nil, err
		}
		return reply.lease, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-r.sink.done:
		return nil, ErrMaintenanceChanged
	}
}

type maintenancePhase uint8

const (
	maintenanceOffered maintenancePhase = iota
	maintenanceClaimed
	maintenanceSettled
	maintenanceDiscarded
)

// Once claimed, a worker's return-context cancellation cannot discard the
// lease: ownership has transferred to the execution handoff. Close/terminal
// cancellation may still discard it before its serialized final commit.
type MaintenanceLease struct {
	mu            sync.Mutex
	scope         MaintenanceScope
	files         *maintenanceFiles
	phase         maintenancePhase
	claimed, done chan struct{}
	outcome       MaintenanceOutcome
	err           error
	entered       bool
}

func newMaintenanceLease(r MaintenanceScope, p *maintenanceFiles) *MaintenanceLease {
	return &MaintenanceLease{scope: r, files: p, claimed: make(chan struct{}), done: make(chan struct{})}
}
func (l *MaintenanceLease) claim(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if l.phase != maintenanceOffered {
		return ErrMaintenanceChanged
	}
	l.phase = maintenanceClaimed
	close(l.claimed)
	return nil
}
func (l *MaintenanceLease) Discard() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.discardLocked()
}
func (l *MaintenanceLease) discardLocked() {
	if l.phase == maintenanceSettled || l.phase == maintenanceDiscarded {
		return
	}
	l.phase = maintenanceDiscarded
	l.files.discard()
	l.files = nil
	l.scope = MaintenanceScope{}
	close(l.done)
}
func (l *MaintenanceLease) discardUnclaimed() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.phase == maintenanceOffered {
		l.discardLocked()
	}
}
func (l *MaintenanceLease) await(prepare context.Context, stop <-chan struct{}) {
	select {
	case <-l.done:
		return
	case <-l.claimed:
	case <-prepare.Done():
		l.discardUnclaimed()
	case <-stop:
		l.Discard()
	}
	// Claim and cancellation can race. A claimed lease is owned by the handoff,
	// so the preparation context is deliberately absent from this wait.
	select {
	case <-l.done:
		return
	case <-stop:
		l.Discard()
		<-l.done
	}
}

func (l *MaintenanceLease) Commit() (MaintenanceOutcome, error) {
	if l == nil {
		return MaintenanceOutcome{}, ErrMaintenanceChanged
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.phase != maintenanceClaimed {
		return MaintenanceOutcome{}, ErrMaintenanceChanged
	}
	r := l.scope
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	if !r.currentLocked() {
		l.files.discard()
		l.files = nil
		l.scope = MaintenanceScope{}
		l.phase = maintenanceSettled
		l.err = ErrMaintenanceChanged
		close(l.done)
		return MaintenanceOutcome{}, ErrMaintenanceChanged
	}
	l.entered = true
	outcome := MaintenanceOutcome{Run: r.store.run, Mode: r.mode, Disk: r.sink != nil, Epoch: r.epoch, Generation: r.generation}
	if r.mode == "all" {
		seen := make(map[uint64]bool, len(r.store.entries))
		for _, e := range r.store.entries {
			seen[e.ID] = true
		}
		for id := range r.store.active {
			seen[id] = true
		}
		outcome.MemoryRecords, outcome.MemoryCleared, outcome.Cut = len(seen), true, r.store.next
		r.store.entries = nil
		r.store.active = make(map[uint64]Entry)
		r.store.cleared = r.store.next
		if r.sink != nil {
			outcome.Epoch = r.sink.epoch.Add(1)
		}
	}
	if l.files != nil {
		outcome.Files, l.err = l.files.commit()
		l.files.discard()
		l.files = nil
	}
	r.store.maintenanceVersion++
	outcome.Version, outcome.Complete = r.store.maintenanceVersion, l.err == nil
	if r.sink != nil {
		previous := r.sink.failure.Load().(string)
		if l.err != nil {
			code := "cleanup-failed"
			if r.mode == "all" {
				code = "clear-failed"
			}
			r.sink.failure.Store(code)
		} else if previous == "cleanup-failed" || previous == "clear-failed" {
			r.sink.failure.Store("")
			outcome.Recovered = true
		}
	}
	l.outcome = outcome
	l.scope = MaintenanceScope{}
	l.phase = maintenanceSettled
	close(l.done)
	outcome.Files = append([]FileEffect(nil), outcome.Files...)
	return outcome, l.err
}

// Called only by the exclusive writer before processing further messages.
func serveMaintenance(request *maintenanceRequest, d *diskSink, owned bool, closeFile func() error) (MaintenanceOutcome, bool, error) {
	respond := func(err error, storageFailure bool) {
		if storageFailure {
			code := "cleanup-failed"
			if request.scope.mode == "all" {
				code = "clear-failed"
			}
			d.failure.Store(code)
		}
		request.reply <- maintenanceReply{err: err}
	}
	if err := request.ctx.Err(); err != nil {
		respond(err, false)
		return MaintenanceOutcome{}, false, nil
	}
	if !owned || !request.scope.Current() {
		respond(ErrMaintenanceChanged, false)
		return MaintenanceOutcome{}, false, nil
	}
	if err := closeFile(); err != nil {
		respond(err, true)
		return MaintenanceOutcome{}, false, err
	}
	files, err := prepareMaintenanceFiles(request.ctx, d.dir, request.scope.policy, request.scope.mode, time.Now())
	if err != nil {
		respond(err, request.ctx.Err() == nil)
		if request.ctx.Err() != nil {
			return MaintenanceOutcome{}, false, nil
		}
		return MaintenanceOutcome{}, false, err
	}
	if !request.scope.Current() {
		files.discard()
		respond(ErrMaintenanceChanged, false)
		return MaintenanceOutcome{}, false, nil
	}
	lease := newMaintenanceLease(request.scope, files)
	request.reply <- maintenanceReply{lease: lease}
	lease.await(request.ctx, d.stop)
	lease.mu.Lock()
	defer lease.mu.Unlock()
	outcome := lease.outcome
	outcome.Files = append([]FileEffect(nil), outcome.Files...)
	if !lease.entered && errors.Is(lease.err, ErrMaintenanceChanged) {
		return outcome, false, nil
	}
	return outcome, lease.entered, lease.err
}
