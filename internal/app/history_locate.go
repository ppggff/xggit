package app

import (
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

// One immutable result for a complete Git traversal, including zero hits.
// IDs stay in Git order. Only the target of a movement needs a display row.
type historyLocateResult struct {
	ids            []string
	members        map[string]struct{}
	excludeMembers bool
	previews       map[string]gitread.Commit
}

func (r *historyLocateResult) position(current string) (index, count int) {
	if current != "" {
		index = slices.Index(r.ids, current) + 1
	}
	return index, len(r.ids)
}

// A read-only view of the page's regular history search. The editor, the
// matching Git result and a requested jump have different lifetimes. In
// particular, an unfinished draft can still display the previous result,
// and a complete hit list can still be loading the body of one target.
type historyLocateState struct {
	*historyLocateConditions
	matches                 *historyLocateResult
	progress                *gitread.HistoryProgress
	status, action, failure string
	generation              uint64
	reading, waitForHits    bool
}

// The same result supplies both the ordered hits and the row highlights.
func (p *page) completeLocate(key string) *historyLocateResult {
	if p.scan.result != nil && !p.scan.stopped && p.scanMatches(key) {
		return p.scan.result
	}
	return nil
}

func (p *page) historyLocate() historyLocateState {
	f := p.historyFind
	l := historyLocateState{historyLocateConditions: p.resolveLocate(f), reading: p.historyFilter().reading}
	if !f.Enabled {
		l.status = "inactive"
		return l
	}
	v := &p.scan
	l.matches, l.generation = p.completeLocate(l.key), v.task.Seq
	switch {
	case l.draftErr != nil:
		l.status = "invalid"
	case l.key == "":
		l.status = "complete"
	case v.canceledFor(l.key):
		l.status = "canceled"
	case !p.scanMatches(l.key):
		l.status = "running"
	case v.problem() != "":
		l.status, l.failure = "failed", v.problem()
	case l.matches == nil || v.task.Busy || v.pending != "" || v.step != "":
		l.status, l.progress = "running", v.progress
	default:
		l.status = "complete"
	}
	if !l.reading {
		switch l.status {
		case "running":
			l.action = "cancel"
			l.waitForHits = p.historyIndex != nil && l.matches == nil
		case "failed", "canceled":
			l.action = "retry"
		}
	}
	return l
}

func (l historyLocateState) incomplete() bool {
	return l.status != "complete" && l.status != "inactive"
}

func (l historyLocateState) checkAction(action string) *feature.Rejection {
	if l.reading {
		return historyReadNotReady()
	}
	if action == "cancel" || action == "retry" {
		if action != l.action {
			return &feature.Rejection{Code: "invalid_arguments", Message: "定位状态已变化"}
		}
		return nil
	}
	switch l.status {
	case "inactive":
		return &feature.Rejection{Code: "locate_disabled", Message: "尚未启用定位"}
	case "invalid":
		return &feature.Rejection{Code: "search_invalid", Message: "请先补全定位表达式"}
	case "canceled":
		return &feature.Rejection{Code: "search_canceled", Message: "定位已取消，请重试或修改定位条件"}
	case "failed":
		return &feature.Rejection{Code: "search_failed", Message: "定位失败，请重试或修改定位条件"}
	}
	return nil
}

func (l historyLocateState) canStep(count int) bool {
	return l.checkAction("step") == nil && (l.waitForHits || count > 0)
}

func (p *page) canStepHistoryFind() bool {
	if p.hasComparisonTable() {
		return len(p.historyFindResults().hits) > 0
	}
	l := p.historyLocate()
	if l.matches != nil {
		return l.canStep(len(l.matches.ids))
	}
	// Only a local list without a Git index can navigate preview hits.
	if p.historyIndex == nil {
		return l.canStep(len(p.historyFindResults().hits))
	}
	return l.canStep(0)
}

// All entry points use this preparation before publication. Rejection must
// leave the previous intent, result and timer intact.
func (p *page) historyLocateAction(args cmdexec.Args, focus navigationFocus, after feature.PresentationSummary) (feature.PresentationSummary, func(), error) {
	if args.Query != nil || args.Kind != "" || args.Regexp != nil || args.Target != "" ||
		args.Direction != "" && args.Mode != "" && args.Mode != "step" {
		return after, nil, &feature.Rejection{Code: "invalid_arguments", Message: "请单独提交定位操作"}
	}
	l := p.historyLocate()
	if err := l.checkAction(args.Mode); err != nil {
		return after, nil, err
	}
	if args.Direction == "" {
		key := l.key
		after.Serial++
		return after, func() {
			p.resetScan()
			if args.Mode == "cancel" {
				p.scan.key, p.scan.stopped = key, true
			}
			p.historyFindIntent++
			p.historyFindRevision++
			p.clearFindReveal()
		}, nil
	}
	move := p.planLocateMove(l, args.Direction)
	if move.step != "" || move.hit.id != "" {
		after.Serial++
		if move.hit.id != "" && move.hit.row >= 0 {
			next := p.historyFind
			next.Current = move.hit.id
			after.Revision, after.Value = next.Current, cmdkernel.Key(next)
		}
	}
	return after, func() {
		p.historyFindIntent++
		p.applyLocateMove(move, focus)
	}, nil
}

// A step either waits for an ordered result or targets an OID in it.
// Always look up the current row: folds can change after the scan finished.
type historyLocateMove struct {
	step string
	hit  listFindHit
	read bool
}

func (p *page) planLocateMove(l historyLocateState, direction string) historyLocateMove {
	if l.waitForHits {
		return historyLocateMove{step: direction}
	}
	hit := listFindHit{row: -1}
	if l.matches != nil {
		index, count := l.matches.position(p.historyFind.Current)
		if offset := listFindOffset(index, count, direction); offset >= 0 {
			hit.id = l.matches.ids[offset]
		}
	} else if p.historyIndex == nil {
		hit = listFindStep(p.historyFindResults().hits, p.historyFind.Current, direction)
	}
	if hit.id != "" {
		if row, ok := historyProjection(p).index.Lookup(hit.id); ok {
			hit.row = row
		} else {
			hit.row = -1
		}
	}
	return historyLocateMove{hit: hit, read: hit.id != "" && l.matches != nil && (hit.row < 0 || p.needsFindPreview(hit.row))}
}

// Called only after command publication or on delivery of its queued step.
// A newer direction replaces a pending target, never the reader selection.
func (p *page) applyLocateMove(move historyLocateMove, focus navigationFocus) {
	if move.step != "" {
		p.ensureLocateScan(p.resolveLocate(p.historyFind))
		p.scan.step, p.scan.moveFocus = move.step, focus
	} else if hit := move.hit; hit.id != "" {
		p.dropLocateMove()
		if move.read {
			p.scan.pending, p.scan.moveFocus = hit.id, focus
		}
		if hit.row >= 0 {
			p.revealFindHit(hit.id, hit.row)
			return
		}
	}
	p.clearFindReveal()
}

func (p *page) clearFindReveal() {
	if p.historyFindReveal != 0 && p.historyFindReveal == p.historyRevealSerial {
		p.historyRevealIndex = -1
		p.historyFindReveal = 0
	}
}
