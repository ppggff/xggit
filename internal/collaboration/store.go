// Package collaboration owns durable repository todos, discussions and drafts.
// It has no UI, Git execution or network access.
package collaboration

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"xggit/internal/filelock"
)

const MaxBytes = 32 << 20

var ErrConflict = errors.New("记录已更新，请重新读取；草稿已保留")
var ErrRequestKey = errors.New("请求ID已用于不同内容")

type Actor struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	ClientID     string `json:"clientId,omitempty"`
	PublicNumber uint64 `json:"publicNumber,omitempty"`
}
type Anchor struct {
	Patch     string `json:"patch,omitempty"`
	Old       string `json:"old,omitempty"`
	New       string `json:"new,omitempty"`
	Path      string `json:"path,omitempty"`
	Side      string `json:"side,omitempty"`
	Snapshot  string `json:"snapshot,omitempty"`
	Context   string `json:"context,omitempty"`
	Worktree  string `json:"worktree,omitempty"`
	Line      int    `json:"line,omitempty"`
	EndLine   int    `json:"endLine,omitempty"`
	ScopeOnly bool   `json:"scopeOnly,omitempty"`

	Kind   string `json:"kind"`
	OID    string `json:"oid,omitempty"`
	Source string `json:"source,omitempty"`
	Todo   string `json:"todo,omitempty"`
}
type Todo struct {
	ID, Space, Title, Body, Status string
	PublicNumber                   uint64     `json:"publicNumber,omitempty"`
	Type                           string     `json:"type,omitempty"`
	Items                          []TodoItem `json:"items,omitempty"`
	ThreadIDs                      []string
	Anchor                         Anchor
	Actor                          Actor
	Revision                       uint64
	Created, Updated               int64
	Archived                       bool
	ChangeRevision                 uint64 `json:",omitempty"`
}
type Thread struct {
	ID, Space      string
	PublicNumber   uint64 `json:"publicNumber,omitempty"`
	Root           string
	Anchor         Anchor
	Resolved       bool
	TodoIDs        []string
	Revision       uint64
	Created        int64
	ChangeRevision uint64 `json:",omitempty"`
}
type Edit struct {
	Body  string
	Actor Actor
	At    int64
}
type Comment struct {
	ID, Thread, Body string
	PublicNumber     uint64 `json:"publicNumber,omitempty"`
	Parent           string
	Actor            Actor
	Revision         uint64
	Created, Updated int64
	Retracted        bool
	History          []Edit
	ChangeRevision   uint64 `json:",omitempty"`
}
type Draft struct {
	Recovered                                  bool // Explicit recovery keeps the original immutable target.
	Anchor                                     Anchor
	ID, Space, Page, Target, Kind, Title, Body string
	Parent                                     string
	BaseRevision                               uint64
	Updated                                    int64
}
type Grant struct {
	ID, Space, Name, Hash string
	StatusWrite           bool
	Revoked               bool
	Disabled              bool   `json:",omitempty"`
	StatusSpace           string `json:",omitempty"`
	ScopeMode             string `json:",omitempty"`
	Scope                 string `json:",omitempty"` // sorted repository IDs: allowed in selected mode, excluded in all mode
	Revision              uint64 `json:",omitempty"`
	CLIAccess             string `json:",omitempty"`
}
type Receipt struct {
	Fingerprint  string
	Result       Result
	SourceRef    string `json:",omitempty"`
	CompositeKey string `json:",omitempty"`
}
type State struct {
	Version  int
	Revision uint64
	Todos    map[string]Todo
	Threads  map[string]Thread
	Comments map[string]Comment
	Drafts   map[string]Draft
	Grants   map[string]Grant
	Authors  map[string]CLIAuthor `json:",omitempty"`
	Receipts map[string]Receipt
}

// DiscussionPosition is the first visible logical row and its intra-row offset.
type DiscussionPosition struct {
	RowKey  string
	Offset  float64
	Ordinal int
}

