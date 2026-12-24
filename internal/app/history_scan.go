package app

import (
	"context"
	"errors"
	"maps"
	"regexp"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

type historyScan struct {
	result                      *historyLocateResult
	message                     *regexp.Regexp
	progress                    *gitread.HistoryProgress
	task                        cmdexec.Slot
	index                       *gitread.HistoryIndex
	moveFocus                   navigationFocus
	key, failure, pending, step string
	stopped                     bool
	due                         time.Time
}

// A single text predicate can preview a range while Git is running. Whole
// date fields and compound expressions need the actual membership first.
func deferLocateHighlights(terms []gitread.HistoryTerm) bool {
	return len(terms) > 1 || len(terms) == 1 && terms[0].Kind == "日期范围"
}

// MatchTerms emits a subsequence of scope in traversal order. Keep the
// smaller side of that partition, so even a near-universal match needs
// very few entries. OIDs remain valid across folds and window extensions.
func locateMembership(ctx context.Context, scope, hits []string) (map[string]struct{}, bool, error) {
	if len(hits) == len(scope) && len(scope) != 0 {
		return nil, false, ctx.Err()
	}
	exclude := len(hits) > len(scope)-len(hits)
	ids := hits
	if exclude {
		ids = scope
	}
	set := make(map[string]struct{}, min(len(hits), len(scope)-len(hits)))
	next := 0
	for i, id := range ids {
		if i%4096 == 0 && ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		if exclude && next < len(hits) && hits[next] == id {
			next++
			continue
		}
		set[id] = struct{}{}
	}
	return set, exclude, ctx.Err()
}

// A user cancellation belongs to the page and locate terms, independently
// of the index used for a particular read. Results still require that index.
func (v *historyScan) canceledFor(key string) bool {
	return v.stopped && v.key == key && key != ""
}

func (v *historyScan) problem() string {
	if v.failure != "" {
		return v.failure
	}
	return v.task.Err
}

func (p *page) scanMatches(key string) bool {
	return p.scan.index == p.historyIndex && p.scan.key == key && key != ""
}

func (p *page) ownsLocateScan(key string) bool {
	return p.historyFind.Enabled && p.scanMatches(key) && p.resolveLocate(p.historyFind).key == key
}

// Preserve a cancellation for the same terms, even if a draft temporarily
// hides it. Results, queued steps and retries never survive a new read.
func (p *page) invalidateLocateIndex() {
	if !p.scan.stopped || !p.historyFind.Enabled || !p.scan.canceledFor(p.resolveLocate(p.historyFind).key) {
		p.resetScan()
	}
}

func (p *page) resetScan() {
	p.scan.task.Stop()
	p.scan = historyScan{task: cmdexec.Slot{Seq: p.scan.task.Seq}}
}

// Bind a queued direction to exactly one query and index. Replacing either
// discards the old move even if the page was restored without a find command.
func (p *page) ensureLocateScan(q *historyLocateConditions) {
	if p.scanMatches(q.key) {
		return
	}
	p.resetScan()
	p.scan.index, p.scan.key = p.historyIndex, q.key
	p.scan.message = p.cachedHistoryHighlights(q.key, q.terms)["subject"]
	p.scan.due = time.Now().Add(140 * time.Millisecond)
}

func (p *page) dropLocateMove() {
	v := &p.scan
	if v.pending != "" && v.task.Busy {
		// Retire the target read before forgetting its identity. The
		// underlying scan may still finish for highlighting.
		v.task.Stop()
	}
	v.step, v.pending, v.moveFocus = "", "", navigationFocus{}
}

// A wake belongs to the active window, never to copied page snapshots.
// Only the owner thread touches the scan, including after a timer fires.
type historyScanWake struct {
	page       *page
	generation uint64
	timer      *time.Timer
}

func (a *App) stopHistoryWake() {
	if w := a.historyWake; w != nil {
		w.timer.Stop()
		a.historyWake = nil
	}
}

func (a *App) scheduleHistoryWake(p *page, wait time.Duration) {
	// Restore can replace the query or index without issuing a find command.
	// Check the generation after advanceHistoryScan has reset the scan.
	if w := a.historyWake; w != nil && w.page == p && w.generation == p.scan.task.Seq {
		return
	}
	a.stopHistoryWake()
	post := a.uiPost
	if post == nil {
		post = a.win.Update
	}
	w := &historyScanWake{page: p, generation: p.scan.task.Seq}
	a.historyWake = w
	w.timer = time.AfterFunc(wait, func() {
		post(func() {
			// Stop may race a callback already enqueued on the main thread.
			if a.historyWake != w {
				return
			}
			a.historyWake = nil
			if s := a.current(); s != nil && s.current() == p && p.scan.task.Seq == w.generation {
				a.reconcileHistoryScan()
			}
		})
	})
}

// Mutations, task delivery, the debounce timer and frames all use one
// scheduler. Only the frame caller proceeds to optional background enrichment.
func (a *App) reconcileHistoryScan() (*session, *page) {
	if a.commands.active != nil {
		return nil, nil
	}
	s := a.current()
	if a.closing || a.win == nil && a.uiPost == nil || s == nil || s.repo == nil || s.unavailable != nil {
		a.stopHistoryWake()
		return nil, nil
	}
	p := s.current()
	if p == nil || !hasHistory(p) || p.repo == nil || p.primaryJob.Busy || p.historyIndex == nil || p.hasComparisonTable() || p.restoreUnfinished() {
		a.stopHistoryWake()
		return nil, nil
	}
	if w := a.historyWake; w != nil && w.page != p {
		a.stopHistoryWake()
	}
	if a.advanceHistoryScan(p) {
		return nil, nil
	}
	a.stopHistoryWake()
	return s, p
}

func (a *App) advanceHistoryScan(p *page) bool {
	f := p.historyFind
	v := &p.scan
	if !f.Enabled || f.Query == "" && f.Pinned == "" {
		if v.key != "" {
			p.resetScan()
		}
		return false
	}
	resolved := p.resolveLocate(f)
	terms, key := resolved.terms, resolved.key
	if key == "" {
		if v.key != "" {
			p.resetScan()
		}
		return false
	}
	if v.canceledFor(key) {
		return false
	}
	idx := p.historyIndex
	p.ensureLocateScan(resolved)
	if resolved.draftErr != nil || v.moveFocus != (navigationFocus{}) && v.moveFocus != a.navigationFocus() {
		p.dropLocateMove()
	}
	if v.task.Busy {
		return true
	}
	if v.problem() != "" {
		p.dropLocateMove()
		return false
	}
	if v.pending != "" {
		a.readFindTarget(p, v.pending)
		return true
	}
	if v.result != nil {
		return false
	}
	if wait := v.due.Sub(time.Now()); wait > 0 {
		a.scheduleHistoryWake(p, wait)
		return true
	}
	a.stopHistoryWake()
	repo, q := p.repo, cloneUIQuery(p.query)
	progress := gitread.NewHistoryProgress(len(terms))
	v.progress = progress
	// Keep viewport reads bounded. A subsequent jump requests its own body,
	// including when background enrichment is paused or has reached its budget.
	candidates := p.findPreviewCandidates()
	a.taskRepo(&v.task, repo, "history-find", func(ctx context.Context) (func(), error) {
		full, err := idx.Resolve(ctx, repo, q)
		var ids []string
		var members map[string]struct{}
		var excludeMembers bool
		if err == nil {
			scope := full.IDs()
			ids, err = repo.MatchTerms(progress.WithContext(ctx), q, scope, terms)
			if err == nil {
				members, excludeMembers, err = locateMembership(ctx, scope, ids)
			}
		}
		var previews map[string]gitread.Commit
		if err == nil && len(candidates) > 0 {
			var wanted []string
			for i, id := range ids {
				if i%4096 == 0 && ctx.Err() != nil {
					return nil, ctx.Err()
				}
				if _, ok := candidates[id]; ok {
					wanted = append(wanted, id)
				}
				if len(wanted) == len(candidates) || len(wanted) == maxFindPreviews {
					break
				}
			}
			if len(wanted) > 0 {
				// Optional viewport previews must not discard completed search results.
				// The explicit target read below reports failures to the user.
				if rows, e := repo.CommitObjects(ctx, wanted); e == nil {
					previews = make(map[string]gitread.Commit, len(rows))
					for _, co := range rows {
						previews[co.OID] = co
					}
				}
			}
		}
		return func() {
			if !p.ownsLocateScan(key) {
				return
			}
			if err != nil {
				v.failure = err.Error()
				return
			}
			v.result = &historyLocateResult{ids: ids, members: members, excludeMembers: excludeMembers, previews: previews}
			p.historyFindRevision++
			step, focus := v.step, v.moveFocus
			v.step, v.moveFocus = "", navigationFocus{}
			locate := p.historyLocate()
			if locate.checkAction("step") != nil {
				return
			}
			if step != "" && focus == a.navigationFocus() {
				p.applyLocateMove(p.planLocateMove(locate, step), focus)
				return
			}
			if id := p.historyFind.Current; id != "" && v.pending == "" {
				if row, ok := historyProjection(p).index.Lookup(id); ok && p.needsFindPreview(row) {
					if index, _ := v.result.position(id); index > 0 {
						v.pending = id
					}
				}
			}
		}, err
	})
	return true
}

func (p *page) revealFindHit(id string, row int) {
	p.historyFind.Current = id
	p.historyFindRevision++
	p.revealHistoryRow(row, ui.Center)
	p.historyFindReveal = p.historyRevealSerial
}

const maxFindPreviews = 8

func (p *page) needsFindPreview(row int) bool {
	if p.scan.message == nil || row < 0 || row >= len(p.graph.Rows) {
		return false
	}
	co := *p.graph.Rows[row].Commit
	if result := p.scan.result; result != nil {
		if _, ok := result.previews[co.OID]; ok {
			return false
		}
	}
	return co.SummaryOnly && !p.scan.message.MatchString(co.Subject()) && p.fullHistoryRow(co).SummaryOnly
}
func (p *page) findPreviewCandidates() map[string]struct{} {
	if p.scan.message == nil {
		return nil
	}
	var targets map[string]struct{}
	first := min(len(p.graph.Rows), max(0, p.historyPosition.Row))
	for i := first; i < min(len(p.graph.Rows), first+32); i++ {
		if p.needsFindPreview(i) {
			if targets == nil {
				targets = map[string]struct{}{}
			}
			targets[p.graph.Rows[i].Commit.OID] = struct{}{}
		}
	}
	return targets
}

// A summary row already in the graph needs just one object, never another
// traversal or a replacement graph. Older snapshots keep their own map.
func (a *App) readFindPreview(p *page, id string) {
	v := &p.scan
	key, repo := v.key, p.repo
	focus := v.moveFocus
	a.taskRepo(&v.task, repo, "history-find-preview", func(ctx context.Context) (func(), error) {
		rows, err := repo.CommitObjects(ctx, []string{id})
		if err == nil && (len(rows) != 1 || rows[0].OID != id) {
			err = errors.New("定位目标信息已变化")
		}
		return func() {
			if !p.ownsLocateScan(key) || v.pending != id || p.historyFind.Current != id || v.result == nil {
				return
			}
			v.pending = ""
			if focus != (navigationFocus{}) && focus != a.navigationFocus() {
				v.task.Err = ""
				return
			}
			if err != nil {
				v.failure = err.Error()
				return
			}
			next := *v.result
			next.previews = map[string]gitread.Commit{}
			if len(v.result.previews) < maxFindPreviews {
				maps.Copy(next.previews, v.result.previews)
			}
			next.previews[id] = rows[0]
			v.result = &next
		}, err
	})
}

// Expand only folds that hide this hit. A jump outside the window grows
// the existing range, preserving selection and the installed detail.
func (a *App) readFindTarget(p *page, id string) {
	if row, visible := historyProjection(p).index.Lookup(id); visible {
		if p.historyFind.Current != id {
			p.revealFindHit(id, row)
		}
		if p.needsFindPreview(row) {
			a.readFindPreview(p, id)
		} else {
			p.dropLocateMove()
		}
		return
	}
	v := &p.scan
	idx, repo, q := p.historyIndex, p.repo, cloneUIQuery(p.query)
	key := v.key
	original := historyProjectionToken(p)
	focus := a.navigationFocus()
	folds := maps.Clone(p.folds)
	commits := p.commits
	start := p.historyStart
	a.taskRepo(&v.task, repo, "history-find-target", func(ctx context.Context) (func(), error) {
		full, err := idx.Resolve(ctx, repo, q)
		var result historyread.WindowResult
		if err == nil {
			pos := full.Position(id)
			if pos < 0 {
				err = errors.New("定位目标已离开历史范围")
			} else {
				end := max(start+len(commits), pos+1)
				start = min(start, pos)
				result, err = historyread.ReadFindWindow(ctx, full, start, end, id, folds, commits)
			}
		}
		return func() {
			if !p.ownsLocateScan(key) || v.pending != id {
				return
			}
			if focus != a.navigationFocus() {
				v.pending, v.task.Err = "", ""
				return
			}
			if original != historyProjectionToken(p) {
				v.pending = ""
				v.failure = "历史已变化，请重新定位"
				return
			}
			v.pending = ""
			if err != nil {
				v.failure = err.Error()
				return
			}
			p.commits, p.graph, p.canFold, p.folds = result.Commits, result.Graph, result.Foldable, folds
			p.historyStart, p.more, p.historyIndex = start, result.More, full
			v.index = full
			positions := historyProjection(p).index
			p.row = -1
			if i, ok := positions.Lookup(p.commit.OID); ok {
				p.row = i
				p.hiddenGraphCursor = ""
			}
			if row, ok := positions.Lookup(id); ok {
				p.historyReadingVersion++
				p.revealFindHit(id, row)
			} else {
				v.failure = "定位目标已离开历史范围"
			}
		}, err
	})
}
