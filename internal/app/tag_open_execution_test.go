package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/sidebar"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/tag"
	"xggit/internal/pagekind"
	"xggit/internal/pageview"
	"xggit/internal/workspacenav"
)

func typedTagFixture(t *testing.T, a *App, kind string) (string, string) {
	t.Helper()
	name, target := "typed-"+kind, "HEAD"
	switch kind {
	case "blob", "raw-blob":
		target = "HEAD:README.md"
	case "tree", "raw-tree":
		target = "HEAD^{tree}"
	case "nested":
		recentTagGit(t, a, "tag", "-a", "typed-inner", "-m", "Inner", target)
		target = "refs/tags/typed-inner"
	}
	if kind == "raw-blob" || kind == "raw-tree" || kind == "raw-commit" {
		oid := recentTagGit(t, a, "rev-parse", target)
		return oid, oid
	}
	if kind == "lightweight" {
		recentTagGit(t, a, "tag", name, target)
	} else {
		recentTagGit(t, a, "tag", "-a", name, "-m", "Typed annotation "+kind, target)
	}
	s := a.current()
	refs, err := s.repo.Refs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	s.refs = refs
	return "refs/tags/" + name, recentTagGit(t, a, "rev-parse", "refs/tags/"+name)
}

func TestTagCancelButtonUsesTargetedCommandWithoutCancelingOtherReads(t *testing.T) {
	a, origin, _ := readingFixture(t)
	name, _ := typedTagFixture(t, a, "annotated")
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("tag.open", string(cmdexec.EncodeArgs(tabExample{Target: name}))))
	s, p := a.current(), a.current().current()
	otherCanceled := false
	s.recentJob = cmdexec.Slot{Busy: true, Cancel: func() { otherCanceled = true }}
	clickShellProgressCancel(t, a, "history")
	last, _ := a.UICommandResult(a.commands.LatestID())
	if last.CommandID != "task.cancel" || last.Status != "completed" || !s.recentJob.Busy || otherCanceled || p.primaryJob.Busy || p.tagContent.Loaded() {
		t.Fatal("cancel bypassed command or stopped unrelated read", last)
	}
	fileSelectionApply(t, q)
	done, _ := a.UICommandResult(r.RequestID)
	if done.Status != "canceled" || len(done.Receipts) != 1 || tagUIState(p).RequestID != "" {
		t.Fatal(done)
	}
	s.recentJob.Stop()
	s.pages.SelectAt(0)
	before := a.UIState().Token
	bad := a.ExecuteUICommand(a.pageCommandRequest("page.cancel", `{"target":"tag"}`))
	if bad.Status != "rejected" || a.UIState().Token != before || s.current() != origin {
		t.Fatal("wrong target cancel mutated state", bad)
	}
}

