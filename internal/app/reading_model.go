package app

import (
	"path"
	"strings"

	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// The session owns the live selection. During inspection the original target
// lives in the checkpoint, and only this live selection follows the clicked row.
type readingSession struct {
	readtarget.ReadingTarget
	comparisonInspection               *comparisonInspection
	comparisonEndpoints                [2]gitread.Commit
	commit                             gitread.Commit
	file                               gitread.File
	currentPath, sourceRev, sourcePath string
	mode, preview                      int
}

func (s *savedPage) target() readtarget.ReadingTarget {
	return readtarget.ReadingTarget{Comparison: s.Comparison, Scope: s.Scope, SinglePath: s.SinglePath, Side: s.Side}
}
func saveTarget(s *savedPage, v readtarget.ReadingTarget) {
	s.Comparison, s.Scope, s.SinglePath, s.Side = v.Comparison, v.Scope, v.SinglePath, v.Side
}
func (s *readingSession) persistentTarget() readtarget.ReadingTarget {
	if view := s.comparisonInspection; view != nil {
		return view.saved.target()
	}
	return s.ReadingTarget
}

// The file shown in a diff may have a different name from the selected row.
type displayedTarget struct {
	kind, commit, old, new, scope, path, version, side string
	listPath                                           string // The change row, including on the pre-rename side.
}

func (p *page) displayedReading() displayedTarget {
	return p.readingOnSide("")
}

// A selection or mark may refer to the opposite side of the displayed diff.
// Resolve its path and revision together without moving the live cursor.
func (p *page) readingOnSide(side string) displayedTarget {
	d := displayedTarget{kind: "commit", commit: p.commit.OID, old: p.Comparison.Old, new: p.Comparison.New, scope: p.Scope, listPath: p.currentPath}
	switch {
	case p.preview == 1 && p.hasSource():
		d.kind, d.path, d.version = "source", p.sourcePath, p.sourceRev
	case p.hasDiff():
		if side == "" {
			side = "new"
			if p.fileBodyReadingValue().Diff.OldActive {
				side = "old"
			}
		}
		if side != "new" && side != "old" {
			return displayedTarget{}
		}
		d.kind, d.side = "diff", side
		d.version, d.path = automationDiffSource(p, side == "old")
	case p.currentPath != "":
		d.kind, d.path = "file", p.currentPath
	}
	return d
}

func targetNavigation(t readtarget.ReadingTarget) *navPageTarget {
	c := t.Comparison
	if c.Old == "" && (c.New == "" || t.SinglePath == "") {
		return nil
	}
	v := &navPageTarget{Kind: pagekind.Compare, Comparison: &c, Scope: t.Scope, Path: t.SinglePath}
	if t.SinglePath != "" {
		v.Side = t.Side
	}
	return v
}

func (p *page) navigationTarget() readtarget.ReadingTarget {
	t := p.persistentTarget()
	if t.Comparison.Old == "" && t.SinglePath == "" {
		t.SinglePath = p.currentPath
		if t.SinglePath == "" && len(p.files) == 1 {
			t.SinglePath = p.files[0].Path
		}
	}
	return t
}

// readingKey is the single in-memory equivalence relation. The serialized
// locator is deliberately unchanged; older checkpoints can spell a file
// as either {New: revision} or {Old: revision, New: revision}.
type readingKey struct {
	common, worktree string
	kind             pagekind.Kind
	locator, path    string
}

func keyForReading(common, worktree string, kind pagekind.Kind, locator, path string, value *navPageTarget) readingKey {
	if kind == pagekind.Compare && path != "" && value != nil && value.Comparison != nil {
		c := *value.Comparison
		if c.Old == c.New && c.Fixed() {
			normalized := *value
			c.Old = ""
			normalized.Comparison = &c
			locator, _ = pageTargetKey(&normalized)
		} else if target, live := (readtarget.ReadingTarget{Comparison: c, Scope: value.Scope}).HeadScopedTarget(); live {
			normalized := *value
			normalized.Comparison, normalized.Scope = &target.Comparison, target.Scope
			locator, _ = pageTargetKey(&normalized)
		}
	}
	return readingKey{common, worktree, kind, locator, path}
}

func (p *page) readingKey() readingKey {
	id := pageIdentityFor(p)
	return keyForReading(p.repo.Identity(), p.repo.Path, p.kind, id.key, id.path, id.target)
}
func (v navVisit) readingKey() readingKey {
	return keyForReading(v.Common, v.Worktree, v.PageKind, v.Target, v.Path, v.PageTarget)
}
func (k readingKey) matches(p *page) bool {
	if k.locator == "" || p == nil || p.repo == nil || k.kind != p.kind || k.common != p.repo.Identity() || k.worktree != p.repo.Path {
		return false
	}
	if saved := pendingPageTarget(p); saved != nil && saved.Path != "" && saved.Path != p.repo.Location() {
		return false
	}
	return k == p.readingKey()
}
func preferReader(s *session, best, p *page) bool {
	return best == nil || p == s.current() || best != s.current() && readingPending(best) && !readingPending(p)
}

// Both explicit navigation and receipt-driven recents need the same virtual
// target for a history selection. It never becomes an installed page.
func (a *App) comparisonVisitPage(p *page) *page {
	if p.kind == pagekind.Compare {
		return p
	}
	t := readtarget.ReadingTarget{Comparison: p.persistentTarget().Comparison}
	return &page{kind: pagekind.Compare, repo: p.repo, readingSession: readingSession{ReadingTarget: t}, title: a.short(t.Comparison.Old) + " ↔ " + a.short(t.Comparison.New)}
}

// Move the scope with the ordered pair before any asynchronous read starts.
// The eventual change record remains authoritative for legacy checkpoints.
func (p *page) configureReading(next readingConfigurationSummary, swap bool) {
	t := p.ReadingTarget
	t.Comparison, t.Scope = next.Comparison, next.Scope
	if swap && t.SinglePath != "" && p.file.Path == t.SinglePath && p.file.OldPath != "" && strings.HasPrefix(p.file.Status, "R") {
		t.SinglePath = p.file.OldPath
	}
	p.installTarget(t)
}
func (p *page) installTarget(next readtarget.ReadingTarget) {
	if p.SinglePath != "" && next.SinglePath != "" && p.title == path.Base(p.SinglePath) {
		p.title = path.Base(next.SinglePath)
	}
	p.ReadingTarget = next
}

func (v *visit) restoreTarget(saved *savedPage) {
	v.commit.OID, v.ReadingTarget, v.parent = saved.Commit, saved.target(), saved.Parent
}

func (s *readingSession) inspectComparison(view *comparisonInspection) {
	// The previous scope is already in view.saved. A commit row owns its
	// own change list, not the file restriction of the comparison underneath.
	s.comparisonInspection = view
	s.SinglePath = ""
}
