// Package sessionstate persists UI checkpoints independently of preferences.
package sessionstate

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"xggit/internal/durablefile"
	"xggit/internal/filelock"
)

const MaxBytes = 32 << 20

type request struct {
	seq      uint64
	data     []byte
	onResult func(error)
}
type Store struct {
	mu                   sync.Mutex
	diskMu               sync.Mutex
	released             bool
	pairedRemovalPending bool
	seq, written         uint64
	path                 string
	lock                 *os.File
	queue                chan request
	done                 chan struct{}
	closed               bool
	err                  error
	hash                 [32]byte
	hashValid            bool
}

func Open(dir string) (*Store, []byte, error) {
	s := &Store{path: filepath.Join(dir, "session.json"), queue: make(chan request, 1), done: make(chan struct{})}
	if err := durablefile.MkdirAll(dir); err != nil {
		return nil, nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "session.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, nil, err
	}
	err = filelock.TryLock(f)
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	s.lock = f
	var data []byte
	fRead, err := os.Open(s.path)
	if err == nil {
		data, err = readCheckpoint(fRead, MaxBytes)
		fRead.Close()
		if len(data) > MaxBytes {
			err = errors.New("session checkpoint too large")
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err != nil {
		s.lock.Close()
		return nil, nil, err
	}
	go s.run()
	return s, data, nil
}

// Pre-size from the opened file, but enforce the byte limit on the actual
// read. Leave room to detect EOF without doubling a full buffer. A stale
// size, missing metadata or a non-regular file must not truncate the input.
func readCheckpoint(f *os.File, limit int64) ([]byte, error) {
	input := io.LimitReader(f, limit+1)
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return io.ReadAll(input)
	}
	var out bytes.Buffer
	out.Grow(int(min(info.Size(), limit+1)) + bytes.MinRead)
	_, err = out.ReadFrom(input)
	return out.Bytes(), err
}

func (s *Store) next(data []byte) (request, error) {
	if len(data) > MaxBytes {
		return request{}, errors.New("session checkpoint too large")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return request{}, errors.New("session store closed")
	}
	s.seq++
	return request{seq: s.seq, data: data}, nil
}

// Submit copies the snapshot before returning. onResult observes a queued write on
// the store worker and must return without waiting for the caller.
func (s *Store) Submit(data []byte, onResult func(error)) error {
	req, err := s.next(data)
	if err != nil {
		return err
	}
	req.data = append([]byte(nil), data...)
	return s.enqueue(req, onResult)
}

// SubmitOwned is like Submit but takes ownership of a freshly encoded
// snapshot. The caller must not modify or reuse its backing array.
func (s *Store) SubmitOwned(data []byte, onResult func(error)) error {
	req, err := s.next(data)
	if err != nil {
		return err
	}
	return s.enqueue(req, onResult)
}

func (s *Store) enqueue(req request, onResult func(error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("session store closed")
	}
	if req.seq < s.seq {
		return nil
	}
	select {
	case <-s.queue:
	default:
	}
	req.onResult = onResult
	s.queue <- req
	return nil
}

// Save borrows data only until the synchronous write returns.
func (s *Store) Save(data []byte) error {
	req, err := s.next(data)
	if err != nil {
		return err
	}
	return s.write(req)
}
func (s *Store) write(req request) error {
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	s.mu.Lock()
	if s.released {
		s.mu.Unlock()
		return errors.New("session store closed")
	}
	if req.seq <= s.written {
		s.mu.Unlock()
		return nil
	}
	hash := sha256.Sum256(req.data)
	if s.hashValid && hash == s.hash {
		s.written = req.seq
		s.err = nil
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()
	err := durablefile.Write(s.path, "", req.data)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
	if err == nil {
		s.written = req.seq
		s.hash = hash
		s.hashValid = true
	} else if _, uncertain := err.(*durablefile.RenameSyncError); uncertain {
		s.hashValid = false
	}
	return err
}
func (s *Store) run() {
	defer close(s.done)
	for req := range s.queue {
		err := s.write(req)
		if req.onResult != nil {
			req.onResult(err)
		}
	}
}
func (s *Store) Error() error { s.mu.Lock(); defer s.mu.Unlock(); return s.err }
func (s *Store) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	close(s.queue)
	s.mu.Unlock()
	<-s.done
	s.diskMu.Lock()
	s.mu.Lock()
	s.released = true
	s.mu.Unlock()
	// All writes have drained. Explicitly release ownership even if a newly
	// forked subprocess still holds the inherited open description until exec.
	if err := filelock.Unlock(s.lock); err != nil {
		s.mu.Lock()
		s.err = err
		s.mu.Unlock()
	}
	s.lock.Close()
	s.diskMu.Unlock()
}

func (s *Store) Persisted() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.written > 0 }
