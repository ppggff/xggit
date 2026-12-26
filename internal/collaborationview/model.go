package collaborationview

import (
	"encoding/json"
	"maps"
	"math"
	"reflect"
	"slices"
	"unicode/utf8"
	"xggit/internal/collaboration"
	"xggit/internal/viewui"

	"github.com/egoist/mygo/ui"
)

type TodoSearchMatch struct {
	Title, Tag, Number, Excerpt []viewui.TextRange
	Snippet                     string
}

type Model struct {
	TodayMillis                                    int64
	NoRowHover                                     bool
	Labels                                         map[string]string `json:",omitempty"`
	LocateMode                                     bool
	LocateQuery, LocateTarget                      string
	LocateIndex, LocateCount                       int
	LocateReveal                                   uint64
	SearchMatches                                  map[string]TodoSearchMatch
	MatchBackground, MatchText                     ui.Color
	WorkingHistory                                 bool
	WorkingLocationRevision                        uint64
	WorkingOrigins                                 map[string]string
	HistoryOpen                                    bool
	HistoryPending                                 int
	HistoryCount                                   int
	History                                        []HistoricalThread
	VirtualDiscussion                              bool
	DiscussionGeneration                           uint64
	DiscussionReading                              collaboration.DiscussionPosition
	Recovered                                      bool
	RecoveryCurrent, RecoveryLabel                 string
	Entries                                        []collaboration.Entry
	SelectedEntry                                  *collaboration.Entry
	Tag, Branch, FilterNotice, PanelKey, ScrollKey string
	References                                     []string
	Split                                          float32
	Expanded                                       bool

	Collapsed                                                                                map[string]bool
	SelectedTodo                                                                             *collaboration.Todo
	TodoReferences                                                                           []TodoReference
	ReferenceChoices                                                                         []ReferenceChoice
	Scroll, ListScroll                                                                       float32
	NewTarget, EditorLabel                                                                   string
	Unsaved, Conflict, LocationUnavailable                                                   bool
	Scene, Repository, Page, Error, Selected, Thread, Query, Filter, Editing, Label, Publish string
	Compact, DetailsHidden                                                                   bool
	TodoTitles                                                                               map[string]string
	Todos                                                                                    []collaboration.Todo
	Threads                                                                                  []collaboration.Thread
	Comments                                                                                 []collaboration.Comment
	Drafts                                                                                   []collaboration.Draft
	MentionAuthors                                                                           []MentionAuthor
	Draft                                                                                    collaboration.Request
}

// HeaderOnly is for the whole-page discussion, not inline annotations.
func (m Model) HeaderOnly() bool {
	return m.Compact && m.Error == "" && m.Publish == "" && !m.Recovered && !m.HistoryOpen &&
		len(m.Threads) == 0 && len(m.Comments) == 0 && len(m.TodoReferences) == 0 && m.SelectedEntry == nil
}

// WindowedThreshold is the comment count from which rows are drawn on demand.
const WindowedThreshold = 128

// FitsContent lets a short discussion take only the height it needs. A long
// one keeps a fixed viewport for its virtual rows.
func (m Model) FitsContent() bool {
	return m.Compact && (!m.VirtualDiscussion || m.DiscussionReading.RowKey == "" && len(m.Comments) < WindowedThreshold)
}

func (m Model) Text(key string) string {
	if value := m.Labels[key]; value != "" {
		return value
	}
	return key
}

func (m Model) CommentAuthor(comment collaboration.Comment) string {
	actor := comment.Actor
	if actor.Kind == "user" && actor.ID == "local-user" && actor.Name == "你" {
		return m.Text("你")
	}
	return actor.Name
}

type ReferenceChoice struct {
	ID, Title string
	Number    uint64
}
type TodoReference struct {
	ID, Title, Note, Status, Excerpt string
	Number, TargetNumber, SourceMark uint64
}

type ReferenceEdit struct {
	Action, ID, Target, Kind string
	Position                 int
}

