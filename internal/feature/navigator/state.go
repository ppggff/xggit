package navigator

import (
	"slices"
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/stdwidgets"
)

// State owns the requested selection. A filtered or unavailable candidate
// can disappear from the visible projection without changing this value.
type State struct {
	open                        bool
	query, category, selectedID string
}
type panelState = State

// Model combines that state with presentation data tied to this run. The
// candidate source knows identity keys only, and cannot call their owners.
type Model[O, P comparable] struct {
	panelState
	commits                                   *commitSource[O, P]
	context                                   O
	source                                    []Candidate[O, P]
	sourceHead                                *Candidate[O, P]
	results                                   []Match[O, P]
	lastQuery, lastCategory                   string
	row, total                                int
	position                                  stdwidgets.ListPosition
	readingVersion, revealSerial, focusSerial uint64
	revealIndex                               int
	focus, dirty, sourceIncludesCommits       bool
	err                                       string
	revision, inputSession                    uint64
}

type SavedPanel struct {
	NavigatorQuery, NavigatorCategory, NavigatorSelection string
	Palette                                               bool
}

func (n State) Save() SavedPanel {
	return SavedPanel{n.query, n.category, n.selectedID, n.open}
}
func Restore(v SavedPanel) State {
	n := State{open: v.Palette, query: v.NavigatorQuery, category: v.NavigatorCategory, selectedID: v.NavigatorSelection}
	if n.category == "" {
		n.category = "全部"
	}
	return n
}

// Restored installs the saved reading. It never requests focus, opens
// a candidate, or records a visit. The owner can arrive asynchronously.
func (n Model[O, P]) Restored(v SavedPanel, owner O) Model[O, P] {
	n.inputSession++
	n.focusSerial++
	n.readingVersion++
	n.focus = false
	n.panelState = Restore(v)
	n.lastQuery, n.lastCategory = n.query, n.category
	n.revision++
	var empty O
	n.context, n.dirty = empty, true
	if n.open {
		n.context = owner
	}
	return n
}
func (n Model[O, P]) Rebound(owner O) Model[O, P] {
	n = n.withoutSource()
	n.context, n.dirty = owner, true
	n.revision++
	return n
}

func (n State) Open() bool                              { return n.open }
func (n Model[O, P]) Context() O                        { return n.context }
func (n State) Query() string                           { return n.query }
func (n State) Category() string                        { return n.category }
func (n State) SelectedID() string                      { return n.selectedID }
func (n Model[O, P]) Row() int                          { return n.row }
func (n Model[O, P]) Total() int                        { return n.total }
func (n Model[O, P]) Position() stdwidgets.ListPosition { return n.position }
func (n Model[O, P]) ReadingVersion() uint64            { return n.readingVersion }
func (n Model[O, P]) RevealSerial() uint64              { return n.revealSerial }
func (n Model[O, P]) FocusSerial() uint64               { return n.focusSerial }
func (n Model[O, P]) RevealIndex() int                  { return n.revealIndex }
func (n Model[O, P]) Focus() bool                       { return n.focus }
func (n Model[O, P]) Dirty() bool                       { return n.dirty }
func (n Model[O, P]) SourceIncludesCommits() bool       { return n.sourceIncludesCommits }
func (n Model[O, P]) Err() string                       { return n.err }
func (n Model[O, P]) Revision() uint64                  { return n.revision }
func (n Model[O, P]) InputSession() uint64              { return n.inputSession }