func TestTagTypedObjectsFixedBindingAndDetachedFacts(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		for _, kind := range []string{"annotated", "lightweight", "blob", "tree", "nested", "raw-blob", "raw-tree", "raw-commit"} {
			t.Run(format+"/"+kind, func(t *testing.T) {
				a, origin, _ := readingFixture(t, format)
				name, object := typedTagFixture(t, a, kind)
				before := viewerFingerprint(t, origin.repo.Path)
				q := fileSelectionQueue(a)
				r := a.ExecuteUICommand(a.pageCommandRequest("tag.open", string(cmdexec.EncodeArgs(tabExample{Target: name, Revision: object, Page: origin.ID()}))))
				s, p := a.current(), a.current().current()
				if r.Status != "accepted" || r.Target.Revision != object || r.Target.DestinationPageID != p.ID() || len(r.Receipts) != 1 || r.Receipts[0].Effects[0].Kind != "tag.page.created" || p.tagContent.Loaded() || p.Kind() != "tag" {
					t.Fatal(r)
				}
				v := tagUIState(p)
				if v.Loaded || v.Object != nil || v.RequestID != r.RequestID || v.Revision != object {
					t.Fatal(v)
				}
				binding := *r.Tasks[0].Binding
				a.prefs.GitExecutable = "/missing/git-after-tag-admission"
				for i := range s.refs {
					if s.refs[i].Name == name {
						s.refs[i].ObjectOID = origin.repo.EmptyTree
					}
				}
				fileSelectionApply(t, q)
				done, _ := a.UICommandResult(r.RequestID)
				if done.Status != "completed" || !p.tagContent.Loaded() || p.tagContent.Info().OID != object || len(done.Receipts) != 2 || *done.Tasks[0].Binding != binding {
					t.Fatal(done)
				}
				def, _ := findCommand("tag.open")
				values, _ := def.exports.Outputs(done)
				commit, hasCommit := values["commit"]
				if want := kind == "raw-commit" || kind == "lightweight"; hasCommit != want || want && commit != object || values["page"] != p.ID() {
					t.Fatalf("step output for %s = %v", kind, values)
				}
				fact := done.Receipts[1].Effects[0]
				if fact.Kind != "tag.loaded" || fact.Before.Owner.PageID != p.ID() || fact.After.Owner.PageID != p.ID() || tag.ObjectFact.In(fact.Before) != nil || tag.ObjectFact.In(fact.After).OID != object || tag.ObjectFact.In(fact.After).Target != p.tagContent.Info().Target {
					t.Fatal(fact)
				}
				if v := tagUIState(p); !v.Loaded || v.RequestID != "" || v.Object.TargetType != p.tagContent.Info().TargetType {
					t.Fatal(v)
				}
				tag.ObjectFact.In(done.Receipts[1].Effects[0].After).OID = "external mutation"
				actual, _ := a.UICommandResult(r.RequestID)
				if tag.ObjectFact.In(actual.Receipts[1].Effects[0].After).OID != object || p.tagContent.Info().OID != object {
					t.Fatal("object result aliases kernel/model")
				}
				if tagOf(a.commands.Execution(r.RequestID)).Page() != nil {
					t.Fatal("terminal tag retained live owner/page")
				}
				if !reflect.DeepEqual(before, viewerFingerprint(t, origin.repo.Path)) {
					t.Fatal("tag read changed repository")
				}
			})
		}
	}
}

func TestTagCancellationInvalidationAndIndependentOrigin(t *testing.T) {
	for _, mode := range []string{"cancel", "page-closed", "repo-closed", "name", "object", "worktree", "epoch", "failure", "origin-closed", "origin-worktree", "page-worktree", "unavailable", "foreground-switch", "background"} {
		t.Run(mode, func(t *testing.T) {
			a, origin, _ := readingFixture(t)
			name, object := typedTagFixture(t, a, "annotated")
			oldCode, oldPath := origin.fileBody.Model(), origin.CurrentPath()
			q := fileSelectionQueue(a)
			if mode == "failure" {
				if err := os.Remove(filepath.Join(origin.repo.Common, "objects", object[:2], object[2:])); err != nil {
					t.Fatal(err)
				}
			}
			s := a.current()
			if mode == "background" {
				other := newPage(origin.repo, "foreground", "history")
				a.sessions.Append(&session{repo: origin.repo, pages: workspacenav.Of(other)})
				a.sessions.SelectAt(1)
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("tag.open", string(cmdexec.EncodeArgs(tabExample{Target: name, Repository: s.repo.Identity(), Page: origin.ID()}))))
			p := s.pages.At(s.pages.Len() - 1)
			if r.Status != "accepted" {
				t.Fatal(r)
			}
			switch mode {
			case "cancel":
				a.ExecuteUICommand(a.pageCommandRequest("page.cancel", `{}`))
			case "page-closed":
				s.pages = workspacenav.Restore(s.pages.Snapshot()[:1], 0)
				s.pages.SelectAt(0)
			case "repo-closed":
				a.sessions = workspacenav.Tabs[*session]{}
			case "name":
				p.nameTag("other name")
			case "object":
				p.installPageState(p.WithRevision(p.repo.EmptyTree))
			case "worktree":
				next := *s.repo
				next.Path += "-other-worktree"
				s.repo = &next
			case "origin-worktree", "page-worktree":
				moved := origin
				if mode == "page-worktree" {
					moved = p
				}
				next := *moved.repo
				next.Path += "-other-worktree"
				moved.repo = &next
			case "unavailable":
				s.unavailable = savedPlaceholder(savedSession{})
			case "epoch":
				s.commandEpoch++
			case "origin-closed":
				s.pages = workspacenav.Restore(s.pages.Snapshot()[1:], 0)
				s.pages.SelectAt(0)
			case "foreground-switch":
				s.pages.SelectAt(0)
			}
			fileSelectionApply(t, q)
			done, _ := a.UICommandResult(r.RequestID)
			want := "canceled"
			if mode == "failure" {
				want = "failed"
			}
			if mode == "origin-closed" || mode == "foreground-switch" || mode == "background" || mode == "worktree" {
				want = "completed"
			}
			if done.Status != want || origin.fileBody.Model() != oldCode || origin.CurrentPath() != oldPath || len(done.Receipts) != map[bool]int{true: 2, false: 1}[want == "completed" || want == "failed"] {
				t.Fatal("tag outcome/receipt/origin", done)
			}
			if want == "failed" && (len(presentationFacts(done, "page.body.failed")) != 1 || len(presentationFacts(done, "tag.loaded")) != 0) {
				t.Fatal("missing actual Tag failure fact")
			}
			if want != "completed" && (p.tagContent.Loaded() || tagUIState(p).RequestID != "") {
				t.Fatal("stale tag published or remained pending")
			}
			if mode == "foreground-switch" && s.current() != origin {
				t.Fatal("completion stole foreground")
			}
			if mode == "background" && (a.sessions.Index() != 1 || s.current() != origin) {
				t.Fatal("background owner stole active page/repo")
			}
		})
	}
}

