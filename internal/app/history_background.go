package app

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

type historyEnrichment struct {
	task                        cmdexec.Slot
	index                       *gitread.HistoryIndex
	done, total, attempt, bytes int
	version                     uint64
	started, retry              time.Time
	hidden, complete            bool
	failure                     string
	// Immutable pages of full records, shared with detached table snapshots.
	blocks []map[string]gitread.Commit
}

// The installed index owns its generation before the first frame attaches
// the worker. Observing a result and then drawing it must agree on the ID.
func (p *page) historyBackgroundGeneration() uint64 {
	if p.enrich.index != p.historyIndex {
		return p.enrich.version + 1
	}
	return p.enrich.version
}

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
func (b *historyEnrichment) failed(err error, now time.Time) {
	b.version++
	b.failure = err.Error()
	delays := [...]time.Duration{2, 5, 15}
	if transientHistoryError(err) && b.attempt < len(delays) {
		b.retry = now.Add(delays[b.attempt] * time.Second)
		b.attempt++
	} else {
		b.hidden = false
	}
}
func (b *historyEnrichment) status(s *session, now time.Time, locale ...string) (string, string, string) {
	if b.complete || b.started.IsZero() {
		return "", "", ""
	}
	t := localeText(locale)
	count := fmt.Sprintf(" %d / %d", b.done, b.total)
	switch {
	case s.enrichmentPaused:
		return t("提交信息已暂停") + count, t("继续"), "resume"
	case !b.retry.IsZero():
		return fmt.Sprintf(t("连接中断，%d 秒后重试 (%d/3)"), max(0, int(b.retry.Sub(now).Seconds()+0.99)), b.attempt), t("立即重试"), "retry"
	case b.failure != "":
		return t("提交信息加载失败") + count, t("重试"), "retry"
	default:
		return t("正在补全提交信息") + count, t("暂停"), "pause"
	}
}
func (p *page) backgroundPlan(s *session, args cmdexec.Args) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
	if p.historyFilter().reading {
		err = historyReadNotReady()
		return
	}
	b := &p.enrich
	if s == nil || b.index != p.historyIndex || b.complete || b.started.IsZero() || args.Generation != "" && args.Generation != strconv.FormatUint(b.version, 10) {
		err = fmt.Errorf("原补全任务已变化")
		return
	}
	_, _, mode := b.status(s, time.Now())
	if args.Mode != mode && args.Mode != "hide" && !(args.Mode == "pause" && !b.retry.IsZero()) {
		err = fmt.Errorf("补全状态已变化")
		return
	}
	before = feature.PresentationSummary{Kind: "history-background", Serial: b.version, Value: mode}
	after = before
	after.Serial++
	after.Value = args.Mode
	swap = func() {
		b.version++
		b.hidden = args.Mode == "hide"
		if b.hidden {
			return
		}
		s.enrichmentPaused = args.Mode == "pause"
		if s.enrichmentPaused {
			for _, other := range s.pages.All() {
				other.enrich.task.Stop()
				other.enrich.retry = time.Time{}
				other.enrich.version++
			}
		}
		b.failure = ""
		b.retry = time.Time{}
		b.attempt = 0
	}
	return
}
func (a *App) backgroundRequest(s *session, p *page, mode string) UICommandRequest {
	return UICommandRequest{Version: UICommandSchema, ID: "history.background", Source: "button", Arguments: cmdexec.EncodeArgs(cmdexec.Args{Repository: a.repositoryCommandKey(s), Page: p.id, Mode: mode, Generation: strconv.FormatUint(p.enrich.version, 10)})}
}
func (p *page) stopHistoryWorkers() {
	p.enrich.task.Stop()
	p.scan.task.Stop()
}
func (a *App) advanceHistoryWorkers(c *ui.Context) {
	s, p := a.reconcileHistoryScan()
	if p == nil {
		return
	}
	b := &p.enrich
	idx := p.historyIndex
	if !idx.TotalKnown() || idx.Len() == 0 {
		return
	}
	if b.index != idx {
		b.task.Stop()
		p.historyFindCache = historyFindCache{}
		version, task := p.historyBackgroundGeneration(), cmdexec.Slot{Seq: b.task.Seq}
		*b = historyEnrichment{index: idx, total: idx.Len(), version: version, task: task}
		if !p.more && p.historyStart == 0 && len(p.commits) == idx.Len() {
			b.complete = true
			for _, co := range p.commits {
				if co.SummaryOnly {
					b.complete = false
					break
				}
			}
		}
	}
	if !b.task.Completed && b.task.Err != "" && b.failure == "" && !b.task.Busy {
		b.failed(errors.New(b.task.Err), time.Now())
		b.task.Err = ""
	}
	if b.complete || b.task.Busy {
		return
	}
	now := time.Now()
	if b.started.IsZero() {
		b.started = now
	}
	if s.enrichmentPaused {
		return
	}
	if !b.retry.IsZero() {
		if left := b.retry.Sub(now); left > 0 {
			c.After(min(time.Second, left))
			return
		}
		b.retry = time.Time{}
		b.failure = ""
		b.version++
	}
	if b.failure != "" {
		return
	}
	if p.detailJob.Busy || p.metadataJob.Busy {
		return
	}
	start := b.done
	a.taskRepo(&b.task, p.repo, "history-enrich", func(ctx context.Context) (func(), error) {
		rows, more, err := idx.Read(ctx, start, 512)
		return func() {
			if p.historyIndex != idx || b.index != idx || s.enrichmentPaused {
				return
			}
			if err != nil {
				b.failed(err, time.Now())
				b.task.Err = ""
				return
			}
			block := map[string]gitread.Commit{}
			for _, co := range rows {
				cost := len(co.Message) + len(co.Author) + len(co.OID) + 512
				if cost+b.bytes <= 12<<20 {
					block[co.OID] = co
					b.bytes += cost
				}
			}
			if len(block) > 0 {
				b.blocks = append(b.blocks, block)
				p.historyFindCache = historyFindCache{}
			}
			b.done += len(rows)
			b.attempt = 0
			// Completion retires the controls through backgroundPlan.
			// Reading another block does not supersede a list search.
			b.complete = !more
		}, err
	})
}
func (p *page) fullHistoryRow(co gitread.Commit) gitread.Commit {
	if co.SummaryOnly && p.enrich.index == p.historyIndex {
		for _, block := range p.enrich.blocks {
			if full, ok := block[co.OID]; ok {
				return full
			}
		}
	}
	return co
}