func (n Model[O, P]) Count() int                      { return len(n.results) }
func (n Model[O, P]) Candidate(i int) Candidate[O, P] { return n.results[i].Item }
func (n Model[O, P]) Match(i int) Match[O, P] {
	v := n.results[i]
	v.Highlight = slices.Clone(v.Highlight)
	return v
}
func (n Model[O, P]) Matches() []Match[O, P] {
	if n.results == nil {
		return nil
	}
	out := make([]Match[O, P], len(n.results))
	for i := range out {
		out[i] = n.Match(i)
	}
	return out
}
func (n Model[O, P]) EffectiveSelection() string {
	if n.row >= 0 && n.row < len(n.results) {
		return n.results[n.row].Item.ID
	}
	return ""
}
func (n Model[O, P]) Summary() feature.PanelSummary { return n.panelState.Summary(n.Count(), n.focus) }
func (n State) Summary(count int, focus bool) feature.PanelSummary {
	return feature.PanelSummary{Panel: "navigator", Visible: n.open, Key: cmdkernel.Key(struct{ Query, Category string }{n.query, n.category}), Category: CategoryID(n.category), Selected: n.selectedID, Count: count, FocusRequested: focus}
}
func (n Model[O, P]) WithOpen(v bool) Model[O, P]         { n.open = v; return n }
func (n Model[O, P]) WithDirty(v bool) Model[O, P]        { n.dirty = v; return n }
func (n Model[O, P]) WithSelection(id string) Model[O, P] { n.selectedID = id; return n }
func (n Model[O, P]) Failed(reason string) Model[O, P]    { n.dirty, n.err = true, reason; return n }
func (n Model[O, P]) Closed() Model[O, P] {
	var empty O
	n.open, n.context = false, empty
	n.revision++
	return n
}
func (n Model[O, P]) Presented(position stdwidgets.ListPosition, focus uint64) Model[O, P] {
	n.position = position
	if focus != 0 && focus == n.focusSerial {
		n.focus = false
	}
	return n
}
func (n Model[O, P]) withoutSource() Model[O, P] {
	n.source, n.results, n.sourceHead, n.commits = nil, nil, nil, nil
	n.sourceIncludesCommits = false
	return n
}
func (n Model[O, P]) Source() Source[O, P] { return Source[O, P]{rows: n.source, commits: n.commits} }
func (n Model[O, P]) HasSourceHead() bool  { return n.sourceHead != nil }
func (n Model[O, P]) WithSource(s Source[O, P], includesCommits bool) Model[O, P] {
	n.source, n.commits = s.rows, s.commits
	n.sourceIncludesCommits = includesCommits
	n.dirty = false
	n.results = nil
	return n
}
func (n Model[O, P]) Capture(load func(bool) Source[O, P]) Model[O, P] {
	query := strings.TrimSpace(n.query)
	needsCommits := !strings.HasPrefix(query, ">") && (query != "" || n.category == "提交")
	if !n.dirty && (!needsCommits || n.sourceIncludesCommits) {
		return n
	}
	return n.WithSource(load(needsCommits), needsCommits)
}

// Presentation changes only derived rows. In particular a temporarily
// missing requested identity is not overwritten by the visual fallback.
func (n Model[O, P]) Presentation(context Context[O], text func(string) string, load func(bool) Source[O, P]) Model[O, P] {
	if !n.open {
		return n.withoutSource()
	}
	selected := n.selectedID
	n = n.Capture(load).Refresh(context, text)
	n.selectedID = selected
	return n
}
func New[O, P comparable](owner O, query, category string) Model[O, P] {
	return Model[O, P]{panelState: State{query: query, category: category}, context: owner, dirty: true}
}
func (n Model[O, P]) Refresh(context Context[O], text func(string) string) Model[O, P] {
	reset := n.query != n.lastQuery || n.category != n.lastCategory
	var head *Candidate[O, P]
	if len(n.source) > 0 {
		head = &n.source[0]
	}
	sourceChanged := head != n.sourceHead
	if !reset && !sourceChanged && n.results != nil {
		return n
	}
	n.sourceHead = head
	n.results, n.total = rankCandidates(n.source, n.commits, n.query, n.category, context, text)
	n.addVersionFilesCandidate(context, text)
	// The previous List's selected key may be absent after filtering. Start
	// fresh so its key restoration cannot override our new best candidate.
	n.position = stdwidgets.ListPosition{}
	n.readingVersion++
	n.lastQuery, n.lastCategory = n.query, n.category
	n.row = -1
	if !reset {
		for i, v := range n.results {
			if v.Item.ID == n.selectedID {
				n.row = i
				break
			}
		}
	}
	if n.row < 0 {
		for i, v := range n.results {
			if v.Item.Disabled == "" && !v.Item.Current {
				n.row = i
				break
			}
		}
		if n.row < 0 && len(n.results) > 0 {
			n.row = 0
		}
		if n.row >= 0 {
			n.revealSerial++
			n.revealIndex = n.row
		}
	}
	if n.row >= 0 {
		n.selectedID = n.results[n.row].Item.ID
	} else {
		n.selectedID = ""
	}
	return n
}

func (n *Model[O, P]) addVersionFilesCandidate(s Context[O], text func(string) string) {
	hash := Hash(n.query)
	if !s.present() || s.Unavailable || hash == "" || n.category != "全部" && n.category != "提交" {
		return
	}
	v := Candidate[O, P]{Kind: "version-files", Title: text("查看此版本的文件…"), Detail: hash, Target: hash, Owner: s.Owner, Common: s.Common, Worktree: s.Worktree}
	v.ID = v.Key("", "")
	// Keep the existing default Enter target and make the alternate action
	// reachable even when the hash matches more than the visible row limit.
	if len(n.results) == VisibleLimit {
		n.results = n.results[:VisibleLimit-1]
	}
	n.results = slices.Insert(n.results, min(1, len(n.results)), Match[O, P]{Item: v})
	n.total++
}

func InputDefaults(v map[string]string, query string, category string) {
	v["query"], v["category"], v["projectionToken"] = query, CategoryID(category), ""
}

// WindowFact is the minimal identity for a companion open or close.
// Full panel projections may include unrelated selection or display data.
func (n Model[O, P]) WindowFact() *feature.PanelSummary {
	return &feature.PanelSummary{Panel: "navigator", Visible: n.Open()}
}