type DiscussionAnchor struct {
	RowKey  string `json:"rowKey"`
	Ordinal int    `json:"ordinal"`
}

type Request struct {
	Reading          *DiscussionAnchor `json:"reading,omitempty"`
	Anchor           Anchor            `json:"anchor,omitzero"`
	Parent           string            `json:"parent,omitempty"`
	Cursor           string            `json:"cursor,omitempty"`
	Limit            uint64            `json:"limit,omitempty"`
	Repository       string            `json:"repository,omitempty"`
	Page             string            `json:"page,omitempty"`
	Target           string            `json:"target,omitempty"`
	Title            string            `json:"title,omitempty"`
	Body             string            `json:"body,omitempty"`
	Status           string            `json:"status,omitempty"`
	OID              string            `json:"oid,omitempty"`
	Source           string            `json:"source,omitempty"`
	Kind             string            `json:"kind,omitempty"`
	DraftID          string            `json:"draftId,omitempty"`
	ExpectedRevision uint64            `json:"expectedRevision,omitempty"`
	RequestID        string            `json:"requestId,omitempty"`
	CLISourceRef     string            `json:"cliSourceRef,omitempty"`
	StatusWrite      bool              `json:"statusWrite,omitempty"`
	TodoType         string            `json:"todoType,omitempty"`
	ItemChanges      []TodoItemChange  `json:"itemChanges,omitempty"`
	CLICompositeKey  string            `json:"cliCompositeKey,omitempty"`
	MarkNumber       uint64            `json:"markNumber,omitempty"`
	ViewToken        string            `json:"viewToken,omitempty"`
}
type Result struct {
	ID       string `json:"id"`
	Revision uint64 `json:"revision"`
	Kind     string `json:"kind"`
}
type Store struct {
	viewGenerations map[string]uint64
	mu              sync.Mutex
	path            string
	lock            *os.File
	state           State
	manifest        storageManifest
	legacy          bool
	closed          bool
	publicIDs       *publicIDs
	publicIDError   error
}

func NewState() State {
	return State{Version: 1, Todos: map[string]Todo{}, Threads: map[string]Thread{}, Comments: map[string]Comment{}, Drafts: map[string]Draft{}, Grants: map[string]Grant{}, Receipts: map[string]Receipt{}}
}
func ID() string {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func Hash(s string) string { v := sha256.Sum256([]byte(s)); return hex.EncodeToString(v[:]) }

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "collaboration.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = filelock.TryLock(lock); err != nil {
		lock.Close()
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, StorageFile), lock: lock, state: NewState()}
	if err := s.load(); err != nil {
		lock.Close()
		return nil, err
	}
	s.publicIDs, s.publicIDError = openPublicIDs(dir, s.state)
	return s, nil
}
func (s *Store) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		if s.lock != nil {
			s.lock.Close()
		}
	}
}
func (s *Store) Snapshot() State { s.mu.Lock(); defer s.mu.Unlock(); return Clone(s.state) }

// Commit publishes one revision after all modified shards are durable.
func (s *Store) Commit(expected uint64, next State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.commitLocked(expected, next)
}

func (s *Store) commitLocked(expected uint64, next State) error {
	if s.closed {
		return errors.New("协作存储已关闭")
	}
	if expected != s.state.Revision {
		return ErrConflict
	}
	// Own the exact candidate that will be encoded and installed.
	next = Clone(next)
	next.Revision = expected + 1
	if err := s.reservePublicNumbers(next); err != nil {
		return err
	}
	err := s.save(next)
	if errors.Is(err, errCanonicalStorage) {
		next, err = canonicalState(next)
		if err == nil {
			err = s.save(next)
		}
	}
	if err != nil {
		return err
	}
	s.invalidateViews(next)
	s.state = next
	return nil
}

// Allows keeps legacy grants confined to their original repository.
func (g Grant) Allows(space string) bool {
	if g.Revoked || g.Disabled || space == "" {
		return false
	}
	listed := slices.Contains(strings.Fields(g.Scope), space)
	switch g.ScopeMode {
	case "":
		return g.Space == space
	case "selected":
		return listed
	case "all":
		return !listed
	default:
		return false
	}
}

