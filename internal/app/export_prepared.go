package app

import (
	"bufio"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

// Workers prepare a complete sibling file. Only the owner thread may install
// it, so cancellation and the final filesystem change have one serial order.
type preparedExport struct {
	temporary, destination string
	bytes                  int64
	key                    string
}

// An explicit path has no overwrite confirmation. Linking the prepared sibling
// is atomic and fails even when another file appeared after admission.
func (p *preparedExport) install(exclusive bool) error {
	if exclusive {
		return os.Link(p.temporary, p.destination)
	}
	return os.Rename(p.temporary, p.destination)
}

func (p *preparedExport) discard() {
	if p != nil {
		_ = os.Remove(p.temporary)
	}
}

// Terminal cancellation may precede or follow worker preparation. This handoff
// owns the temporary file even when completeTask discards its late callback.
type exportHandoff struct {
	mu     sync.Mutex
	closed bool
	file   *preparedExport
}

func (h *exportHandoff) put(p *preparedExport) error {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		p.discard()
		return context.Canceled
	}
	h.file = p
	h.mu.Unlock()
	return nil
}
func (h *exportHandoff) take() *preparedExport {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.file
	h.file = nil
	return p
}
func (h *exportHandoff) discard() {
	h.mu.Lock()
	h.closed = true
	p := h.file
	h.file = nil
	h.mu.Unlock()
	p.discard()
}

type exportCountingWriter struct {
	out io.Writer
	n   int64
}

func (w *exportCountingWriter) Write(p []byte) (int, error) {
	n, err := w.out.Write(p)
	w.n += int64(n)
	return n, err
}
func prepareExport(ctx context.Context, destination string, produce func(context.Context, io.Writer) error) (_ *preparedExport, err error) {
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(filepath.Dir(destination), ".xggit-export-*")
	if err != nil {
		return nil, err
	}
	p := &preparedExport{temporary: f.Name(), destination: destination}
	defer func() {
		_ = f.Close()
		if err != nil {
			p.discard()
		}
	}()
	hash := sha256.New()
	counter := &exportCountingWriter{out: io.MultiWriter(f, hash)}
	w := bufio.NewWriterSize(contextExportWriter{ctx, counter}, 64<<10)
	if err = produce(ctx, w); err != nil {
		return nil, err
	}
	if err = w.Flush(); err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err = f.Sync(); err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	p.bytes, p.key = counter.n, fmt.Sprintf("%x", hash.Sum(nil))
	return p, nil
}

type contextExportWriter struct {
	ctx context.Context
	out io.Writer
}

func (w contextExportWriter) Write(p []byte) (int, error) {
	total := 0
	for len(p) > 0 {
		if err := w.ctx.Err(); err != nil {
			return total, err
		}
		chunk := p[:min(len(p), 64<<10)]
		n, err := w.out.Write(chunk)
		total += n
		if err != nil {
			return total, err
		}
		if n != len(chunk) {
			return total, io.ErrShortWrite
		}
		p = p[n:]
	}
	return total, w.ctx.Err()
}