func TestTagSidebarPaletteAndMenuUseOneTypedExecution(t *testing.T) {
	a, origin, _ := readingFixture(t)
	ensureUndoStorage(t, a)
	name, object := typedTagFixture(t, a, "blob")
	s := a.current()
	s.current().sidebar = s.current().sidebar.WithClosed("TAGS", false)
	rows, _ := a.sidebarRowsSnapshot(s)
	key := ""
	for _, row := range rows {
		if row.Kind == "tag" && row.Target == name {
			key = sidebar.RowKey(row)
		}
	}
	if key == "" {
		t.Fatal("tag row absent")
	}
	q := fileSelectionQueue(a)
	s.current().sidebarRows = a.cachedSidebarRows(s, nil).List()
	s.current().sideReading = s.current().sideReading.Showing(s.current().sidebarRows.CursorIndex(s.current().sidebar.Cursor()))
	count := a.commands.Len()
	r := a.invokeCommand("sidebar.navigate", "shortcut", sidebarInput{Page: origin.ID(), Direction: "activate", Target: key})
	if r.Status != "accepted" || r.CommandID != "sidebar.navigate" || origin.sidebar.Cursor() != key || a.commands.Len() != count+1 || len(r.Receipts[0].Effects) != 2 {
		t.Fatal("sidebar nested/bypassed tag command", r)
	}
	p := s.current()
	fileSelectionApply(t, q)
	done, _ := a.UICommandResult(r.RequestID)
	if done.Status != "completed" || p.tagContent.Info().OID != object || done.Receipts[1].Effects[0].Kind != "tag.loaded" {
		t.Fatal(done)
	}
	if origin.sideReading.Cursor() < 0 || sidebar.RowKey(origin.sidebarRows.At(origin.sideReading.Cursor())) != key {
		t.Fatal("stable and numeric sidebar cursors diverged")
	}
	if p.sidebar.Cursor() != "" {
		t.Fatal("new tag page inherited source sidebar cursor")
	}
	a.invokeCommand("page.activate", "test", cmdexec.Address{Page: origin.ID()})
	want := sidebar.RowKey(s.current().sidebarRows.At(max(0, s.current().sideReading.Cursor()-1)))
	moved := a.invokeCommand("sidebar.navigate", "shortcut", sidebarInput{Page: origin.ID(), Direction: "previous"})
	if moved.Status != "completed" || s.current().sidebar.Cursor() != want {
		t.Fatal("keyboard moved from old cursor", moved)
	}
	// Canonical palette parameters reproduce the same frozen object, with no
	// private candidate, new page, read or implicit failed-read retry.
	v := navCandidate{Kind: "tag", Target: name, Owner: s, Common: s.repo.Identity(), Worktree: s.repo.Path, Title: "blob"}
	id, args := navigatorCommand(v)
	if id != "tag.open" || args.Revision != object {
		t.Fatal(id, args)
	}
	a.executeNavigator(v)
	latest, _ := a.UICommandResult(a.commands.LatestID())
	if latest.CommandID != "tag.open" || latest.Status != "completed" || len(latest.Tasks) != 0 || s.current() != p || s.pages.Len() != 2 {
		t.Fatal(latest)
	}
	tt := ui.NewTester(func(c *ui.Context) {
		frame := referenceMenuFixture(a, s, sideRow{Kind: "tag", Target: name, Label: name})
		ui.MenuButton(c.Key(frame.plan.token), "tag ref", func(m *ui.Menu) { renderNavigationMenuFixture(a, m, frame) })
	}, 400, 300)
	if err := tt.Click("tag ref"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("查看标签详情"); err != nil {
		t.Fatal(err)
	}
	latest, _ = a.UICommandResult(a.commands.LatestID())
	if latest.CommandID != "tag.open" || len(latest.Receipts) != 1 || tag.ObjectFact.In(latest.Receipts[0].Effects[0].After).OID != object {
		t.Fatal(latest)
	}
	state := a.UIState()
	token := state.Token
	state.Repositories[0].Pages[1].Tag.Object.OID = "external mutation"
	if a.UIState().Token != token || p.tagContent.Info().OID != object || a.UIState().Repositories[0].Pages[1].Tag.Object.OID != object {
		t.Fatal("tag state impure or aliased")
	}
	_ = origin
}

func TestTagPendingAndLoadedRestoreFrozenObjectWithoutReplay(t *testing.T) {
	for _, pending := range []bool{true, false} {
		t.Run(map[bool]string{true: "pending", false: "loaded"}[pending], func(t *testing.T) {
			a, _, _ := readingFixture(t)
			name, object := typedTagFixture(t, a, "annotated")
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest("tag.open", string(cmdexec.EncodeArgs(tabExample{Target: name}))))
			p := a.current().current()
			if !pending {
				fileSelectionApply(t, q)
			}
			saved := capturePage(p)
			data, _ := json.Marshal(saved)
			var decoded savedPage
			if err := json.Unmarshal(data, &decoded); err != nil {
				t.Fatal(err)
			}
			if decoded.SourceRev != object || decoded.SearchText != name {
				t.Fatal("lost frozen object")
			}
			openTestPanel(t, a, "commands.open", formExample{Target: "tag.open"})
			a.commandPanel.State = a.commandPanel.WithField("target", "draft tag").WithField("revision", "unsubmitted object")
			panel := a.snapshotCommandPanel()
			recentTagGit(t, a, "tag", "-f", "-a", "typed-annotated", "-m", "Moved", "HEAD^")
			b := &App{prefs: defaults()}
			b.prefs.NavigatorRecent = navigator.Records(a.prefs.NavigatorRecent.Save())
			mru, _ := json.Marshal(b.prefs.NavigatorRecent)
			dest := newPage(p.repo, "restored", "tag")
			owner := &session{repo: p.repo, pages: workspacenav.Of(dest)}
			b.sessions = workspacenav.Of(owner)
			queue := fileSelectionQueue(b)
			b.restoreCommandPanel(panel)
			dest.awaitRestore(&decoded)
			b.readRestoredPage(owner, dest)
			for dest.primaryJob.Busy || dest.detailJob.Busy || dest.fileJob.Busy {
				fileSelectionApply(t, queue)
			}
			after, _ := json.Marshal(b.prefs.NavigatorRecent)
			if !dest.tagContent.Loaded() || dest.tagContent.Info().OID != object || dest.tagContent.Info().Message != "Typed annotation annotated\n" || b.commands.Count() != 0 || !reflect.DeepEqual(mru, after) || b.commandPanel.Value("revision") != "unsubmitted object" || tagUIState(dest).RequestID != "" {
				t.Fatal("restore followed moved ref/replayed/lost draft", dest.tagContent)
			}
			if again := capturePage(dest); tagUIState(dest).Name != name || again.SearchText != name || again.Inputs.Text != name {
				t.Fatal("restore lost the tag name", tagUIState(dest).Name, again.SearchText)
			}
			if pending {
				fileSelectionApply(t, q)
				done, _ := a.UICommandResult(r.RequestID)
				if done.Status != "completed" {
					t.Fatal(done)
				}
			}
			owner.stop()
			if b.bindingFactory != nil {
				b.bindingFactory.Close()
			}
		})
	}
}

