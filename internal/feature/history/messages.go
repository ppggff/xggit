package history

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyrow"
)

func transientHistoryError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	s := strings.ToLower(err.Error())
	for _, reason := range []string{"permission denied", "authentication failed", "host key verification failed", "invalid path", "not a git repository"} {
		if strings.Contains(s, reason) {
			return false
		}
	}
	for _, reason := range []string{"timeout", "timed out", "connection reset", "connection closed", "broken pipe", "network is unreachable", "connection refused", "temporary failure", "unexpected eof", "connection lost"} {
		if strings.Contains(s, reason) {
			return true
		}
	}
	return false
}
func Retry(err error, attempt int, now time.Time) (time.Time, bool) {
	delays := [...]time.Duration{2, 5, 15}
	if attempt >= 0 && attempt < len(delays) && transientHistoryError(err) {
		return now.Add(delays[attempt] * time.Second), true
	}
	return time.Time{}, false
}

// Messages contains completed message blocks. No task, page or native
// view survives in a block. Old table documents keep their old list.
type Messages struct {
	blocks []map[string]gitread.Commit
	bytes  int
}

func (m Messages) Len() int { return len(m.blocks) }
func (m Messages) Document(doc historyrow.Document, patterns map[string]*regexp.Regexp) historyrow.Document {
	return doc.WithSearch(m.blocks, patterns)
}
func (m Messages) Extended(rows []gitread.Commit) Messages {
	block := map[string]gitread.Commit{}
	for _, co := range rows {
		cost := len(co.Message) + len(co.Author) + len(co.OID) + 512
		if cost+m.bytes <= 12<<20 {
			block[co.OID] = detached(co)
			m.bytes += cost
		}
	}
	if len(block) > 0 {
		m.blocks = append(slices.Clip(m.blocks), block)
	}
	return m
}
func (m Messages) Full(c gitread.Commit) gitread.Commit {
	if c.SummaryOnly {
		for _, block := range m.blocks {
			if full, ok := block[c.OID]; ok {
				return detached(full)
			}
		}
	}
	return c
}
func (m Messages) Metadata(i int, id string) gitread.Commit {
	co := m.blocks[i][id]
	co.Parents = nil
	return co
}
func (m Messages) Index(n int, positions *graph.CommitIndex) []uint8 {
	byRow := make([]uint8, n)
	for i, block := range m.blocks {
		for id := range block {
			if row, ok := positions.Lookup(id); ok && byRow[row] == 0 {
				byRow[row] = uint8(i + 1)
			}
		}
	}
	return byRow
}
func (s State) CompleteMessages(total int) bool {
	if s.more || s.historyStart != 0 || s.Len() != total {
		return false
	}
	for i := range s.commits {
		if s.commits[i].SummaryOnly {
			return false
		}
	}
	return true
}

// MessageBlocks freezes the results of batched reads, including empty
// blocks whose positions may still be referenced by a row index.
func MessageBlocks(blocks []map[string]gitread.Commit) Messages {
	v := Messages{blocks: make([]map[string]gitread.Commit, len(blocks))}
	for i, block := range blocks {
		if block == nil {
			continue
		}
		next := make(map[string]gitread.Commit, len(block))
		for id, co := range block {
			next[id] = detached(co)
			v.bytes += len(co.Message) + len(co.Author) + len(co.OID) + 512
		}
		v.blocks[i] = next
	}
	return v
}

// Background is a snapshot of the live reader used by the view and the
// pause/retry commands. The job and wake-up timer remain with their owner.
type Background struct {
	Generation                uint64
	Current, Complete, Paused bool
	Started, Retry            time.Time
	Failure                   string
	Done, Total, Attempt      int
}

func (b Background) Status(now time.Time, t func(string) string) (string, string, string) {
	if b.Complete || b.Started.IsZero() {
		return "", "", ""
	}

	count := fmt.Sprintf(" %d / %d", b.Done, b.Total)
	switch {
	case b.Paused:
		return t("提交信息已暂停") + count, t("继续"), "resume"
	case !b.Retry.IsZero():
		return fmt.Sprintf(t("连接中断，%d 秒后重试 (%d/3)"), max(0, int(b.Retry.Sub(now).Seconds()+0.99)), b.Attempt), t("立即重试"), "retry"
	case b.Failure != "":
		return t("提交信息加载失败") + count, t("重试"), "retry"
	default:
		return t("正在补全提交信息") + count, t("暂停"), "pause"
	}
}

func (b Background) Change(args BackgroundRequest, now time.Time, text func(string) string) (before, after feature.PresentationSummary, err error) {
	if !b.Current || b.Complete || b.Started.IsZero() || args.Generation != "" && args.Generation != strconv.FormatUint(b.Generation, 10) {
		err = fmt.Errorf("原补全任务已变化")
		return
	}
	_, _, mode := b.Status(now, text)
	if args.Mode != mode && args.Mode != "hide" && !(args.Mode == "pause" && !b.Retry.IsZero()) {
		err = fmt.Errorf("补全状态已变化")
		return
	}
	before = feature.PresentationSummary{Kind: "history-background", Serial: b.Generation, Value: mode}
	after = before
	after.Serial++
	after.Value = args.Mode
	return
}
