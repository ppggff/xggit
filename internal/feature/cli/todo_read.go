package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/historyread"
)

type TodoItem struct {
	Address      string               `json:"address,omitempty"`
	Ref          string               `json:"ref"`
	Repository   string               `json:"repository"`
	Kind         string               `json:"kind"`
	Number       uint64               `json:"number"`
	Type         string               `json:"type"`
	Title        string               `json:"title"`
	Body         string               `json:"body,omitempty"`
	Status       string               `json:"status"`
	Archived     bool                 `json:"archived"`
	Revision     uint64               `json:"revision"`
	Author       collaboration.Actor  `json:"author"`
	Source       collaboration.Anchor `json:"source"`
	SourceRef    string               `json:"sourceRef,omitempty"`
	SourceStatus string               `json:"sourceStatus"`
	Mentions     []uint64             `json:"mentions,omitempty"`
}

type TodoComment struct {
	Ref            string              `json:"ref"`
	Thread         string              `json:"thread"`
	Parent         string              `json:"parent,omitempty"`
	Number         uint64              `json:"number"`
	Author         collaboration.Actor `json:"author"`
	Body           string              `json:"body,omitempty"`
	Retracted      bool                `json:"retracted"`
	Revision       uint64              `json:"revision"`
	ChangeRevision uint64              `json:"changeRevision"`
	Created        int64               `json:"created"`
	Updated        int64               `json:"updated"`
	Mentions       []uint64            `json:"mentions,omitempty"`
}

func SafeSource(anchor collaboration.Anchor) collaboration.Anchor {
	anchor.Patch, anchor.Context, anchor.Snapshot, anchor.Todo = "", "", "", ""
	return anchor
}

func FixedSource(anchor collaboration.Anchor) bool {
	if anchor.Worktree != "" || anchor.Snapshot != "" {
		return false
	}
	switch anchor.Kind {
	case "commit":
		return historyread.FixedRevision(anchor.OID)
	case "comparison":
		return historyread.FixedRevision(anchor.Old) && historyread.FixedRevision(anchor.New)
	case "line":
		return historyread.FixedRevision(anchor.OID) && historyread.FixedRevision(anchor.Old) && historyread.FixedRevision(anchor.New) &&
			anchor.Context != "" && anchor.Path != "" && anchor.Line > 0 && anchor.EndLine >= anchor.Line &&
			(anchor.Side == "new" || anchor.Side == "old")
	}
	return false
}

func (s TodoScope) sourceRef(o Object, anchor collaboration.Anchor) string {
	data, _ := json.Marshal(SafeSource(anchor))
	return fmt.Sprintf("xggit:%s:%s:source:%d:%s", s.Instance, o.Space, o.Number, collaboration.Hash(string(data)))
}

// Existing fixed anchors have already been admitted by the publication path.
// The caller supplies only the reference, never an arbitrary Anchor payload.
func (s TodoScope) SourceAnchor(ref string) (collaboration.Anchor, string, error) {
	parts := strings.Split(ref, ":")
	if len(parts) != 6 || parts[0] != "xggit" || parts[3] != "source" || len(parts[5]) != 64 {
		return collaboration.Anchor{}, "", TodoError("invalid_arguments", "需要 todo show 返回的代码来源引用")
	}
	o, err := s.Object(parts[4], "")
	if err != nil {
		return collaboration.Anchor{}, "", err
	}
	anchor := s.Anchor(o)
	if !FixedSource(anchor) || ref != s.sourceRef(o, anchor) {
		return collaboration.Anchor{}, "", TodoError("source_unavailable", "来源已变化或需要重新核对")
	}
	anchor.Patch, anchor.Todo = "", ""
	return anchor, o.Space, nil
}

func (s TodoScope) threadObject(id string) Object {
	t := s.State.Threads[id]
	return Object{"thread", t.Space, id, t.PublicNumber}
}

func (s TodoScope) commentRef(id string) string {
	c := s.State.Comments[id]
	if c.PublicNumber == 0 {
		return ""
	}
	return (Object{"comment", s.State.Threads[c.Thread].Space, id, c.PublicNumber}).Ref(s.Instance)
}

func (s TodoScope) Anchor(o Object) collaboration.Anchor {
	if o.Kind == "thread" {
		return s.State.Threads[o.ID].Anchor
	}
	return s.State.Todos[o.ID].Anchor
}