func (p *page) nameTag(name string) { p.showTag(tag.Target{Name: name, Object: p.SourceRevision()}) }

func TestTagPageBelongsToItsWorktree(t *testing.T) {
	a, origin, _ := readingFixture(t)
	name, object := typedTagFixture(t, a, "annotated")
	s := a.current()
	elsewhere := *origin.repo
	elsewhere.Path += "-other-worktree"
	p := newPage(&elsewhere, "Tag", "tag")
	p.installPageState(p.WithRevision(object))
	p.nameTag(name)
	s.pages.Append(p)
	target := tag.Target{Name: name, Object: object}
	if found, ok := newTagHost(availabilityContext{App: a, owner: s, page: origin}).Find(target); ok {
		t.Fatal("reused the page of another worktree", found.ID())
	}
	if found, ok := newTagHost(availabilityContext{App: a, owner: s, page: p}).Find(target); !ok || found.ID() != p.ID() {
		t.Fatal("did not find the page of its own worktree")
	}
}

func TestOpeningATagEndsAnUndoAndAboutLinksDoNot(t *testing.T) {
	a, _, _ := readingFixture(t)
	name, _ := typedTagFixture(t, a, "annotated")
	fileSelectionQueue(a)
	s, calls := a.current(), 0
	s.undoRun.cancel = func() { calls++ }
	defer func() { s.undoRun.cancel = nil }()
	auxiliaryRun(t, a, "app.about", cmdexec.Empty{})
	if calls != 0 {
		t.Fatal("the About window ended an undo")
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("tag.open", string(cmdexec.EncodeArgs(tabExample{Target: name})))); r.Status == "rejected" || calls != 1 {
		t.Fatal("opening a tag left the undo running", r, calls)
	}
}

