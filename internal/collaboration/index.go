package collaboration

import (
	"sort"
	"strconv"
	"strings"
)

// Entry is a read projection, never a second persisted Todo. Thread status and
// body remain owned by their original thread/root comment.
type Entry struct {
	ID, Kind, Tag, Title, Body, Status string
	PublicNumber                       uint64 `json:"publicNumber,omitempty"`
	CreatedBy, LastReplyBy             string
	Anchor                             Anchor
	Revision                           uint64
	Updated                            int64
	Created, LastActivity              int64
	Archived                           bool
}

type entryActivity struct {
	updated int64
	reply   entryReply
}

type entryReply struct {
	id, author string
	created    int64
}

func (a *entryActivity) merge(other entryActivity) {
	a.updated = max(a.updated, other.updated)
	if r := other.reply; r.id != "" && (a.reply.id == "" || r.created > a.reply.created ||
		r.created == a.reply.created && r.id > a.reply.id) {
		a.reply = r
	}
}

func commentActivity(c Comment, reply bool) entryActivity {
	a := entryActivity{updated: max(c.Created, c.Updated)}
	if reply && !c.Retracted {
		a.reply = entryReply{c.ID, c.Actor.Name, c.Created}
	}
	return a
}

func AnchorTag(kind string) string {
	switch kind {
	case "commit":
		return "提交评论"
	case "comparison":
		return "比较评论"
	case "working":
		return "工作区评论"
	case "line":
		return "Diff 行评论"
	case "todo":
		return "Todo 评论"
	default:
		return "仓库评论"
	}
}

// EntryByID projects one Todo or thread without the list's activity fields.
func EntryByID(s State, kind, id string) (Entry, bool) {
	switch kind {
	case "todo":
		if todo, ok := s.Todos[id]; ok {
			return todoEntry(todo), true
		}
	case "thread":
		if thread, ok := s.Threads[id]; ok {
			rootID := RootComment(s, id)
			if root, ok := s.Comments[rootID]; rootID != "" && ok {
				return threadEntry(s, thread, root), true
			}
		}
	}
	return Entry{}, false
}

func todoEntry(todo Todo) Entry {
	tag := "普通 Todo"
	if todo.Type == TodoComposite {
		tag = "组合 Todo"
	}
	return Entry{ID: todo.ID, Kind: "todo", Tag: tag, Title: todo.Title, PublicNumber: todo.PublicNumber,
		Body: todo.Body, Status: todo.Status, Anchor: todo.Anchor, Revision: todo.Revision,
		Archived: todo.Archived, Created: todo.Created, Updated: todo.Updated, CreatedBy: todo.Actor.Name}
}

func threadEntry(s State, thread Thread, root Comment) Entry {
	body := root.Body
	if root.Retracted {
		body = "评论已撤回"
	}
	title := strings.TrimSpace(strings.SplitN(body, "\n", 2)[0])
	if len([]rune(title)) > 100 {
		title = string([]rune(title)[:100]) + "…"
	}
	anchor := thread.Anchor
	tag := AnchorTag(anchor.Kind)
	if title == "" {
		title = tag
	}
	if anchor.Kind == "todo" {
		anchor.OID = s.Todos[anchor.Todo].Anchor.OID
	}
	status := "open"
	if thread.Resolved {
		status = "done"
	}
	created := root.Created
	if created == 0 {
		created = thread.Created
	}
	return Entry{ID: "thread:" + thread.ID, Kind: "comment", Tag: tag, PublicNumber: thread.PublicNumber,
		Title: title, Body: body, Status: status, Anchor: anchor, Revision: thread.Revision,
		Created: created, Updated: root.Updated, CreatedBy: root.Actor.Name}
}

func Entries(s State, space string) []Entry {
	entries := []Entry{}
	roots := make(map[string]string)
	for _, th := range s.Threads {
		if th.Space == space {
			if root := RootComment(s, th.ID); root != "" {
				roots[th.ID] = root
			}
		}
	}
	activity := make(map[string]entryActivity, len(roots))
	for _, c := range s.Comments {
		root := roots[c.Thread]
		if root == "" {
			continue
		}
		a := activity[c.Thread]
		a.merge(commentActivity(c, c.ID != root))
		activity[c.Thread] = a
	}

	todoActivity := make(map[string]entryActivity)
	for id, rootID := range roots {
		th := s.Threads[id]
		root, ok := s.Comments[rootID]
		if !ok {
			continue
		}
		entry := threadEntry(s, th, root)
		a := activity[id]
		entry.LastActivity, entry.LastReplyBy = max(entry.Created, a.updated), a.reply.author
		entries = append(entries, entry)
		if anchor := th.Anchor; anchor.Kind == "todo" {
			a.merge(commentActivity(root, true))
			combined := todoActivity[anchor.Todo]
			combined.merge(a)
			todoActivity[anchor.Todo] = combined
		}
	}
	for _, t := range s.Todos {
		if t.Space != space {
			continue
		}
		a := todoActivity[t.ID]
		for _, id := range t.ThreadIDs {
			a.merge(activity[id])
		}
		entry := todoEntry(t)
		entry.LastActivity, entry.LastReplyBy = max(t.Created, t.Updated, a.updated), a.reply.author
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Updated == entries[j].Updated {
			return entries[i].ID < entries[j].ID
		}
		return entries[i].Updated > entries[j].Updated
	})
	return entries
}

// EntrySearch keeps normalized search text only after a nonempty query.
// It is a disposable index of detached published entries, never persisted.
type EntrySearch struct {
	entries []Entry
	text    []string
}

func NewEntrySearch(entries []Entry) *EntrySearch {
	return &EntrySearch{entries: append([]Entry{}, entries...)}
}
func (s *EntrySearch) Filter(query, status, tag string) []Entry {
	if digits, ok := strings.CutPrefix(strings.TrimSpace(query), "#"); ok {
		if number, err := strconv.ParseUint(digits, 10, 64); err == nil {
			rows := []Entry{}
			for _, e := range s.entries {
				if number != 0 && e.PublicNumber == number && entryMatches(e, status, tag) {
					rows = append(rows, e)
				}
			}
			return rows
		}
	}
	query = strings.ToLower(query)
	if query != "" && s.text == nil {
		s.text = make([]string, len(s.entries))
		for i, e := range s.entries {
			s.text[i] = strings.ToLower(e.Title + " " + e.Body + " " + e.Tag + " " + e.Anchor.OID)
		}
	}
	rows := []Entry{}
	for i, e := range s.entries {
		if entryMatches(e, status, tag) && (query == "" || strings.Contains(s.text[i], query)) {
			rows = append(rows, e)
		}
	}
	return rows
}
func entryMatches(e Entry, status, tag string) bool {
	if tag != "" && tag != "all" {
		if tag == "composite" {
			if e.Kind != "todo" || e.Tag != "组合 Todo" {
				return false
			}
		} else if tag == "todo" || tag == "comment" {
			if tag != e.Kind {
				return false
			}
		} else if e.Kind != "comment" || (tag != e.Anchor.Kind && !(tag == "todo-comment" && e.Anchor.Kind == "todo")) {
			return false
		}
	}
	return status == "archived" && e.Archived || !e.Archived && (status == "all" || (status == "" || status == "open") && e.Status != "done" || status == e.Status)
}
func FilterEntries(entries []Entry, query, status, tag string) []Entry {
	return NewEntrySearch(entries).Filter(query, status, tag)
}
