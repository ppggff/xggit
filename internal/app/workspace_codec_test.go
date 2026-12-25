package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"xggit/internal/bookmark"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature/export"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/workspacenav"
)

// This is the pre-boundary encoding: no workspaceState marshal methods.
type legacyWorkspaceShape workspaceState

func TestWorkspaceCodecAndHistoryExportKeepCommitIdentity(t *testing.T) {
	id := gitread.CommitIdentity{Email: "a@test", Committer: "C", CommitterEmail: "c@test", CommitTime: 22}
	c := gitread.Commit{OID: "id", Parents: []string{"parent"}, Author: "A", Time: 11, Message: "message"}.WithIdentity(id)
	wire := encodeGitreadCommit(c)
	restored := decodeGitreadCommit(wire)
	wire.Parents[0] = "changed"
	if !reflect.DeepEqual(c, restored) || restored.Parents[0] != "parent" {
		t.Fatal("workspace commit lost data or shared mutable storage")
	}
	csv, err := export.HistoryFile("repo", gitread.Query{}, []gitread.Commit{restored}, "csv")
	if err != nil || !bytes.HasSuffix(csv, []byte("\nrepo,id,A,a@test,11,C,c@test,22,message\n")) {
		t.Fatal("changed history CSV", string(csv), err)
	}
	data, err := export.HistoryFile("repo", gitread.Query{}, []gitread.Commit{restored}, "json")
	var result struct{ Commits []gitread.Commit }
	if err != nil || json.Unmarshal(data, &result) != nil || !reflect.DeepEqual(result.Commits, []gitread.Commit{c}) {
		t.Fatal("changed history JSON", string(data), err)
	}
}

func populatedWorkspaceValue(v reflect.Value) {
	if v.Type() == reflect.TypeFor[time.Time]() {
		v.Set(reflect.ValueOf(time.Date(2026, 11, 12, 1, 2, 3, 0, time.UTC)))
		return
	}
	switch v.Kind() {
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if f := v.Type().Field(i); v.Field(i).CanSet() || f.Anonymous && f.Type.Kind() == reflect.Struct {
				populatedWorkspaceValue(v.Field(i))
			}
		}
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		populatedWorkspaceValue(v.Elem())
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		populatedWorkspaceValue(v.Index(0))
	case reflect.Array:
		for i := 0; i < v.Len(); i++ {
			populatedWorkspaceValue(v.Index(i))
		}
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		key, item := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		populatedWorkspaceValue(key)
		populatedWorkspaceValue(item)
		v.SetMapIndex(key, item)
	case reflect.String:
		v.SetString("draft-未提交")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(7)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(7)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(4.25)
	default:
		panic("unsupported persisted kind: " + v.Kind().String())
	}
}

