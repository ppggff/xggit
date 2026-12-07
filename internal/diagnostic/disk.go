package diagnostic

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"
	"xggit/internal/filelock"
)

const FileLimit = 1 << 20
const FileCount = 3

var filenames = []string{"read-2.jsonl", "read-1.jsonl", "read-current.jsonl"}

type DiskStatus struct {
	Enabled bool
	Saving  bool
	Failure string
	Dropped uint64
}
type archiveResult struct {
	Entries []Entry
	Failure string
}
type diskMessage struct {
	maintenance *maintenanceRequest
	ctx         context.Context
	entry       Entry
	epoch       uint64
	generation  uint64
	cost        int64
	reply       chan archiveResult
}
type diskSink struct {
	dir         string
	queue       chan diskMessage
	stop        chan struct{}
	done        chan struct{}
	epoch       atomic.Uint64
	dropped     atomic.Uint64
	failure     atomic.Value
	config      atomic.Value
	generation  atomic.Uint64
	queuedBytes atomic.Int64
}

func (d *diskSink) offer(m diskMessage) {
	if m.entry.ID != 0 {
		m.cost = int64(512 + detailSize(m.entry.Detail))
		if d.queuedBytes.Add(m.cost) > DetailBudget {
			d.queuedBytes.Add(-m.cost)

			d.dropped.Add(1)
			return
		}
	}
	select {
	case d.queue <- m:
	default:
		d.queuedBytes.Add(-m.cost)
		d.dropped.Add(1)
	}
}
func (s *Store) StartDisk(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if dir == "" || s.sink != nil {
		return
	}
	d := &diskSink{dir: dir, queue: make(chan diskMessage, 1024), stop: make(chan struct{}), done: make(chan struct{})}
	d.failure.Store("")
	d.config.Store(s.config)
	s.sink = d
	go d.writeLoop()
}
func (s *Store) Status() DiskStatus {
	s.mu.Lock()
	d := s.sink
	s.mu.Unlock()
	if d == nil {
		return DiskStatus{}
	}
	failure := d.failure.Load().(string)
	cfg := Defaults()
	if v := d.config.Load(); v != nil {
		cfg = v.(Config)
	}
	return DiskStatus{Enabled: failure == "", Saving: cfg.Save, Failure: failure, Dropped: d.dropped.Load()}
}
func (s *Store) Archive(ctx context.Context) ([]Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	d := s.sink
	s.mu.Unlock()
	return requestArchive(ctx, d)
}

// A frozen reader requests its original disk owner directly; closing/reopening
// the same Store must never retarget an accepted read to a different sink.
func requestArchive(ctx context.Context, d *diskSink) ([]Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if d == nil {
		return nil, nil
	}
	reply := make(chan archiveResult, 1)
	select {
	case d.queue <- diskMessage{reply: reply, ctx: ctx}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-d.done:
		return nil, errors.New("diagnostic storage closed")
	}
	select {
	case result := <-reply:
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if result.Failure != "" {
			return result.Entries, errors.New(result.Failure)
		}
		return result.Entries, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-d.done:
		return nil, errors.New("diagnostic storage closed")
	}
}