type MentionAuthor struct {
	Number uint64
	Name   string
}

type HistoricalThread struct {
	ID, Title, Location, Reason  string
	Revision                     uint64
	Replies                      int
	Open, Confirm, DeleteAllowed bool
	Comments                     []collaboration.Comment
}

// Clone keeps the UI value boundary without serializing normal text. Rare
// non-JSON scalar values retain the historical normalization/error behavior.
func Clone(m Model) Model {
	if needsJSONFallback(reflect.ValueOf(m)) {
		b, _ := json.Marshal(m)
		var out Model
		_ = json.Unmarshal(b, &out)
		return out
	}
	out := m
	out.Labels = maps.Clone(m.Labels)
	out.History = slices.Clone(m.History)
	for index := range out.History {
		out.History[index].Comments = slices.Clone(m.History[index].Comments)
		for i := range out.History[index].Comments {
			out.History[index].Comments[i].History = slices.Clone(m.History[index].Comments[i].History)
		}
	}
	out.Entries = slices.Clone(m.Entries)
	out.SearchMatches = CloneMatches(m.SearchMatches)
	if m.SelectedEntry != nil {
		v := *m.SelectedEntry
		out.SelectedEntry = &v
	}
	out.References = slices.Clone(m.References)
	out.Collapsed = maps.Clone(m.Collapsed)
	out.WorkingOrigins = maps.Clone(m.WorkingOrigins)
	out.TodoTitles = maps.Clone(m.TodoTitles)
	out.TodoReferences = slices.Clone(m.TodoReferences)
	out.ReferenceChoices = slices.Clone(m.ReferenceChoices)
	out.Todos = slices.Clone(m.Todos)
	for i := range out.Todos {
		out.Todos[i].ThreadIDs = slices.Clone(m.Todos[i].ThreadIDs)
		out.Todos[i].Items = slices.Clone(m.Todos[i].Items)
	}
	if m.SelectedTodo != nil {
		v := *m.SelectedTodo
		v.ThreadIDs = slices.Clone(v.ThreadIDs)
		v.Items = slices.Clone(v.Items)
		out.SelectedTodo = &v
	}
	out.Threads = slices.Clone(m.Threads)
	for i := range out.Threads {
		out.Threads[i].TodoIDs = slices.Clone(m.Threads[i].TodoIDs)
	}
	out.Comments = slices.Clone(m.Comments)
	for i := range out.Comments {
		out.Comments[i].History = slices.Clone(m.Comments[i].History)
	}
	out.Drafts = slices.Clone(m.Drafts)
	out.MentionAuthors = slices.Clone(m.MentionAuthors)
	out.Draft.ItemChanges = slices.Clone(m.Draft.ItemChanges)
	if m.Draft.Reading != nil {
		reading := *m.Draft.Reading
		out.Draft.Reading = &reading
	}
	return out
}

func needsJSONFallback(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.String:
		return !utf8.ValidString(v.String())
	case reflect.Float32, reflect.Float64:
		return math.IsNaN(v.Float()) || math.IsInf(v.Float(), 0)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if needsJSONFallback(v.Field(i)) {
				return true
			}
		}
	case reflect.Pointer:
		return !v.IsNil() && needsJSONFallback(v.Elem())
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			if needsJSONFallback(v.Index(i)) {
				return true
			}
		}
	case reflect.Map:
		it := v.MapRange()
		for it.Next() {
			if needsJSONFallback(it.Key()) || needsJSONFallback(it.Value()) {
				return true
			}
		}
	}
	return false
}

// CloneMatches detaches both the index and every range lent to the UI.
func CloneMatches(matches map[string]TodoSearchMatch) map[string]TodoSearchMatch {
	out := maps.Clone(matches)
	for id, match := range out {
		match.Title, match.Tag = slices.Clone(match.Title), slices.Clone(match.Tag)
		match.Number, match.Excerpt = slices.Clone(match.Number), slices.Clone(match.Excerpt)
		out[id] = match
	}
	return out
}