func TestTagReadForAnotherObjectIsDropped(t *testing.T) {
	for _, change := range []bool{false, true} {
		a, p, wait := readingFixture(t)
		name, _ := typedTagFixture(t, a, "annotated")
		readRun(t, a, wait, "tag.open", tabExample{Target: name})
		p = a.current().current()
		before := p.tagContent
		q := fileSelectionQueue(a)
		r := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", `{}`))
		for !p.primaryJob.Busy {
			fileSelectionApply(t, q) // the repository is opened again first
		}
		p.tagContent = tag.Content{}
		if change {
			p.installPageState(p.WithRevision(p.repo.Head))
		}
		for r.Status == "accepted" {
			fileSelectionApply(t, q)
			r = mustUICommandResult(t, a, r.RequestID)
		}
		if p.tagContent.Loaded() == change || !change && p.tagContent.Info() != before.Info() {
			t.Fatal("wrong tag content after its object changed", change, r.Status, r.Error)
		}
	}
}

// A tag opened from the page on screen ends what that page was doing. One opened
// for a page in the background leaves the page on screen alone.
func TestOpeningATagStopsOnlyWorkOfThePageOnScreen(t *testing.T) {
	for _, front := range []bool{true, false} {
		a, origin, _ := readingFixture(t)
		name, _ := typedTagFixture(t, a, "annotated")
		fileSelectionQueue(a)
		s, stopped := a.current(), map[string]int{}
		other := newPage(origin.repo, "foreground", pagekind.History)
		s.pages.Append(other)
		if !front {
			s.pages.SelectAt(1)
		}
		slot := func(name string) cmdexec.Slot {
			return cmdexec.Slot{Busy: true, Cancel: func() { stopped[name]++ }}
		}
		a.invokeCommand("ui.focus", "test", panelExample{Page: s.current().ID(), Target: "sidebar"})
		s.workJob, s.locateJob = slot("work"), slot("locate")
		r := a.ExecuteUICommand(a.pageCommandRequest("tag.open", string(cmdexec.EncodeArgs(tabExample{Repository: s.repo.Identity(), Page: origin.ID(), Target: name}))))
		if r.Status == "rejected" {
			t.Fatal(r)
		}
		if front != (stopped["work"] == 1 && stopped["locate"] == 1) || front == s.workJob.Busy || front == s.locateJob.Busy || front != (a.keyboard.Waiting().Key == "") {
			t.Error("in front", front, stopped, s.workJob.Busy, s.locateJob.Busy, a.keyboard.Waiting())
		}
		s.stop()
	}
}

func TestMovingATagPageToItsTopTellsTheComponent(t *testing.T) {
	_, p, _ := readingFixture(t)
	q := newPage(p.repo, "Tag", pagekind.Tag)
	q.tag = q.tag.WithReading(pageview.Reading{X: 3, Y: 40})
	before := q.tag.Moved()
	tagTop(q).move()
	if q.tag.Moved() == before || q.tag.Reading() != (pageview.Reading{X: 3}) {
		t.Fatal(q.tag.Reading(), before, q.tag.Moved())
	}
}
