package gitread

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
)

// Only this shape has identical parents in a grep walk and a direct object read.
func (q Query) MessageTraversal() bool {
	return q.Kind == "提交信息" && q.Text != "" && q.Path == "" && q.Since == "" && q.Until == "" && !q.Follow && len(q.Filters) == 0 && len(q.Exact) == 0
}
func (h *HistoryIndex) TotalKnown() bool { return h != nil && !h.prefixOnly }
func (h *HistoryIndex) ExtendsPrefix(prefix *HistoryIndex) bool {
	return h.TotalKnown() && prefix != nil && prefix.prefixOnly && len(h.ids) >= len(prefix.ids) && slices.Equal(h.ids[:len(prefix.ids)], prefix.ids)
}

// Resolve obtains the complete traversal for commands such as locate, continue
// and export that can be invoked while a message prefix is already visible.
func (h *HistoryIndex) Resolve(ctx context.Context, r *Repo, q Query) (*HistoryIndex, error) {
	if h.TotalKnown() && h.Matches(r, q) {
		return h, nil
	}
	full, err := r.HistoryIndex(ctx, q)
	if err != nil {
		return nil, err
	}
	if h != nil && h.prefixOnly && h.Matches(r, q) && (!full.ExtendsPrefix(h) || h.query.MessageTraversal() && r.MessageHistoryStamp(ctx) != h.prefixStamp) {
		return nil, errors.New("提交搜索来源已变化，请重新搜索")
	}
	return full, nil
}

// A prefix reads one extra match as a sentinel. The full walk produces an exact
// ID index in Git order and bounds retained commit bodies by the usual auto limit.
func (r *Repo) MessageHistory(ctx context.Context, q Query, prefixStamp string, autoLimit int) ([]Commit, *HistoryIndex, error) {
	if !q.MessageTraversal() || q.Skip != 0 || r.Endpoint.Host != "" {
		return nil, nil, errors.New("需要本地提交信息搜索")
	}
	prefix := prefixStamp != ""
	ctx = r.Context(ctx)
	h := r.newHistoryIndex(ctx, q)
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if len(q.Tips) == 0 {
		return nil, h, nil
	}
	batch := q.Limit
	if batch <= 0 || batch > 1000 {
		batch = 200
	}
	q.Limit = batch + 1
	args, err := historyArgs(q, historyRecordFormat, prefix)
	if err != nil {
		return nil, nil, err
	}
	var records []Commit
	err = streamHistoryCommand(ctx, r.Path, args, nil, func(out io.Reader) error {
		return scanHistoryCommits(out, nil, func(c Commit) {
			c.Shallow = h.shallow[c.OID]
			h.ids = append(h.ids, c.OID)
			if prefix {
				if len(records) < batch {
					records = append(records, c)
				}
				return
			}
			if autoLimit >= 0 && len(h.ids) > autoLimit && len(records) > batch {
				records = slices.Clone(records[:batch])
			}
			if len(records) < batch || autoLimit < 0 || len(h.ids) <= autoLimit {
				records = append(records, c)
			}
		})
	})
	if err != nil {
		return nil, nil, err
	}
	h.prefixOnly = prefix && len(h.ids) > batch
	if h.prefixOnly {
		h.prefixStamp = prefixStamp
	}
	return records, h, nil
}

// Used only when the old cursor falls outside the prefix. Git decides whether a
// complete traversal is needed to preserve that selection, including regex and encoding.
func (r *Repo) MessageMatchesCommit(ctx context.Context, q Query, id string) (bool, error) {
	if !q.MessageTraversal() || !validOID(id) {
		return false, errors.New("提交搜索光标无效")
	}
	q.Tips = []string{id}
	args, err := historyArgs(q, "%H", false)
	if err != nil {
		return false, err
	}
	args = append([]string{"log", "--no-walk=unsorted"}, args[1:]...)
	v, err := run(r.Context(ctx), r.Path, 256, args...)
	return len(v) > 0, err
}
func (r *Repo) MessageHistoryStamp(ctx context.Context) string {
	refs := r.BranchHistoryStamp(ctx)
	if refs == "" {
		return ""
	}
	config, err := r.effectiveConfigDigest(r.Context(ctx))
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%s:%x", refs, config)
}
