// Package versions is the window that opens a file as it is in one version: the
// version, its files, and the search among them.
package versions

import (
	"fmt"
	"slices"
	"strings"

	"xggit/internal/cmdkernel"
	"xggit/internal/navigationview"
	"xggit/internal/repopath"
	"xggit/internal/stdwidgets"
)

// The ways to open a file.
const (
	asHistory = "history"
	asBlame   = "blame"
)

var kinds = []string{asHistory, asBlame}

// State is what the window shows. Methods that change something return a copy.
// Its slices are replaced, never written to.
type State struct {
	open    bool
	session uint64 // changes when the window opens, closes or shows another repository
	owner   uint64 // the ID of the repository that it was opened for
	source  Source

	draft                 string // the version as typed
	query, kind, selected string
	revision              string // the commit that the files are of, or were when they were saved

	loaded     bool
	snapshot   string // identifies the candidates
	candidates []candidate
	matches    []match
	matched    struct{ snapshot, query string } // what the matches are of
	total, row int

	epoch     uint64 // changes with everything in the summary
	readEpoch uint64 // changes with what a reading is for
	restoring bool   // the position is of a list that has not been read again
	view      view
}

// view is where the list and the focus are. It is no part of the summary.
type view struct {
	position stdwidgets.ListPosition
	version  uint64 // of the position; a report about an older one is late

	focusQuery, focusRevision bool
	focusSerial               uint64
	revealSerial              uint64
	revealIndex               int
}

func (v view) top() view {
	v.position = stdwidgets.ListPosition{}
	v.version++
	return v
}

func (v view) reveal(row int) view {
	if row >= 0 {
		v.revealSerial++
		v.revealIndex = row
	}
	return v
}

func (v view) focusing(query bool) view {
	v.focusQuery, v.focusRevision = query, !query
	v.focusSerial++
	return v
}

// Saved is the state in the workspace file. What was read is not part of it.
type Saved struct {
	Present, Open                                                            bool
	Position                                                                 stdwidgets.ListPosition
	Common, Worktree, Source, RevisionDraft, Query, Kind, Selected, Revision string
}

func (s State) Save() Saved {
	return Saved{Present: true, Open: s.open, Position: s.view.position, Common: s.source.Common, Worktree: s.source.Worktree, Source: s.source.Catalog, RevisionDraft: s.draft, Query: s.query, Kind: s.kind, Selected: s.selected, Revision: s.revision}
}

// Restore starts a session with a saved state.
func Restore(v Saved) State { return State{}.restored(v) }

// restored takes over what was saved, for a repository that is still to be
// found.
func (s State) restored(v Saved) State {
	n := State{open: v.Open, session: s.session + 1, source: Source{v.Common, v.Worktree, v.Source}, draft: v.RevisionDraft, query: v.Query, kind: asHistory, selected: v.Selected, revision: v.Revision, row: -1, epoch: s.epoch + 1, readEpoch: s.readEpoch + 1, restoring: true}
	n.view = view{position: v.Position, version: s.view.version + 1}
	if v.Kind == asBlame {
		n.kind = asBlame
	}
	return n
}

// resumed continues a restored window for the repository it was open for, or
// closes it when owner is 0.
func (s State) resumed(owner uint64) State {
	s.owner, s.open = owner, s.open && owner != 0
	return s
}

func (s State) Open() bool   { return s.open }
func (s State) Loaded() bool { return s.loaded }

// Epoch changes with everything that a command can change.
func (s State) Epoch() uint64 { return s.epoch }

// SeeksQuery reports whether the search field gets the focus next.
func (s State) SeeksQuery() bool { return s.view.focusQuery }

// WithQueryFocus gives the search field the focus, once nothing covers it.
func (s State) WithQueryFocus() State {
	s.view = s.view.focusing(true)
	return s
}

// Lifetime identifies the text fields of the window. What a field held before
// belongs to another one.
func (s State) Lifetime(run string) string {
	return fmt.Sprintf("%s:version-files:%d:%s:%s:%s", run, s.session, s.source.Common, s.source.Worktree, s.source.Catalog)
}