// Close drains queued records after marking known running tasks as shutdown.
// A slow filesystem cannot hold the app's shutdown indefinitely.
func (s *Store) Close(ctx context.Context) bool {
	s.mu.Lock()
	d := s.sink
	if d == nil {
		s.mu.Unlock()
		return true
	}
	for id, e := range s.active {
		e.Result = "shutdown"
		e.Duration = time.Since(e.Started)
		s.emitLocked(e)
		for i := range s.entries {
			if s.entries[i].ID == id {
				s.entries[i] = e
				break
			}
		}
	}
	s.active = make(map[uint64]Entry)
	s.sink = nil
	close(d.stop)
	s.mu.Unlock()
	select {
	case <-d.done:
		return true
	case <-ctx.Done():
		return false
	}
}
func regular(path string) error {
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return errors.New("not a regular log file")
	}
	return nil
}
func (d *diskSink) writeLoop() {
	defer close(d.done)
	var file *os.File
	var size int64
	var epoch uint64
	cfg := d.config.Load().(Config)
	lastClean := time.Time{}
	failed := false
	closeFile := func() error {
		var err error
		if file != nil {
			err = file.Sync()
			closed := file.Close()
			if err == nil {
				err = closed
			}
			file = nil
		}
		return err
	}
	defer closeFile()
	fail := func(code string) { d.failure.Store(code); failed = true; closeFile() }
	if err := os.MkdirAll(d.dir, 0700); err != nil {
		fail("storage-unavailable")
	}
	owned := false
	if !failed {
		path := filepath.Join(d.dir, ".writer.lock")
		if regular(path) != nil {
			fail("storage-unavailable")
		} else {
			lock, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
			if err != nil {
				fail("storage-unavailable")
			} else if filelock.TryLock(lock) != nil {
				lock.Close()
				fail("storage-in-use")
			} else {
				owned = true
				defer lock.Close()
			}
		}
	}

	open := func() bool {
		path := filepath.Join(d.dir, "read-current.jsonl")
		if regular(path) != nil {
			fail("storage-unavailable")
			return false
		}
		var err error
		file, err = os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
		if err != nil {
			fail("write-failed")
			return false
		}
		if err = file.Chmod(0600); err != nil {
			fail("write-failed")
			return false
		}
		st, err := file.Stat()
		if err != nil {
			fail("write-failed")
			return false
		}
		size = st.Size()
		return true
	}
	handle := func(m diskMessage) {
		d.queuedBytes.Add(-m.cost)
		if m.maintenance != nil {
			outcome, entered, err := serveMaintenance(m.maintenance, d, owned, closeFile)
			if entered {
				epoch = outcome.Epoch
				cfg = m.maintenance.scope.policy
				lastClean = time.Now()
				if outcome.Recovered {
					failed = false
				}
			}
			if err != nil {
				if m.maintenance.scope.mode == "all" {
					fail("clear-failed")
				} else {
					fail("cleanup-failed")
				}
			}
			return
		}
		if m.reply != nil && m.ctx != nil && m.ctx.Err() != nil {
			m.reply <- archiveResult{}
			return
		}
		latest := d.config.Load().(Config)
		if owned && (latest != cfg || time.Since(lastClean) > time.Hour) {
			closeFile()
			cfg = latest
			lastClean = time.Now()
			if err := applyRetentionPolicy(d.dir, cfg, lastClean); err != nil {
				fail("cleanup-failed")
			}
		} else {
			cfg = latest
		}

		if m.reply != nil {
			if !owned {
				m.reply <- archiveResult{Failure: d.failure.Load().(string)}
				return
			}
			ctx := m.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			entries, err := readArchiveContext(ctx, d.dir, cfg)
			result := archiveResult{Entries: entries}
			if err != nil {
				result.Failure = "archive-read-failed"
			} else if failure := d.failure.Load().(string); failure == "clear-failed" || failure == "cleanup-failed" {
				// Reading surviving files is not evidence that deletion succeeded.
				// Surface maintenance failures to subsequent readers too.
				result.Failure = failure
			}
			m.reply <- result
			return
		}
		if m.entry.ID == 0 || m.epoch != epoch || m.generation != d.generation.Load() || failed || !cfg.Save || !cfg.permits(m.entry) {
			return
		}
		b, err := json.Marshal(m.entry)
		if err != nil {
			return
		}
		b = append(b, '\n')
		if len(b) > cfg.FileBytes() {
			m.entry.Detail = &Detail{Omitted: "rotation-size-limit"}
			b, _ = json.Marshal(m.entry)
			b = append(b, '\n')
		}

		if file == nil && !open() {
			return
		}
		if size+int64(len(b)) > int64(cfg.FileBytes()) {
			closeFile()
			names := logFilenames(cfg.Files)
			if err := os.Remove(filepath.Join(d.dir, names[0])); err != nil && !os.IsNotExist(err) {
				fail("rotation-failed")
				return
			}
			for i := 1; i < len(names); i++ {
				if err := os.Rename(filepath.Join(d.dir, names[i]), filepath.Join(d.dir, names[i-1])); err != nil && !os.IsNotExist(err) {
					fail("rotation-failed")
					return
				}
			}
			size = 0
			if !open() {
				return
			}
		}
		n, err := file.Write(b)
		size += int64(n)
		if err != nil || n != len(b) {
			fail("write-failed")
		}
	}
	for {
		select {
		case m := <-d.queue:
			handle(m)
		case <-d.stop:
			for {
				select {
				case m := <-d.queue:
					handle(m)
				default:
					return
				}
			}
		}
	}
}
func validEntry(e Entry) bool {
	if detailSize(e.Detail) > (4<<20) || e.Detail != nil && len(e.Detail.Args) > 4096 {
		return false
	}
	if len(e.Run) != 24 || e.ID == 0 || e.Started.IsZero() || e.Duration < 0 || !operations[e.Operation] || !validResult(e.Result) || (e.Kind != "app" && e.Kind != "git") {
		return false
	}
	for _, ch := range e.Run {
		if !strings.ContainsRune("0123456789abcdef", ch) {
			return false
		}
	}
	if e.Repository == "app" {
		return true
	}
	if !strings.HasPrefix(e.Repository, "repo-") || len(e.Repository) > 26 {
		return false
	}
	for _, ch := range strings.TrimPrefix(e.Repository, "repo-") {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return len(e.Repository) > 5
}
func readArchive(dir string) ([]Entry, error) { return readArchiveConfig(dir, Defaults()) }
func readArchiveConfig(dir string, cfg Config) ([]Entry, error) {
	return readArchiveContext(context.Background(), dir, cfg)
}
func readArchiveContext(ctx context.Context, dir string, cfg Config) ([]Entry, error) {
	records := make(map[string]Entry)
	var firstErr error
	for _, name := range logFilenames(cfg.Files) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		path := filepath.Join(dir, name)
		if err := regular(path); err != nil {
			firstErr = err
			continue
		}
		f, err := os.Open(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			firstErr = err
			continue
		}
		// Read at most the bounded tail if an old/manual file exceeds our size limit.
		st, err := f.Stat()
		if err != nil {
			f.Close()
			firstErr = err
			continue
		}
		if st.Size() > int64(cfg.FileBytes()) {
			_, _ = f.Seek(st.Size()-int64(cfg.FileBytes()), io.SeekStart)
		}
		scan := bufio.NewScanner(io.LimitReader(f, int64(cfg.FileBytes())))
		scan.Buffer(make([]byte, 4096), 8<<20)
		for scan.Scan() {
			if err := ctx.Err(); err != nil {
				f.Close()
				return nil, err
			}
			var e Entry
			if json.Unmarshal(scan.Bytes(), &e) != nil || !validEntry(e) || cfg.Days > 0 && e.Started.Before(time.Now().AddDate(0, 0, -cfg.Days)) {
				continue
			}
			records[fmt.Sprintf("%s/%d", e.Run, e.ID)] = e
		}
		if err := scan.Err(); err != nil {
			firstErr = err
		}
		f.Close()
	}
	entries := make([]Entry, 0, len(records))
	for _, e := range records {
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Started.Equal(entries[j].Started) {
			return entries[i].ID < entries[j].ID
		}
		return entries[i].Started.Before(entries[j].Started)
	})
	return entries, firstErr
}