func (s State) Authenticate(space, token string) (Actor, bool, error) {
	h := Hash(token)
	for _, g := range s.Grants {
		if g.Allows(space) && subtle.ConstantTimeCompare([]byte(g.Hash), []byte(h)) == 1 {
			return Actor{ID: g.ID, Name: g.Name, Kind: "agent"}, g.StatusWrite && (g.StatusSpace == "" || g.StatusSpace == space), nil
		}
	}
	return Actor{}, false, errors.New("仓库协作授权无效或已撤销")
}
func validOID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	_, e := hex.DecodeString(s)
	return e == nil
}
func checkRevision(got, want uint64) error {
	if want == 0 || got != want {
		return ErrConflict
	}
	return nil
}
func author(a, b Actor) error {
	if a.Kind == "agent" && a.ID != b.ID {
		return errors.New("AI只能修改自己的正文")
	}
	return nil
}

func DraftBelongsToThread(state State, draft Draft, id string) bool {
	thread, ok := state.Threads[id]
	if !ok || thread.Space != draft.Space {
		return false
	}
	if draft.Target == id || state.Comments[draft.Target].Thread == id || state.Comments[draft.Parent].Thread == id {
		return true
	}
	return draft.Anchor.Kind != "" && AnchorEditor(draft.Anchor) == AnchorEditor(thread.Anchor)
}

