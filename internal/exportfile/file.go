// Package exportfile writes a file completely before it takes its place, so
// that an attempt that fails or is given up leaves nothing behind.
package exportfile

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

// File is complete, and waits next to its destination.
type File struct {
	Destination string
	Bytes       int64
	Key         string // SHA-256 of the content
	temporary   string
}

// Unused checks a destination that is to be written without asking: nobody has
// agreed to replace a file that is there. No destination is fine.
func Unused(path string) error {
	if path == "" {
		return nil
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("导出路径须为绝对路径")
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("导出文件已存在，请使用保存对话框确认替换")
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Prepare writes everything that write produces. Its writer takes nothing more
// once ctx is done.
func Prepare(ctx context.Context, destination string, write func(context.Context, io.Writer) error) (_ *File, err error) {
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(filepath.Dir(destination), ".xggit-export-*")
	if err != nil {
		return nil, err
	}
	p := &File{temporary: f.Name(), Destination: destination}
	defer func() {
		_ = f.Close()
		if err != nil {
			p.Discard()
		}
	}()
	hash := sha256.New()
	counter := &countingWriter{out: io.MultiWriter(f, hash)}
	w := bufio.NewWriterSize(counter, 64<<10)
	if err = write(ctx, contextWriter{ctx, w}); err != nil {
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
	p.Bytes, p.Key = counter.n, fmt.Sprintf("%x", hash.Sum(nil))
	return p, nil
}

// Install puts the file in its place. An exclusive one never replaces another:
// linking is atomic and fails even when that has just appeared.
func (p *File) Install(exclusive bool) error {
	if exclusive {
		return os.Link(p.temporary, p.Destination)
	}
	return os.Rename(p.temporary, p.Destination)
}

// Discard removes what has not been installed by renaming.
func (p *File) Discard() {
	if p != nil {
		_ = os.Remove(p.temporary)
	}
}

// Handoff passes a file from the goroutine that has written it to the one that
// installs it. Giving up can come before the file or after it; either way the
// handoff removes a file that nobody takes.
type Handoff struct {
	mu     sync.Mutex
	closed bool
	file   *File
}

func (h *Handoff) Put(p *File) error {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		p.Discard()
		return context.Canceled
	}
	h.file = p
	h.mu.Unlock()
	return nil
}

func (h *Handoff) Take() *File {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.file
	h.file = nil
	return p
}

func (h *Handoff) Discard() {
	h.mu.Lock()
	h.closed = true
	p := h.file
	h.file = nil
	h.mu.Unlock()
	p.Discard()
}

type countingWriter struct {
	out io.Writer
	n   int64
}

func (w *countingWriter) Write(p []byte) (int, error) {
	n, err := w.out.Write(p)
	w.n += int64(n)
	return n, err
}

// contextWriter writes in pieces, so that it can stop between them.
type contextWriter struct {
	ctx context.Context
	out io.Writer
}

func (w contextWriter) Write(p []byte) (int, error) {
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