func equalJSON(t *testing.T, first, second []byte) {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(first, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(second, &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("workspace wire fields or values changed")
	}
}

func TestWorkspaceCodecPreservesV2WireAndDetachedValues(t *testing.T) {
	for _, populated := range []bool{false, true} {
		var original workspaceState
		if populated {
			populatedWorkspaceValue(reflect.ValueOf(&original).Elem())
		}
		original.Version = workspaceVersion
		original.Panels.PathInput = "路径 <&>\n\u2028"
		wrapped, err := json.Marshal(original)
		if err != nil {
			t.Fatal(err)
		}
		direct, err := original.MarshalJSON()
		if err != nil || !bytes.Equal(wrapped, direct) {
			t.Fatal("direct snapshot encoding changed workspace bytes", err)
		}
		legacy, err := json.Marshal(legacyWorkspaceShape(original))
		if err != nil {
			t.Fatal(err)
		}
		wire := encodeState(original)
		encoded, err := json.Marshal(wire)
		if err != nil {
			t.Fatal(err)
		}
		streamed, err := original.marshalSnapshot(64 << 10)
		if err != nil || !bytes.Equal(streamed, encoded) {
			t.Fatal("streamed snapshot changed workspace bytes", err)
		}
		equalJSON(t, legacy, encoded)
		decoded := decodeState(wire)
		got, err := json.Marshal(legacyWorkspaceShape(decoded))
		if err != nil {
			t.Fatal(err)
		}
		equalJSON(t, legacy, got)
		if populated {
			decoded.Sessions[0].Pages[0].Reading.Code.Selections[0].Head = 99
			decoded.Panels.CommandDefinitions.Drafts["draft-未提交"].Reading.FindScope[0].Head = 99
			again, _ := json.Marshal(wire)
			equalJSON(t, encoded, again)
			unchanged, _ := json.Marshal(legacyWorkspaceShape(original))
			equalJSON(t, legacy, unchanged)
		}
	}
}

func TestWorkspaceSnapshotGrowthAndEncodingFailure(t *testing.T) {
	v := workspaceState{Version: workspaceVersion}
	v.Panels.PathInput = strings.Repeat("<路径&>\u2028", 20000)
	want, err := json.Marshal(encodeState(v))
	if err != nil {
		t.Fatal(err)
	}
	first, err := v.marshalSnapshot(64 << 10)
	if err != nil || !bytes.Equal(first, want) {
		t.Fatal("an underestimated snapshot was truncated or changed", err)
	}
	v.Panels.PathInput = "short"
	second, err := v.marshalSnapshot(len(first))
	if err != nil || len(second) >= len(first) || !bytes.Equal(first, want) {
		t.Fatal("a later snapshot changed an earlier buffer", err)
	}
	v.TabLayouts = map[pagekind.Kind]tabLayout{"history": {DiffSplit: float32(math.NaN())}}
	if data, err := v.marshalSnapshot(64 << 10); err == nil || data != nil {
		t.Fatal("failed snapshot published partial data")
	}
}

func BenchmarkWorkspaceSnapshotLargeTrail(b *testing.B) {
	a := &App{prefs: defaults(), resume: &workspaceRuntime{}}
	r := &gitread.Repo{Path: "/fixture", Common: "/fixture/.git"}
	p := newPage(r, "历史", "history")
	s := &session{repo: r, pages: workspacenav.Of(p)}
	a.sessions = workspacenav.Of(s)
	for i := range 1500 {
		p.query.Tips = append(p.query.Tips, fmt.Sprintf("%040x", i))
	}
	for i := range 75 {
		p.commit.OID = fmt.Sprintf("%040x", i)
		s.navigation.push(currentVisit(p))
	}
	data, err := a.workspaceSnapshot()
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := a.workspaceSnapshot(); err != nil {
			b.Fatal(err)
		}
	}
}

func TestWorkspaceCodecReadsFrozenPreBoundaryFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/workspace-v2-before-boundary.json")
	if err != nil {
		t.Fatal(err)
	}
	var installed workspaceState
	if err := json.Unmarshal(raw, &installed); err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(installed)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, raw, got)
}

func TestUndoReceiptKeyKeepsPreBoundaryPayloadShape(t *testing.T) {
	raw, err := os.ReadFile("testdata/workspace-v2-before-boundary.json")
	if err != nil {
		t.Fatal(err)
	}
	var old legacyWorkspaceShape
	if err := json.Unmarshal(raw, &old); err != nil {
		t.Fatal(err)
	}
	u := old.Sessions[0].Undo[0]
	command := undoCommand{kind: u.Kind, pageID: u.PageID, worktree: u.Worktree, before: u.Before, after: u.After, bookmark: u.Bookmark, wasStarred: u.WasStarred, starIndex: u.StarIndex, closed: u.Closed, index: u.Index}
	legacy := struct {
		Kind, PageID, Worktree string
		Before, After          filterState
		Bookmark               bookmark.Bookmark
		WasStarred             bool
		StarIndex              int
		Closed                 *savedPage
		Index                  int
	}{u.Kind, u.PageID, u.Worktree, u.Before, u.After, u.Bookmark, u.WasStarred, u.StarIndex, u.Closed, u.Index}
	if undoPayloadKey(command) != cmdkernel.Key(legacy) {
		t.Fatal("existing receipt association was invalidated")
	}
}