// Prepare is pure: validation and all related entities share one transaction.
func Prepare(before State, command string, r Request, actor Actor, statusAllowed bool) (State, Result, error) {
	fail := func(err error) (State, Result, error) { return State{}, Result{}, err }
	if strings.TrimSpace(r.Repository) == "" || actor.ID == "" {
		return fail(errors.New("缺少仓库或作者身份"))
	}
	if len(r.Body) > 32768 || len(r.Title) > 512 || len(r.RequestID) > 128 || len(r.CLISourceRef) > 320 {
		return fail(errors.New("内容或请求ID过长"))
	}
	if r.RequestID == "" {
		return fail(errors.New("缺少幂等请求ID"))
	}
	if r.CLISourceRef != "" && (command != "thread.create" || actor.ClientID == "" || actor.PublicNumber == 0) {
		return fail(errors.New("代码来源引用只能用于已验证的 CLI 话题"))
	}
	if r.TodoType != "" && (r.TodoType != TodoComposite || command != "todo.create" && command != "collaboration.draft") ||
		len(r.ItemChanges) != 0 && command != "todo.create" && command != "todo.update" ||
		(r.TodoType != "" || len(r.ItemChanges) != 0) && actor.Kind == "agent" && actor.ClientID == "" ||
		r.CLICompositeKey != "" && (!validDigest(r.CLICompositeKey) || actor.ClientID == "" ||
			command != "todo.create" && command != "todo.update") {
		return fail(errors.New("无效的组合事项请求"))
	}
	key := receiptKey(r.Repository, r.RequestID, actor)
	identity := actor
	if actor.ClientID != "" {
		identity.Name, identity.PublicNumber = "", 0
	}
	raw, _ := json.Marshal(struct {
		Command string
		Request Request
		Actor   Actor
	}{command, r, identity})
	fingerprint := Hash(string(raw))
	if receipt, ok := before.Receipts[key]; ok {
		if receipt.Fingerprint != fingerprint {
			return fail(ErrRequestKey)
		}
		return Clone(before), receipt.Result, nil
	}
	next := Clone(before)
	now := time.Now().UnixMilli()
	out := Result{}
	todo := func() (Todo, error) {
		t, ok := next.Todos[r.Target]
		if !ok || t.Space != r.Repository {
			return Todo{}, errors.New("事项不存在于该仓库")
		}
		if e := checkRevision(t.Revision, r.ExpectedRevision); e != nil {
			return Todo{}, e
		}
		return t, nil
	}
	thread := func() (Thread, error) {
		t, ok := next.Threads[r.Target]
		if !ok || t.Space != r.Repository {
			return Thread{}, errors.New("讨论不存在于该仓库")
		}
		return t, nil
	}
	createTodo := func(anchor Anchor, threadID string) error {
		if strings.TrimSpace(r.Title) == "" {
			return errors.New("请输入事项标题")
		}
		id := ID()
		t := Todo{ID: id, Space: r.Repository, Title: r.Title, Body: r.Body, Status: "open", Anchor: anchor, Actor: actor, Revision: 1, Created: now, Updated: now}
		if threadID != "" {
			t.ThreadIDs = []string{threadID}
		}
		next.Todos[id] = t
		out = Result{id, 1, "todo"}
		return nil
	}
	switch command {
	case "todo.create":
		anchor := Anchor{Kind: "repo"}
		if r.OID != "" {
			if !validOID(r.OID) {
				return fail(errors.New("提交ID无效"))
			}
			anchor = Anchor{Kind: "commit", OID: r.OID, Source: r.Source}
		}
		if e := createTodo(anchor, ""); e != nil {
			return fail(e)
		}
		if r.TodoType != "" || len(r.ItemChanges) != 0 {
			t := next.Todos[out.ID]
			t.Type = r.TodoType
			if e := applyTodoItems(next, &t, r.ItemChanges, actor); e != nil {
				return fail(e)
			}
			next.Todos[t.ID] = t
		}
	case "todo.create-from-thread":
		t, e := thread()
		if e != nil {
			return fail(e)
		}
		if e = checkRevision(t.Revision, r.ExpectedRevision); e != nil {
			return fail(e)
		}
		if e = createTodo(t.Anchor, t.ID); e != nil {
			return fail(e)
		}
		t.TodoIDs = append(t.TodoIDs, out.ID)
		t.Revision++
		next.Threads[t.ID] = t
	case "todo.update", "todo.status", "todo.archive", "todo.restore":
		t, e := todo()
		if e != nil {
			return fail(e)
		}
		if t.Archived && command != "todo.restore" {
			return fail(errors.New("事项已归档"))
		}
		if command == "todo.update" {
			noteDraft := r.DraftID != "" && strings.HasPrefix(r.Kind, "item-note:"+t.ID+":") &&
				len(r.ItemChanges) == 1 && r.ItemChanges[0].Action == "note" && r.Kind == "item-note:"+t.ID+":"+r.ItemChanges[0].ID &&
				r.ItemChanges[0].Note == r.Body && r.Title == ""
			if strings.HasPrefix(r.Kind, "item-note:") && !noteDraft {
				return fail(errors.New("引用说明草稿目标不匹配"))
			}
			if e = author(actor, t.Actor); e != nil {
				if r.Title != "" || r.Body != "" || !appendOnlyTodoItems(r.ItemChanges) {
					return fail(e)
				}
			}
			if strings.TrimSpace(r.Title) != "" {
				t.Title, t.Body = r.Title, r.Body
			} else if !noteDraft && (len(r.ItemChanges) == 0 || r.Title != "" || r.Body != "") {
				return fail(errors.New("请输入事项标题"))
			}
			if e = applyTodoItems(next, &t, r.ItemChanges, actor); e != nil {
				return fail(e)
			}
		} else {
			if actor.Kind == "agent" && !statusAllowed {
				return fail(errors.New("未授权状态管理"))
			}
			switch command {
			case "todo.status":
				if r.Status != "open" && r.Status != "doing" && r.Status != "done" && r.Status != "cancelled" {
					return fail(errors.New("无效事项状态"))
				}
				t.Status = r.Status
			case "todo.archive":
				t.Archived = true
			case "todo.restore":
				t.Archived = false
			}
		}
		t.Revision++
		t.Updated = now
		next.Todos[t.ID] = t
		out = Result{t.ID, t.Revision, "todo"}
	case "thread.create":
		if strings.TrimSpace(r.Body) == "" {
			return fail(errors.New("请输入评论"))
		}
		anchor := r.Anchor
		if anchor.Kind == "" {
			anchor = Anchor{Kind: r.Kind, OID: r.OID, Source: r.Source}
		}
		// The workspace location check supplies this flag after reading Git.
		anchor.ScopeOnly = false
		if anchor.Kind != r.Kind {
			return fail(errors.New("评论目标类型不匹配"))
		}
		switch r.Kind {
		case "commit":
			if !validOID(r.OID) {
				return fail(errors.New("请提供完整提交ID"))
			}
		case "todo":
			t, ok := next.Todos[r.Target]
			if !ok || t.Space != r.Repository || t.Archived {
				return fail(errors.New("事项不可用"))
			}
			if actor.ClientID != "" && r.ExpectedRevision != 0 && r.ExpectedRevision != t.Revision {
				return fail(ErrConflict)
			}
			anchor.Todo = t.ID
		case "comparison":
			if !validOID(anchor.Old) || !validOID(anchor.New) {
				return fail(errors.New("比较需要两个完整版本"))
			}
		case "working":
			if anchor.Worktree == "" || anchor.Source == "" || anchor.Snapshot != "" || anchor.Patch != "" {
				return fail(errors.New("工作区评论需要工作区和范围，不接受快照"))
			}
		case "line":
			if anchor.Path == "" || strings.ContainsRune(anchor.Path, 0) || anchor.Line < 1 || anchor.EndLine < anchor.Line || (anchor.Side != "old" && anchor.Side != "new") {
				return fail(errors.New("无效文件行锚点"))
			}
			if anchor.Snapshot != "" || anchor.Patch != "" || anchor.Worktree == "" && !validOID(anchor.OID) || anchor.Worktree != "" && anchor.Source == "" {
				return fail(errors.New("行评论需要固定版本或工作区位置，不接受快照"))
			}
			if anchor.Context == "" {
				return fail(errors.New("行评论缺少原文指纹"))
			}
		case "repo":
		default:
			return fail(errors.New("本阶段只支持仓库、提交整体或事项评论"))
		}
		tid, cid := ID(), ID()
		next.Threads[tid] = Thread{ID: tid, Space: r.Repository, Root: cid, Anchor: anchor, Revision: 1, Created: now}
		next.Comments[cid] = Comment{ID: cid, Thread: tid, Body: r.Body, Actor: actor, Revision: 1, Created: now, Updated: now}
		out = Result{tid, 1, "thread"}
	case "comment.reply":
		t, e := thread()
		if e != nil {
			return fail(e)
		}
		if actor.ClientID != "" && r.ExpectedRevision != 0 && r.ExpectedRevision != t.Revision {
			return fail(ErrConflict)
		}
		if t.Resolved {
			return fail(errors.New("请先重新打开讨论"))
		}
		if strings.TrimSpace(r.Body) == "" {
			return fail(errors.New("请输入回复"))
		}
		t.Root = RootComment(next, t.ID)
		parent := r.Parent
		if parent == "" {
			parent = RootComment(next, t.ID)
		}
		co, exists := next.Comments[parent]
		if !exists || co.Thread != t.ID {
			return fail(errors.New("父评论不属于该讨论"))
		}
		depth := 0
		seen := map[string]bool{}
		for cur := parent; cur != ""; {
			if seen[cur] || depth >= 32 {
				return fail(errors.New("回复层级无效或超过 32 层"))
			}
			seen[cur] = true
			depth++
			previous := next.Comments[cur].Parent
			if previous == "" && cur != t.Root {
				previous = t.Root
			}
			cur = previous
		}
		id := ID()
		next.Comments[id] = Comment{ID: id, Thread: t.ID, Parent: parent, Body: r.Body, Actor: actor, Revision: 1, Created: now, Updated: now}
		t.Revision++
		next.Threads[t.ID] = t
		out = Result{id, 1, "comment"}
	case "thread.resolve", "thread.reopen":
		t, e := thread()
		if e != nil {
			return fail(e)
		}
		if e = checkRevision(t.Revision, r.ExpectedRevision); e != nil {
			return fail(e)
		}
		if actor.Kind == "agent" && !statusAllowed {
			return fail(errors.New("未授权状态管理"))
		}
		t.Resolved = command == "thread.resolve"
		t.Revision++
		next.Threads[t.ID] = t
		out = Result{t.ID, t.Revision, "thread"}
	case "thread.delete":
		t, e := thread()
		if e != nil {
			return fail(e)
		}
		if actor.Kind != "user" || r.ExpectedRevision == 0 || r.ExpectedRevision != t.Revision ||
			(t.Anchor.Kind != "working" && !(t.Anchor.Kind == "line" && (t.Anchor.Worktree != "" || t.Anchor.Snapshot != ""))) {
			return fail(errors.New("不可删除此工作区历史话题"))
		}
		for _, draft := range next.Drafts {
			if DraftBelongsToThread(next, draft, t.ID) {
				return fail(errors.New("此话题有未提交草稿，不能删除"))
			}
		}
		for id, comment := range next.Comments {
			if comment.Thread == t.ID {
				delete(next.Comments, id)
			}
		}
		for id, todo := range next.Todos {
			if todo.Space != t.Space {
				continue
			}
			kept := slices.DeleteFunc(slices.Clone(todo.ThreadIDs), func(id string) bool { return id == t.ID })
			if len(kept) != len(todo.ThreadIDs) {
				todo.ThreadIDs = kept
				todo.Revision++
				todo.ChangeRevision = before.Revision + 1
				next.Todos[id] = todo
			}
		}
		delete(next.Threads, t.ID)
		out = Result{t.ID, t.Revision, "thread"}
	case "comment.edit", "comment.retract", "comment.restore":
		c, ok := next.Comments[r.Target]
		t := next.Threads[c.Thread]
		if !ok || t.Space != r.Repository {
			return fail(errors.New("评论不存在于该仓库"))
		}
		if e := checkRevision(c.Revision, r.ExpectedRevision); e != nil {
			return fail(e)
		}
		if e := author(actor, c.Actor); e != nil {
			return fail(e)
		}
		c.History = append(c.History, Edit{c.Body, actor, now})
		switch command {
		case "comment.edit":
			if c.Retracted || strings.TrimSpace(r.Body) == "" {
				return fail(errors.New("评论已撤回或内容为空"))
			}
			c.Body = r.Body
		case "comment.retract":
			c.Retracted = true
		case "comment.restore":
			c.Retracted = false
		}
		c.Revision++
		c.Updated = now
		next.Comments[c.ID] = c
		out = Result{c.ID, c.Revision, "comment"}
	case "collaboration.draft":
		if actor.Kind != "user" {
			return fail(errors.New("AI不能访问用户草稿"))
		}
		if r.DraftID == "" || r.Page == "" {
			return fail(errors.New("缺少草稿身份"))
		}
		if old, ok := next.Drafts[r.DraftID]; ok && (old.Space != r.Repository || old.Page != r.Page || old.Target != r.Target || old.Parent != r.Parent || old.Kind != r.Kind) {
			return fail(errors.New("草稿目标已变化"))
		}
		next.Drafts[r.DraftID] = Draft{ID: r.DraftID, Space: r.Repository, Page: r.Page, Target: r.Target, Kind: r.Kind, Title: r.Title, Body: r.Body, Anchor: r.Anchor, Parent: r.Parent, BaseRevision: r.ExpectedRevision, Updated: now, Recovered: next.Drafts[r.DraftID].Recovered}
		out = Result{r.DraftID, 1, "draft"}
	case "collaboration.draft.discard":
		if actor.Kind != "user" {
			return fail(errors.New("AI不能访问用户草稿"))
		}
		d, ok := next.Drafts[r.DraftID]
		if ok && d.Space != r.Repository {
			return fail(errors.New("草稿目标已变化"))
		}
		delete(next.Drafts, r.DraftID)
		out = Result{r.DraftID, 0, "draft"}
	default:
		return fail(fmt.Errorf("未知协作命令：%s", command))
	}
	// A published draft is consumed only after the same durable transaction succeeds.
	if r.DraftID != "" && command != "collaboration.draft" && command != "collaboration.draft.discard" {
		d, ok := next.Drafts[r.DraftID]
		kind := ""
		switch command {
		case "todo.create":
			kind = "todo:new"
			if r.TodoType == TodoComposite {
				kind = "todo:new-composite"
			}
		case "todo.update":
			kind = "todo:" + r.Target
			if strings.HasPrefix(r.Kind, "item-note:") {
				kind = r.Kind
			}
		case "todo.create-from-thread":
			kind = "convert:" + r.Target
		case "thread.create":
			kind = "thread:" + r.Kind + ":" + r.Target
			if r.Anchor.Kind != "" {
				kind = AnchorEditor(r.Anchor)
			}
		case "comment.reply":
			kind = "reply:" + r.Target
			if r.Parent != "" {
				kind = "reply-to:" + r.Parent
			}
		case "comment.edit":
			kind = "comment:" + r.Target
		}
		if actor.Kind != "user" || !ok || kind == "" || d.Kind != kind || d.Space != r.Repository || d.Target != r.Target || d.Parent != r.Parent || d.Anchor != r.Anchor || d.Page != r.Page || d.Body != r.Body || d.Title != r.Title || d.BaseRevision != r.ExpectedRevision {
			return fail(errors.New("发布内容与保存草稿不同；请先保存草稿"))
		}

		delete(next.Drafts, r.DraftID)
	}
	// Draft keystrokes are idempotent by replacement and do not grow receipts.
	if command != "collaboration.draft" && command != "collaboration.draft.discard" {
		stampPublishedChange(&next, command, r, out, before.Revision+1)
		next.Receipts[key] = Receipt{Fingerprint: fingerprint, Result: out, SourceRef: r.CLISourceRef, CompositeKey: r.CLICompositeKey}
	}
	return next, out, nil
}

