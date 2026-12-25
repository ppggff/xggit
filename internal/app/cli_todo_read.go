package app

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

type cliTodoItem struct {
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

type cliTodoComment struct {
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

func safeCLISource(anchor collaboration.Anchor) collaboration.Anchor {
	anchor.Patch, anchor.Context, anchor.Snapshot, anchor.Todo = "", "", "", ""
	return anchor
}

func fixedCLISource(anchor collaboration.Anchor) bool {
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

func (s cliTodoScope) sourceRef(o cliObject, anchor collaboration.Anchor) string {
	data, _ := json.Marshal(safeCLISource(anchor))
	return fmt.Sprintf("xggit:%s:%s:source:%d:%s", s.instance, o.space, o.number, collaboration.Hash(string(data)))
}

// Existing fixed anchors have already been admitted by the publication path.
// The caller supplies only the reference, never an arbitrary Anchor payload.
func (s cliTodoScope) sourceAnchor(ref string) (collaboration.Anchor, string, error) {
	parts := strings.Split(ref, ":")
	if len(parts) != 6 || parts[0] != "xggit" || parts[3] != "source" || len(parts[5]) != 64 {
		return collaboration.Anchor{}, "", cliTodoError("invalid_arguments", "需要 todo show 返回的代码来源引用")
	}
	o, err := s.object(parts[4], "")
	if err != nil {
		return collaboration.Anchor{}, "", err
	}
	anchor := s.anchor(o)
	if !fixedCLISource(anchor) || ref != s.sourceRef(o, anchor) {
		return collaboration.Anchor{}, "", cliTodoError("source_unavailable", "来源已变化或需要重新核对")
	}
	anchor.Patch, anchor.Todo = "", ""
	return anchor, o.space, nil
}

func (s cliTodoScope) threadObject(id string) cliObject {
	t := s.state.Threads[id]
	return cliObject{"thread", t.Space, id, t.PublicNumber}
}

func (s cliTodoScope) commentRef(id string) string {
	c := s.state.Comments[id]
	if c.PublicNumber == 0 {
		return ""
	}
	return (cliObject{"comment", s.state.Threads[c.Thread].Space, id, c.PublicNumber}).ref(s.instance)
}

func (s cliTodoScope) anchor(o cliObject) collaboration.Anchor {
	if o.kind == "thread" {
		return s.state.Threads[o.id].Anchor
	}
	return s.state.Todos[o.id].Anchor
}

func (s cliTodoScope) item(o cliObject, entry collaboration.Entry, details bool) cliTodoItem {
	anchor := s.anchor(o)
	author := s.state.Todos[o.id].Actor
	if o.kind == "thread" {
		author = s.state.Comments[collaboration.RootComment(s.state, o.id)].Actor
	}
	item := cliTodoItem{Ref: o.ref(s.instance), Repository: o.space, Kind: o.kind, Number: o.number,
		Type: entry.Tag, Title: entry.Title, Status: entry.Status, Archived: entry.Archived, Revision: entry.Revision,
		Author: author, Source: safeCLISource(anchor), SourceStatus: "none"}
	if s.local {
		item.Address = discussionAddress(o, s.instance, s.aliases[o.space])
	}
	if o.kind == "todo" && s.state.Todos[o.id].Type == collaboration.TodoComposite {
		item.Type = collaboration.TodoComposite
	}
	if fixedCLISource(anchor) {
		item.SourceRef, item.SourceStatus = s.sourceRef(o, anchor), "recorded"
	} else if anchor.Worktree != "" || anchor.Kind == "working" || anchor.Kind == "line" {
		item.SourceStatus = "needs_check"
	}
	if details {
		item.Body, item.Mentions = entry.Body, collaboration.Mentions(entry.Body)
	}
	return item
}

func (s cliTodoScope) row(entry collaboration.Entry, repo string) cliObject {
	if id, ok := strings.CutPrefix(entry.ID, "thread:"); entry.Kind == "comment" && ok {
		return cliObject{"thread", repo, id, entry.PublicNumber}
	}
	return cliObject{"todo", repo, entry.ID, entry.PublicNumber}
}

func (s cliTodoScope) list(r automation.TodoRequest) automation.Response {
	kind := r.Kind
	if kind == "thread" {
		kind = "comment"
	}
	switch kind {
	case "", "todo", "composite", "comment", "line", "commit", "comparison", "working", "repo", "todo-comment":
	default:
		return automationError("invalid_arguments")
	}
	switch r.Status {
	case "", "open", "doing", "done", "cancelled", "archived", "all":
	default:
		return automationError("invalid_arguments")
	}
	var entries []struct {
		entry collaboration.Entry
		obj   cliObject
	}
	var mentioned map[cliObject]bool
	if r.MentionsMe {
		mentioned = s.mentionedObjects(s.author.Number)
	}
	for repo := range s.spaces {
		filter := kind
		if kind == "composite" {
			filter = "todo"
		}
		for _, e := range collaboration.FilterEntries(collaboration.Entries(s.state, repo), r.Query, r.Status, filter) {
			o := s.row(e, repo)
			if o.number == 0 || kind == "composite" && s.state.Todos[o.id].Type != collaboration.TodoComposite || r.MentionsMe && !mentioned[o] {
				continue
			}
			entries = append(entries, struct {
				entry collaboration.Entry
				obj   cliObject
			}{e, o})
		}
	}
	slices.SortFunc(entries, func(a, b struct {
		entry collaboration.Entry
		obj   cliObject
	}) int {
		if order := cmp.Compare(b.entry.Updated, a.entry.Updated); order != 0 {
			return order
		}
		return cmp.Compare(a.entry.ID, b.entry.ID)
	})
	from, prefix, err := s.cursor("list", r, len(entries))
	if err != nil {
		return cliTodoFailure(err)
	}
	end := min(from+todoReadLimit(r), len(entries))
	items := make([]cliTodoItem, 0, end-from)
	for _, row := range entries[from:end] {
		items = append(items, s.item(row.obj, row.entry, false))
	}
	return automationResponse(map[string]any{"schemaVersion": 1, "instanceId": s.instance, "revision": s.state.Revision,
		"items": items, "nextCursor": todoNextCursor(prefix, end, len(entries))}, true)
}

// Only the authorized published snapshot participates. A mentioned thread
// belongs to its own list row, its anchored Todo and any Todo linking it
// in the same repository.
func (s cliTodoScope) mentionedObjects(author uint64) map[cliObject]bool {
	mentioned := make(map[cliObject]bool)
	for _, comment := range s.state.Comments {
		if comment.Retracted || !slices.Contains(collaboration.Mentions(comment.Body), author) {
			continue
		}
		thread, ok := s.state.Threads[comment.Thread]
		if !ok {
			continue
		}
		mentioned[s.threadObject(thread.ID)] = true
		if thread.Anchor.Kind == "todo" {
			if todo, ok := s.state.Todos[thread.Anchor.Todo]; ok && todo.Space == thread.Space {
				mentioned[cliObject{"todo", todo.Space, todo.ID, todo.PublicNumber}] = true
			}
		}
	}
	for _, todo := range s.state.Todos {
		object := cliObject{"todo", todo.Space, todo.ID, todo.PublicNumber}
		if slices.Contains(collaboration.Mentions(todo.Body), author) {
			mentioned[object] = true
			continue
		}
		for _, id := range todo.ThreadIDs {
			thread := s.threadObject(id)
			if thread.space == todo.Space && mentioned[thread] {
				mentioned[object] = true
				break
			}
		}
	}
	return mentioned
}

func (s cliTodoScope) show(r automation.TodoRequest) automation.Response {
	o, err := s.object(r.Target, "")
	if err != nil {
		return cliTodoFailure(err)
	}
	if r.Since != nil && *r.Since > s.state.Revision {
		return automationError("cursor_expired")
	}
	entry, ok := collaboration.EntryByID(s.state, o.kind, o.id)
	if !ok {
		return automationError("not_found")
	}
	idSet := s.discussionIDs(o)
	item := s.item(o, entry, true)
	canReply := !item.Archived
	var defaultParent string
	if o.kind == "thread" {
		thread := s.state.Threads[o.id]
		canReply = !thread.Resolved
		defaultParent = s.commentRef(collaboration.RootComment(s.state, o.id))
	}
	changed := r.Since == nil || o.kind == "todo" && s.state.Todos[o.id].ChangeRevision > *r.Since
	for id := range idSet {
		if r.Since != nil && s.state.Threads[id].ChangeRevision > *r.Since {
			changed = true
		}
	}
	var comments []collaboration.Comment
	for _, c := range s.state.Comments {
		if idSet[c.Thread] && c.PublicNumber != 0 && (r.Since == nil || *r.Since == 0 || c.ChangeRevision > *r.Since) {
			comments = append(comments, c)
		}
	}
	slices.SortFunc(comments, func(a, b collaboration.Comment) int { return cmp.Compare(a.PublicNumber, b.PublicNumber) })
	from, prefix, err := s.cursor("show", r, len(comments))
	if err != nil {
		return cliTodoFailure(err)
	}
	items := make([]cliTodoComment, 0, min(todoReadLimit(r), len(comments)-from))
	size := 0
	for _, c := range comments[from:min(from+todoReadLimit(r), len(comments))] {
		thread := s.threadObject(c.Thread)
		parent := c.Parent
		if root := collaboration.RootComment(s.state, c.Thread); parent == "" && root != c.ID {
			parent = root
		}
		item := cliTodoComment{Ref: s.commentRef(c.ID), Thread: thread.ref(s.instance), Parent: s.commentRef(parent),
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
	response := map[string]any{"schemaVersion": 1, "instanceId": s.instance, "revision": s.state.Revision,
		"item": item, "replyTarget": map[string]any{"ref": o.ref(s.instance), "parent": defaultParent, "available": canReply && s.canPublish, "authorized": s.canPublish},
		"comments": items, "nextCursor": todoNextCursor(prefix, from+len(items), len(comments))}
	if references != nil {
		response["items"] = references
	}
	if selected != nil {
		response["selectedItem"] = selected
	}
	return automationResponse(response, changed || len(items) != 0)
}

func (s cliTodoScope) cursor(method string, r automation.TodoRequest, count int) (int, string, error) {
	cursor := r.Cursor
	r.Cursor = ""
	spaces := make([]string, 0, len(s.spaces))
	for space := range s.spaces {
		spaces = append(spaces, space)
	}
	slices.Sort(spaces)
	author := ""
	if s.author != nil {
		author = s.author.ID
	}
	key, _ := json.Marshal([]any{method, s.instance, author, spaces, r})
	prefix := fmt.Sprintf("%d:%s:", s.state.Revision, collaboration.Hash(string(key))[:16])
	if cursor == "" {
		return 0, prefix, nil
	}
	suffix, ok := strings.CutPrefix(cursor, prefix)
	from, err := strconv.Atoi(suffix)
	if !ok || err != nil || from < 0 || from >= count {
		return 0, prefix, cliTodoError("cursor_expired", "列表或授权范围已变化，请重新读取")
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
