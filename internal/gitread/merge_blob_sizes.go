package gitread

import (
	"bytes"
	"context"
	"io"
	"strings"
	"sync/atomic"
)

// The first explicit modification opened while a large list is being counted
// can use an already started local cat-file. Warm the tree with the known first
// path, then read metadata for the two sides of exactly one selected file.
type mergeBlobSizes struct {
	repo          *Repo
	comparison    Comparison
	configuration string
	request       chan string
	claimed       atomic.Bool
	read          *mergeFileRead
}

// Delay the finite, immutable batch input until the file command fixes its
// literal targets. Cancellation releases the stdin copier even without a click.
type mergeBlobInput struct {
	ctx     context.Context
	request <-chan string
	data    *strings.Reader
}

func (s *mergeBlobInput) Read(p []byte) (int, error) {
	if s.data == nil {
		select {
		case input := <-s.request:
			s.data = strings.NewReader(input)
		case <-s.ctx.Done():
			return 0, s.ctx.Err()
		}
	}
	return s.data.Read(p)
}

func startMergeBlobSizes(ctx, owner context.Context, r *Repo, c Comparison, config, firstPath string) *mergeBlobSizes {
	s := &mergeBlobSizes{repo: r, comparison: c, configuration: config, request: make(chan string, 1)}
	s.read = startMergeFileRead(ctx, owner, func(work context.Context) ([]File, error) {
		q := gitQuery{Dir: r.Path, Operation: "cat-file", Args: []string{"cat-file", "-Z", diffBlobInfoFormat}, Limit: 64 << 10}
		work, cancel := queryContext(work, q)
		defer cancel()
		q.Input = io.MultiReader(
			strings.NewReader(c.New+":"+firstPath+"\x00"),
			&mergeBlobInput{ctx: work, request: s.request},
		)
		res := runQuery(r.WithOriginalObjects(r.Context(work)), q)
		if res.Err != nil {
			return nil, res.Err
		}
		rows := bytes.Split(res.Output, []byte{0})
		if len(rows) != 4 || len(rows[3]) != 0 {
			return nil, nil
		}
		a, okA := parseDiffBlobInfo(rows[1])
		b, okB := parseDiffBlobInfo(rows[2])
		if !okA || !okB {
			return nil, nil
		}
		return []File{a, b}, nil
	})
	return s
}

// DiffBlobHint carries no page or command publication authority. A cache read
// that observes live replacement objects must use Git's normal resolution.
type DiffBlobHint struct {
	source *mergeBlobSizes
	path   string
}

func (m *MergeChanges) BlobHint(r *Repo, c Comparison, f File) DiffBlobHint {
	if m == nil || f.Status != "M" || f.OldPath != f.Path {
		return DiffBlobHint{}
	}
	m.mu.Lock()
	s := m.blobs
	m.mu.Unlock()
	if s == nil || s.repo != r || s.comparison != c || s.claimed.Load() {
		return DiffBlobHint{}
	}
	return DiffBlobHint{s, f.Path}
}
func (h DiffBlobHint) Sizes(ctx context.Context, r *Repo, c Comparison, f File, rev string) (File, int64, bool) {
	s := h.source
	if s == nil || r != s.repo || s.comparison != c || f.Path != h.path || f.OldPath != f.Path || f.Status != "M" || validPath(f.Path) != nil || BindingFromContext(ctx).Info().ConfigurationID != s.configuration {
		return File{}, 0, false
	}
	dir, pinned := ctx.Value(originalObjectsKey{}).(string)
	if !pinned || dir != r.Path || (rev != c.Old && rev != c.New) || ctx.Err() != nil {
		return File{}, 0, false
	}
	select {
	case <-s.read.done:
		return File{}, 0, false
	default:
	}
	if !s.claimed.CompareAndSwap(false, true) {
		return File{}, 0, false
	}
	s.request <- c.Old + ":" + f.Path + "\x00" + c.New + ":" + f.Path + "\x00"
	files, err := s.read.wait(ctx)
	if err != nil || len(files) != 2 {
		return File{}, 0, false
	}
	if rev == c.Old {
		return files[0], files[1].Size, true
	}
	return files[1], files[0].Size, true
}