// FormValues fill the form of a command.
func (s State) FormValues() map[string]string {
	return map[string]string{"revision": s.draft, "query": s.query, "kind": s.kind, "path": s.selected}
}

// Paths are the files that are listed.
func (s State) Paths() []string {
	paths := make([]string, len(s.matches))
	for i, m := range s.matches {
		paths[i] = m.item.path
	}
	return paths
}

// Summary is the window in receipts.
type Summary struct {
	Common        string `json:"repository"`
	Worktree      string `json:"worktree"`
	Source        string `json:"sourceId"`
	RevisionDraft string `json:"revisionDraft"`
	Query         string `json:"query"`
	Kind          string `json:"kind"`
	Selected      string `json:"selectedPath"`
	Revision      string `json:"revision"`
	Snapshot      string `json:"snapshot"`
	Open          bool   `json:"open"`
	Loaded        bool   `json:"loaded"`
	Restoring     bool   `json:"restoring"`
	Count         int    `json:"pathCount"`
	Matched       int    `json:"matchedCount"`
	Row           int    `json:"row"`
	Epoch         uint64 `json:"epoch"`
	ReadEpoch     uint64 `json:"readEpoch"`
}

var WindowFact = cmdkernel.NewFact[Summary](170, "versionFiles")

func (s State) Summary() Summary {
	return Summary{Common: s.source.Common, Worktree: s.source.Worktree, Source: s.source.Catalog, RevisionDraft: s.draft, Query: s.query, Kind: s.kind, Selected: s.selected, Revision: s.revision, Snapshot: s.snapshot, Open: s.open, Loaded: s.loaded, Restoring: s.restoring, Count: len(s.candidates), Matched: s.total, Row: s.row, Epoch: s.epoch, ReadEpoch: s.readEpoch}
}

func (s State) facts(owner cmdkernel.Owner) cmdkernel.Target {
	v := s.Summary()
	return cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{WindowFact.Of(&v)}}
}

// shift is what a change does besides changing the state.
type shift struct {
	fresh  bool // nothing of the last session is left
	stop   bool // the reading ends
	top    bool // the list starts again
	again  bool // the list is drawn anew where it is
	reveal bool // the chosen row is brought into view
	focus  bool // a field gets the focus
}

func (s State) unread() State {
	s.loaded, s.snapshot, s.candidates = false, "", nil
	s.matches, s.matched, s.total, s.row = nil, struct{ snapshot, query string }{}, 0, -1
	return s
}

// searched finds the matches again when they are of something else, and keeps
// the selection if it is among them.
func (s State) searched() State {
	if now := (struct{ snapshot, query string }{s.snapshot, s.query}); s.matches == nil || s.matched != now {
		s.matches, s.total = rank(s.candidates, s.query)
		s.matched = now
	}
	s.row = slices.IndexFunc(s.matches, func(m match) bool { return m.item.path == s.selected })
	if s.row < 0 && len(s.matches) > 0 {
		s.row = 0
	}
	s.selected = ""
	if s.row >= 0 {
		s.selected = s.matches[s.row].item.path
	}
	return s
}

// candidate is the file of that name. When listed is set, it has to be among the
// matches.
func (s State) candidate(name string, listed bool) (candidate, error) {
	if !s.loaded {
		return candidate{}, fmt.Errorf("请重新加载当前版本文件")
	}
	if err := repopath.Validate(name); err != nil {
		return candidate{}, err
	}
	i, found := slices.BinarySearchFunc(s.candidates, name, func(c candidate, p string) int { return strings.Compare(c.path, p) })
	if !found {
		return candidate{}, fmt.Errorf("此版本没有该文件路径")
	}
	if listed && !slices.ContainsFunc(s.matches, func(m match) bool { return m.item.path == name }) {
		return candidate{}, fmt.Errorf("当前候选中没有此路径，请先调整查询")
	}
	return s.candidates[i], nil
}

// opened shows the window for a repository. When it was shown for that one
// before, everything is as it was.
func (s State) opened(owner uint64, source Source, same bool, revision string) (State, shift) {
	v := shift{focus: true}
	if !same {
		v.fresh, v.stop = true, true
		s = State{session: s.session, source: source, draft: revision, row: -1, epoch: s.epoch, readEpoch: s.readEpoch, restoring: s.restoring}
	}
	s.open, s.owner = true, owner
	if s.kind == "" {
		s.kind = asHistory
	}
	return s, v
}