func (s TodoScope) item(o Object, entry collaboration.Entry, details bool) TodoItem {
	anchor := s.Anchor(o)
	author := s.State.Todos[o.ID].Actor
	if o.Kind == "thread" {
		author = s.State.Comments[collaboration.RootComment(s.State, o.ID)].Actor
	}
	item := TodoItem{Ref: o.Ref(s.Instance), Repository: o.Space, Kind: o.Kind, Number: o.Number,
		Type: entry.Tag, Title: entry.Title, Status: entry.Status, Archived: entry.Archived, Revision: entry.Revision,
		Author: author, Source: SafeSource(anchor), SourceStatus: "none"}
	if s.Local {
		item.Address = DiscussionAddress(o, s.Instance, s.Aliases[o.Space])
	}
	if o.Kind == "todo" && s.State.Todos[o.ID].Type == collaboration.TodoComposite {
		item.Type = collaboration.TodoComposite
	}
	if FixedSource(anchor) {
		item.SourceRef, item.SourceStatus = s.sourceRef(o, anchor), "recorded"
	} else if anchor.Worktree != "" || anchor.Kind == "working" || anchor.Kind == "line" {
		item.SourceStatus = "needs_check"
	}
	if details {
		item.Body, item.Mentions = entry.Body, collaboration.Mentions(entry.Body)
	}
	return item
}

func (s TodoScope) Row(entry collaboration.Entry, repo string) Object {
	if id, ok := strings.CutPrefix(entry.ID, "thread:"); entry.Kind == "comment" && ok {
		return Object{"thread", repo, id, entry.PublicNumber}
	}
	return Object{"todo", repo, entry.ID, entry.PublicNumber}
}

func (s TodoScope) List(r automation.TodoRequest) automation.Response {
	kind := r.Kind
	if kind == "thread" {
		kind = "comment"
	}
	switch kind {
	case "", "todo", "composite", "comment", "line", "commit", "comparison", "working", "repo", "todo-comment":
	default:
		return Error("invalid_arguments")
	}
	switch r.Status {
	case "", "open", "doing", "done", "cancelled", "archived", "all":
	default:
		return Error("invalid_arguments")
	}
	var entries []struct {
		entry collaboration.Entry
		obj   Object
	}
	var mentioned map[Object]bool
	if r.MentionsMe {
		mentioned = s.mentionedObjects(s.Author.Number)
	}
	for repo := range s.Spaces {
		filter := kind
		if kind == "composite" {
			filter = "todo"
		}
		for _, e := range collaboration.FilterEntries(collaboration.Entries(s.State, repo), r.Query, r.Status, filter) {
			o := s.Row(e, repo)
			if o.Number == 0 || kind == "composite" && s.State.Todos[o.ID].Type != collaboration.TodoComposite || r.MentionsMe && !mentioned[o] {
				continue
			}
			entries = append(entries, struct {
				entry collaboration.Entry
				obj   Object
			}{e, o})
		}
	}
	slices.SortFunc(entries, func(a, b struct {
		entry collaboration.Entry
		obj   Object
	}) int {
		if order := cmp.Compare(b.entry.Updated, a.entry.Updated); order != 0 {
			return order
		}
		return cmp.Compare(a.entry.ID, b.entry.ID)
	})
	from, prefix, err := s.cursor("list", r, len(entries))
	if err != nil {
		return TodoFailure(err)
	}
	end := min(from+todoReadLimit(r), len(entries))
	items := make([]TodoItem, 0, end-from)
	for _, row := range entries[from:end] {
		items = append(items, s.item(row.obj, row.entry, false))
	}
	return Response(map[string]any{"schemaVersion": 1, "instanceId": s.Instance, "revision": s.State.Revision,
		"items": items, "nextCursor": todoNextCursor(prefix, end, len(entries))}, true)
}

// Only the authorized published snapshot participates. A mentioned thread
// belongs to its own list row, its anchored Todo and any Todo linking it
// in the same repository.
func (s TodoScope) mentionedObjects(author uint64) map[Object]bool {
	mentioned := make(map[Object]bool)
	for _, comment := range s.State.Comments {
		if comment.Retracted || !slices.Contains(collaboration.Mentions(comment.Body), author) {
			continue
		}
		thread, ok := s.State.Threads[comment.Thread]
		if !ok {
			continue
		}
		mentioned[s.threadObject(thread.ID)] = true
		if thread.Anchor.Kind == "todo" {
			if todo, ok := s.State.Todos[thread.Anchor.Todo]; ok && todo.Space == thread.Space {
				mentioned[Object{"todo", todo.Space, todo.ID, todo.PublicNumber}] = true
			}
		}
	}
	for _, todo := range s.State.Todos {
		object := Object{"todo", todo.Space, todo.ID, todo.PublicNumber}
		if slices.Contains(collaboration.Mentions(todo.Body), author) {
			mentioned[object] = true
			continue
		}
		for _, id := range todo.ThreadIDs {
			thread := s.threadObject(id)
			if thread.Space == todo.Space && mentioned[thread] {
				mentioned[object] = true
				break
			}
		}
	}
	return mentioned
}