// Exercise the startup queue, installation and actual disk checkpoint. A plain
// marshal/unmarshal round trip cannot catch a snapshot dropping pending B.
func TestTabBoundaryFrozenV2Restart(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	raw, err := os.ReadFile("testdata/workspace-v2-tab-navigation.json")
	if err != nil {
		t.Fatal(err)
	}
	var want workspaceState
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workspacePath(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspacePath(), "session.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	start := func() *App {
		a := &App{prefs: defaults()}
		a.loadWorkspace()
		if !a.resume.persisted || a.resume.blocked {
			t.Fatal("workspace load", a.error)
		}
		t.Cleanup(a.resume.store.Close)
		a.loadCatalog()
		if a.catalog.Store() == nil || a.catalog.Broken() != "" {
			t.Fatal(a.catalog.Broken())
		}
		t.Cleanup(a.catalog.Store().Close)
		a.loadCollaboration()
		if a.collaboration.store == nil {
			t.Fatal(a.collaboration.err)
		}
		t.Cleanup(a.collaboration.store.Close)
		a.queueWorkspaceStartup(nil)
		return a
	}
	installNext := func(a *App) *session {
		// Stand in for repository discovery only. Let the production installer
		// build distinct pages, their cold descriptors and the hidden main slots.
		path := a.openQueue[0]
		a.openQueue = a.openQueue[1:]
		repo := gitread.Placeholder(path)
		s := &session{repo: repo, pages: workspacenav.Of(newPage(repo, "history", "history"))}
		a.restoreSession(s)
		a.sessions.Append(s)
		delete(a.pendingRestores, path)
		return s
	}
	a := start()
	// The v2 descriptor owns the editing target. Draft bodies are stored
	// separately and must survive the same checkpoint without another write.
	seed := collaboration.NewState()
	for _, saved := range want.Sessions {
		p := saved.Pages[saved.Active]
		id := p.PageID + "/" + p.Collaboration.Editing
		ref, ok := a.catalog.Store().Snapshot().Resolve(saved.Path)
		if !ok {
			t.Fatal("missing source for draft", saved.Path)
		}
		seed.Drafts[id] = collaboration.Draft{ID: id, Space: ref.EntryID, Page: p.PageID, Kind: p.Collaboration.Editing, Body: "private " + p.PageID}
	}
	if err := a.collaboration.store.Commit(0, seed); err != nil {
		t.Fatal(err)
	}
	before := a.collaboration.store.Snapshot()
	first := installNext(a)
	if first.current().id != "todo-a" || len(a.pendingRestores) != 1 || a.restoreActive != want.ActiveRepo {
		t.Fatal("fixture did not reach partial startup")
	}
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	checkpoint, err := os.ReadFile(filepath.Join(workspacePath(), "session.json"))
	if err != nil || bytes.Contains(checkpoint, []byte("private todo-")) {
		t.Fatal("workspace checkpoint must keep draft bodies in the collaboration store", err)
	}
	a.resume.store.Close()
	a.collaboration.store.Close()
	a.catalog.Store().Close()
	b := start()
	got := b.prefs.OpenSessions
	if b.restoreActive != want.ActiveRepo || len(got) != 2 || got[0].Path != want.Sessions[0].Path ||
		!reflect.DeepEqual(got[1], a.restore[1]) || !reflect.DeepEqual(b.sourceReadings, want.SourceReadings) ||
		b.resume.panels.PathInput != want.Panels.PathInput {
		t.Fatal("mid-restore checkpoint lost the selected repository, pending B, source reading or panel draft")
	}
	for i, saved := range want.Sessions {
		s := installNext(b)
		if s.repo.Location() != saved.Path || s.pages.Len() != len(saved.Pages) || s.current().id != saved.Pages[saved.Active].PageID {
			t.Fatalf("wrong repository, page order or selection at %d", i)
		}
		for j, expected := range saved.Pages {
			p := s.pages.At(j)
			if p.parkedReading() == nil {
				t.Fatalf("missing cold descriptor on %s", expected.PageID)
			}
			var actualInputs, expectedInputs pageInputs
			if p.parkedReading().Inputs != nil {
				actualInputs = *p.parkedReading().Inputs
			}
			if expected.Inputs != nil {
				expectedInputs = *expected.Inputs
			}
			if p.id != expected.PageID || p.parkedReading().TopCommit != expected.TopCommit || p.parkedReading().Query.Text != expected.Query.Text ||
				!reflect.DeepEqual(actualInputs, expectedInputs) || p.collaboration.Editing != expected.Collaboration.Editing ||
				p.todoListValue() != expected.Collaboration.todoListValue() {
				t.Fatalf("lost cold reading or draft on %s, got input %q, editing %q, list %+v", expected.PageID, p.draft.Text(), p.collaboration.Editing, p.todoListValue())
			}
			if editing := p.collaboration.Editing; editing != "" {
				draft := b.collaborationModel(s, p, false, nil).Draft
				if draft.Body != "private "+p.id {
					t.Fatalf("restored editor %s displayed %q", p.id, draft.Body)
				}
			}
		}
		for _, expected := range saved.WorkPages {
			p := s.workPages[expected.Path]
			if p == nil || p.parkedReading() == nil || p.id != expected.PageID || p.parkedReading().TopCommit != expected.TopCommit || p.draft.Text() != expected.Inputs.Text {
				t.Fatalf("hidden worktree page lost: %s", expected.PageID)
			}
		}
	}
	b.nextOpen()
	if b.current().current().id != "todo-b" || len(a.commands.order) != 0 || len(b.commands.order) != 0 || !reflect.DeepEqual(b.collaboration.store.Snapshot(), before) {
		t.Fatal("startup changed selection or replayed a command")
	}
}
