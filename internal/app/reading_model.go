package app

import (
	"path"
	"strings"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// readingTarget is the value owned by a reading session. The repository and
// worktree belong to its page. An empty singlePath means an unrestricted list.
// A target never contains a cursor, a loaded document or a transient filter.
type readingTarget struct {
	comparison        gitread.Comparison
	scope, singlePath string
	side              int
}

// The direct file read also supports legacy single-version targets with no
// old endpoint. A scoped target must resolve its file from Git's change list.
func (t readingTarget) standaloneWorktreeFile(path string) bool {
	c := t.comparison
	return path != "" && t.scope == "" && c.Scope == "" && c.New == "WORKTREE" && (c.Old == "" || c.Old == c.New)
}

// The scope determines the logical comparison. The exact HEAD is supplied by
// the completed read and is independent of the identity of the tab or visit.
func (t readingTarget) headScopedTarget() (readingTarget, bool) {
	scope := t.scope
	if scope == "" {
		scope = t.comparison.Scope
	}
	switch scope {
	case "staged":
		t.comparison.New = "INDEX"
	case "all":
		t.comparison.New = "WORKTREE"
	default:
		return t, false
	}
	t.comparison.Old, t.comparison.Scope, t.scope = "", scope, scope
	return t, true
}

func (t readingTarget) sameHeadScopedTarget(other readingTarget) bool {
	a, aLive := t.headScopedTarget()
	b, bLive := other.headScopedTarget()
	return aLive && bLive && a == b
}

// The session owns the live selection. During inspection the original target
// lives in the checkpoint, and only this live selection follows the clicked row.
type readingSession struct {
	readingTarget
	comparisonInspection               *comparisonInspection
	comparisonEndpoints                [2]gitread.Commit
	commit                             gitread.Commit
	file                               gitread.File
	currentPath, sourceRev, sourcePath string
	mode, preview                      int
}

func (s *savedPage) target() readingTarget {
	return readingTarget{comparison: s.Comparison, scope: s.Scope, singlePath: s.SinglePath, side: s.Side}
}
func (v readingTarget) save(s *savedPage) {
	s.Comparison, s.Scope, s.SinglePath, s.Side = v.comparison, v.scope, v.singlePath, v.side
}
func (s *readingSession) persistentTarget() readingTarget {
	if view := s.comparisonInspection; view != nil {
		return view.saved.target()
	}
	return s.readingTarget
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
	d := displayedTarget{kind: "commit", commit: p.commit.OID, old: p.comparison.Old, new: p.comparison.New, scope: p.scope, listPath: p.currentPath}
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

func (t readingTarget) navigation() *navPageTarget {
	c := t.comparison
	if c.Old == "" && (c.New == "" || t.singlePath == "") {
		return nil
	}
	v := &navPageTarget{Kind: "compare", Comparison: &c, Scope: t.scope, Path: t.singlePath}
	if t.singlePath != "" {
		v.Side = t.side
	}
	return v
}

func (p *page) navigationTarget() readingTarget {
	t := p.persistentTarget()
	if t.comparison.Old == "" && t.singlePath == "" {
		t.singlePath = p.currentPath
		if t.singlePath == "" && len(p.files) == 1 {
			t.singlePath = p.files[0].Path
		}
	}
	return t
}

// readingKey is the single in-memory equivalence relation. The serialized
// locator is deliberately unchanged; older checkpoints can spell a file
// as either {New: revision} or {Old: revision, New: revision}.
type readingKey struct {
	common, worktree, kind, locator, path string
}

func keyForReading(common, worktree, kind, locator, path string, value *navPageTarget) readingKey {
	if kind == "compare" && path != "" && value != nil && value.Comparison != nil {
		c := *value.Comparison
		if c.Old == c.New && c.Fixed() {
			normalized := *value
			c.Old = ""
			normalized.Comparison = &c
			locator, _ = pageTargetKey(&normalized)
		} else if target, live := (readingTarget{comparison: c, scope: value.Scope}).headScopedTarget(); live {
			normalized := *value
			normalized.Comparison, normalized.Scope = &target.comparison, target.scope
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
	if p.kind == "compare" {
		return p
	}
	t := readingTarget{comparison: p.persistentTarget().comparison}
	return &page{kind: "compare", repo: p.repo, readingSession: readingSession{readingTarget: t}, title: a.short(t.comparison.Old) + " ↔ " + a.short(t.comparison.New)}
}

// Move the scope with the ordered pair before any asynchronous read starts.
// The eventual change record remains authoritative for legacy checkpoints.
func (p *page) configureReading(next cmdkernel.ReadingConfiguration, swap bool) {
	t := p.readingTarget
	t.comparison, t.scope = next.Comparison, next.Scope
	if swap && t.singlePath != "" && p.file.Path == t.singlePath && p.file.OldPath != "" && strings.HasPrefix(p.file.Status, "R") {
		t.singlePath = p.file.OldPath
	}
	p.installTarget(t)
}
func (p *page) installTarget(next readingTarget) {
	if p.singlePath != "" && next.singlePath != "" && p.title == path.Base(p.singlePath) {
		p.title = path.Base(next.singlePath)
	}
	p.readingTarget = next
}

func (v *visit) restoreTarget(saved *savedPage) {
	v.commit.OID, v.readingTarget, v.parent = saved.Commit, saved.target(), saved.Parent
}

func (s *readingSession) inspectComparison(view *comparisonInspection) {
	// The previous scope is already in view.saved. A commit row owns its
	// own change list, not the file restriction of the comparison underneath.
	s.comparisonInspection = view
	s.singlePath = ""
}