func (s State) closed() (State, shift) {
	v := shift{stop: true, fresh: s.open}
	s.open = false
	return s, v
}

func validDraft(revision string) error {
	if strings.ContainsRune(revision, 0) || len(revision) > 4096 {
		return fmt.Errorf("版本草稿格式无效")
	}
	return nil
}

// drafted types another version. The files of the last one are gone.
func (s State) drafted(revision string, v shift) (State, shift) {
	if revision == s.draft {
		return s, v
	}
	s = s.unread()
	s.revision, s.selected, s.draft = "", "", revision
	v.stop, v.top = true, true
	return s, v
}

func (s State) filtered(query *string) (State, shift) {
	v := shift{reveal: true}
	if query != nil {
		v.top = *query != s.query
		s.query, s.selected = *query, ""
	}
	return s.searched(), v
}

func (s State) choosing(path string) (State, shift, error) {
	if _, err := s.candidate(path, true); err != nil {
		return s, shift{}, err
	}
	s.selected = path
	return s.searched(), shift{top: true}, nil
}

// counted gives the epochs of a change of was. It ends a reading if stops is
// set.
func (s State) counted(was State, v shift, stops bool) State {
	if v.top || v.fresh {
		s.restoring = false
	}
	if v.fresh || stops || s.draft != was.draft {
		s.readEpoch++
	}
	if s.Summary() != was.Summary() {
		s.epoch++
	}
	return s
}

// became installs a change that was prepared from s. Only the view can have
// moved since then.
func (s State) became(next State, v shift) State {
	next.session, next.view = s.session, s.view
	if v.fresh || s.open != next.open || s.owner != next.owner {
		next.session++
	}
	if v.fresh || v.top {
		next.view = next.view.top()
	}
	if v.again {
		next.view.version++
	}
	if v.focus {
		next.view = next.view.focusing(next.loaded)
	}
	if v.reveal {
		next.view = next.view.reveal(next.row)
	}
	return next
}

// reading waits for the files of the version that is typed.
func (s State) reading() (State, error) {
	if strings.TrimSpace(s.draft) == "" || validDraft(s.draft) != nil {
		return State{}, fmt.Errorf("请输入提交、分支或 tag")
	}
	s = s.unread()
	s.revision = ""
	s.epoch++
	s.readEpoch++
	return s, nil
}

// place is what a list showed before it is read again.
type place struct{ revision, selected string }

// holding shows the files that were read. A restored list keeps its position
// when it is the one that was saved.
func (s State) holding(v listing, was place) (State, shift) {
	s.candidates, s.revision, s.snapshot, s.loaded = v.candidates, v.revision, v.key, true
	s = s.searched()
	s.epoch++
	kept := s.restoring && s.revision == was.revision && s.selected == was.selected
	s.restoring = false
	return s, shift{top: !kept, reveal: !kept, again: kept, focus: true}
}

// lost closes the window because its repository is not in front any more, or
// not open, and then its files are dropped too. What was typed stays.
func (s State) lost(gone bool) State {
	s.open = false
	if gone {
		s = s.unread()
		s.owner = 0
	}
	s.session++
	s.epoch++
	s.readEpoch++
	s.view.focusQuery, s.view.focusRevision = false, false
	return s
}

// left closes the window after one of its files has been opened as kind.
func (s State) left(kind string) State {
	s.open, s.kind = false, kind
	s.epoch++
	s.readEpoch++
	s.view.focusQuery, s.view.focusRevision = false, false
	return s
}

// at takes over where the list is. While it is empty after a restart, that is
// not what the user has left.
func (s State) at(r navigationview.Reading) State {
	if r.Valid(s.view.version) && (!s.restoring || s.loaded) {
		s.view.position = r.Position
	}
	return s
}

func (s State) focused(serial uint64) State {
	if serial != 0 && serial == s.view.focusSerial {
		s.view.focusQuery, s.view.focusRevision = false, false
	}
	return s
}
