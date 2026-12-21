package gitread

import (
	"context"
	"io"
	"slices"
)

// Each predicate reads the same immutable list. A zero batch size keeps
// the single command used for already loaded history and date fallbacks.
type historyIDList struct {
	ids       []string
	batchSize int
}

func (l historyIDList) stream(ctx context.Context, path string, args []string, parse func(io.Reader) error) error {
	if len(l.ids) == 0 {
		return ctx.Err()
	}
	size := l.batchSize
	if size == 0 {
		size = len(l.ids)
	}
	for ids := range slices.Chunk(l.ids, size) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := streamHistoryCommand(ctx, path, args, &historyIDReader{ids: ids}, parse); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// Each log --stdin invocation has its own cursor. Read from immutable
// names in Git order (or just the missing slots) without joining a
// traversal into one large string per command.
type historyIDReader struct {
	ids         []string
	positions   []int
	row, offset int
}

func (r *historyIDReader) Read(p []byte) (int, error) {
	count := len(r.ids)
	if r.positions != nil {
		count = len(r.positions)
	}
	if r.row >= count {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && r.row < count {
		slot := r.row
		if r.positions != nil {
			slot = r.positions[r.row]
		}
		id := r.ids[slot]
		copied := copy(p[n:], id[r.offset:])
		n += copied
		if n == len(p) {
			// A full buffer can end immediately before the newline.
			r.offset += copied
			break
		}
		p[n] = '\n'
		n++
		r.row++
		r.offset = 0
	}
	return n, nil
}
