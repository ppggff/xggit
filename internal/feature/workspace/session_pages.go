package workspace

import (
	"slices"
	"xggit/internal/gitread"
)

// CapturePages preserves tab order and sorts the additional worktrees.
// The main worktree already appears in the open tabs.
func CapturePages[P, S any](at func(int) P, count int, work map[string]P, main string, snapshot func(P) S) (pages, others []S) {
	if count > 0 {
		pages = make([]S, 0, count)
	}
	for i := range count {
		pages = append(pages, snapshot(at(i)))
	}
	paths := make([]string, 0, len(work))
	for path := range work {
		if path != main {
			paths = append(paths, path)
		}
	}
	slices.Sort(paths)
	if len(paths) > 0 {
		others = make([]S, 0, len(paths))
	}
	for _, path := range paths {
		others = append(others, snapshot(work[path]))
	}
	return pages, others
}

type PageRole struct {
	Path string
	Main bool
}

// RestorePages keeps the first tab as the main history. Old worktree
// records use their saved kind. Creation still precedes path validation.
func RestorePages[P, S any](records, others []S, main string, role func(S) PageRole, restore func(S, bool) P) ([]P, map[string]P) {
	if len(records) == 0 {
		return nil, nil
	}
	pages := make([]P, len(records))
	for i, v := range records {
		pages[i] = restore(v, i == 0)
	}
	work := map[string]P{}
	for _, v := range others {
		info := role(v)
		p := restore(v, info.Main)
		if key := gitread.Placeholder(info.Path).Path; key != "" && key != main {
			work[key] = p
		}
	}
	return pages, work
}
func (s State[S]) CheckpointRepository(active string) string {
	if s.Active() != "" {
		return s.Active()
	}
	return active
}

// PageCapture keeps an installed reading during the interval between
// repository, history and file completions. Only the matching set of
// pending fields is allowed to augment the chosen base.
type PageCapture[L, S, W any] struct{ Waiting, Ready Table[L, S, W] }

func (c *PageCapture[L, S, W]) Snapshot(p *L, waiting *S, current func(*L) S) (out S) {
	if waiting != nil {
		out = *waiting
		c.Waiting.Capture(p, &out)
	} else {
		out = current(p)
		c.Ready.Capture(p, &out)
	}
	return
}

// LivePages identifies records whose observer viewport is transient.
// The normal detached wire copy intentionally omits this flag.
type LivePages[P, C any] struct {
	Pages, WorkPages, Visits []P
	Undo, Redo               []C
}

func (dst LivePages[P, C]) KeepViewports(src LivePages[P, C], closed func(*C) *P, flag func(*P) *bool) {
	copyFlag := func(d, s *P) { *flag(d) = *flag(s) }
	pages := func(d, s []P) {
		for i := range s {
			copyFlag(&d[i], &s[i])
		}
	}
	stack := func(d, s []C) {
		for i := range s {
			if p := closed(&s[i]); p != nil {
				copyFlag(closed(&d[i]), p)
			}
		}
	}
	pages(dst.Pages, src.Pages)
	pages(dst.WorkPages, src.WorkPages)
	pages(dst.Visits, src.Visits)
	stack(dst.Undo, src.Undo)
	stack(dst.Redo, src.Redo)
}

// CaptureReading captures the comparison hidden under an inspected
// commit first. A refresh and a saved session use this same rule.
func (t Table[L, S, W]) CaptureReading(live *L, covered func(*L) (S, bool)) *S {
	out := new(S)
	if v, ok := covered(live); ok {
		*out = v
	} else {
		t.Capture(live, out)
	}
	return out
}