func (s TodoScope) Show(r automation.TodoRequest) automation.Response {
	o, err := s.Object(r.Target, "")
	if err != nil {
		return TodoFailure(err)
	}
	if r.Since != nil && *r.Since > s.State.Revision {
		return Error("cursor_expired")
	}
	entry, ok := collaboration.EntryByID(s.State, o.Kind, o.ID)
	if !ok {
		return Error("not_found")
	}
	idSet := s.discussionIDs(o)
	item := s.item(o, entry, true)
	canReply := !item.Archived
	var defaultParent string
	if o.Kind == "thread" {
		thread := s.State.Threads[o.ID]
		canReply = !thread.Resolved
		defaultParent = s.commentRef(collaboration.RootComment(s.State, o.ID))
	}
	changed := r.Since == nil || o.Kind == "todo" && s.State.Todos[o.ID].ChangeRevision > *r.Since
	for id := range idSet {
		if r.Since != nil && s.State.Threads[id].ChangeRevision > *r.Since {
			changed = true
		}
	}
	var comments []collaboration.Comment
	for _, c := range s.State.Comments {
		if idSet[c.Thread] && c.PublicNumber != 0 && (r.Since == nil || *r.Since == 0 || c.ChangeRevision > *r.Since) {
			comments = append(comments, c)
		}
	}
	slices.SortFunc(comments, func(a, b collaboration.Comment) int { return cmp.Compare(a.PublicNumber, b.PublicNumber) })
	from, prefix, err := s.cursor("show", r, len(comments))
	if err != nil {
		return TodoFailure(err)
	}
	items := make([]TodoComment, 0, min(todoReadLimit(r), len(comments)-from))
	size := 0
	for _, c := range comments[from:min(from+todoReadLimit(r), len(comments))] {
		thread := s.threadObject(c.Thread)
		parent := c.Parent
		if root := collaboration.RootComment(s.State, c.Thread); parent == "" && root != c.ID {
			parent = root
		}
		item := TodoComment{Ref: s.commentRef(c.ID), Thread: thread.Ref(s.Instance), Parent: s.commentRef(parent),
			Number: c.PublicNumber, Author: c.Actor, Body: c.Body, Retracted: c.Retracted, Revision: c.Revision,
			ChangeRevision: c.ChangeRevision, Created: c.Created, Updated: c.Updated, Mentions: collaboration.Mentions(c.Body)}
		encoded, _ := json.Marshal(item)
		if len(items) > 0 && size+len(encoded) > 256<<10 {
			break
		}
		size += len(encoded)
		items = append(items, item)
	}
	references, selected, failure := s.compositeProjection(o, r)
	if failure != nil {
		return automation.Response{Error: failure}
	}
	response := map[string]any{"schemaVersion": 1, "instanceId": s.Instance, "revision": s.State.Revision,
		"item": item, "replyTarget": map[string]any{"ref": o.Ref(s.Instance), "parent": defaultParent, "available": canReply && s.CanPublish, "authorized": s.CanPublish},
		"comments": items, "nextCursor": todoNextCursor(prefix, from+len(items), len(comments))}
	if references != nil {
		response["items"] = references
	}
	if selected != nil {
		response["selectedItem"] = selected
	}
	return Response(response, changed || len(items) != 0)
}

func (s TodoScope) cursor(method string, r automation.TodoRequest, count int) (int, string, error) {
	cursor := r.Cursor
	r.Cursor = ""
	spaces := make([]string, 0, len(s.Spaces))
	for space := range s.Spaces {
		spaces = append(spaces, space)
	}
	slices.Sort(spaces)
	author := ""
	if s.Author != nil {
		author = s.Author.ID
	}
	key, _ := json.Marshal([]any{method, s.Instance, author, spaces, r})
	prefix := fmt.Sprintf("%d:%s:", s.State.Revision, collaboration.Hash(string(key))[:16])
	if cursor == "" {
		return 0, prefix, nil
	}
	suffix, ok := strings.CutPrefix(cursor, prefix)
	from, err := strconv.Atoi(suffix)
	if !ok || err != nil || from < 0 || from >= count {
		return 0, prefix, TodoError("cursor_expired", "列表或授权范围已变化，请重新读取")
	}
	return from, prefix, nil
}

func todoReadLimit(r automation.TodoRequest) int {
	if r.Limit == 0 {
		return 10
	}
	return r.Limit
}

func todoNextCursor(prefix string, index, count int) string {
	if index == count {
		return ""
	}
	return prefix + strconv.Itoa(index)
}