func receiptKey(repo, request string, actor Actor) string {
	owner := actor.ID
	if actor.ClientID != "" {
		owner = actor.ClientID + "/" + owner
	}
	return repo + "/" + owner + "/" + request
}

func stampPublishedChange(next *State, command string, r Request, out Result, revision uint64) {
	stampThread := func(id string) {
		if thread, ok := next.Threads[id]; ok {
			thread.ChangeRevision = revision
			next.Threads[id] = thread
		}
	}
	stampComment := func(id string) {
		comment := next.Comments[id]
		comment.ChangeRevision = revision
		next.Comments[id] = comment
	}
	switch out.Kind {
	case "todo":
		todo := next.Todos[out.ID]
		todo.ChangeRevision = revision
		next.Todos[out.ID] = todo
		if command == "todo.create-from-thread" {
			stampThread(r.Target)
		}
	case "thread":
		stampThread(out.ID)
		if command == "thread.create" {
			stampComment(next.Threads[out.ID].Root)
		}
	case "comment":
		stampComment(out.ID)
		stampThread(next.Comments[out.ID].Thread)
	}
}

func (s *Store) Summary() (uint64, int, int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Revision, len(s.state.Todos), len(s.state.Threads), len(s.state.Drafts)
}

// RootComment keeps pre-tree records readable without rewriting their IDs or drafts.
func RootComment(s State, thread string) string {
	if root := s.Threads[thread].Root; root != "" {
		return root
	}
	var found Comment
	for _, c := range s.Comments {
		if c.Thread == thread && c.Parent == "" && (found.ID == "" || c.Created < found.Created || c.Created == found.Created && c.ID < found.ID) {
			found = c
		}
	}
	return found.ID
}
