package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/versions"
	"xggit/internal/gitread"
)

func TestVersionFilesFormalFactsTargetsAndDetachedData(t *testing.T) {
	a, origin, wait := readingFixture(t)
	r := readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	facts := presentationFacts(r, "version-files.changed")
	if len(facts) != 1 || versions.WindowFact.In(facts[0].After).Common != origin.repo.Identity() || !versions.WindowFact.In(facts[0].After).Open {
		t.Fatal(r)
	}
	r = readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	ready := presentationFacts(r, "version-files.loaded")
	if len(ready) != 1 || !versions.WindowFact.In(ready[0].After).Loaded || versions.WindowFact.In(ready[0].After).Revision != origin.repo.Head || versions.WindowFact.In(ready[0].After).Count != 4 || len(r.Tasks) != 1 || r.Tasks[0].Binding == nil || r.Target == nil || versions.WindowFact.In(*r.Target) == nil {
		t.Fatal("missing actual fixed tree", r)
	}
	copy := ready[0].After.Clone()
	versions.WindowFact.In(copy).Selected = "mutated"
	if copy.Equal(ready[0].After) {
		t.Fatal("picker equality ignores actual selected path")
	}
	queried, _ := a.UICommandResult(r.RequestID)
	if versions.WindowFact.In(presentationFacts(queried, "version-files.loaded")[0].After).Selected == "mutated" {
		t.Fatal("picker receipt aliases")
	}
	state := a.UIState().VersionFiles
	state.Candidates[0].Path = "mutated"
	if a.versions.State.Paths()[0] == "mutated" {
		t.Fatal("query leaks writable candidates")
	}
	r = readRun(t, a, wait, "navigation.files.activate", tabExample{Path: "other.txt"})
	p := a.current().current()
	opened := presentationFacts(r, "page.rebuilt")
	closed := presentationFacts(r, "version-files.activated")
	if p == origin || p.SourceRevision() != origin.repo.Head || p.timeline.Query().Path != "other.txt" || versionWindow(a).Open || len(opened) != 1 || len(closed) != 1 || versions.WindowFact.In(closed[0].After).Open || feature.LifecycleFact.In(opened[0].After).PageID != p.ID() || len(opened[0].After.ObjectIDs) != 1 || opened[0].After.ObjectIDs[0] != p.CommitID() {
		t.Fatal("fixed navigation fact wrong", r)
	}
	if len(a.prefs.Recent[p.repo.Identity()]) == 0 || a.prefs.Recent[p.repo.Identity()][0].Target != p.CommitID() {
		t.Fatal("initial commit was not projected from actual fixed page")
	}
	for _, receipt := range r.Receipts {
		if receipt.ExecutionID != r.RequestID {
			t.Fatal("unrelated navigation/close root")
		}
	}
}

func TestVersionFilesFormalEmptyBlameAndRetainedSuccessfulRefreshCache(t *testing.T) {
	a, origin, wait := readingFixture(t)
	s := a.current()
	if err := os.WriteFile(filepath.Join(s.repo.Path, "empty.txt"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "empty.txt"}, {"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-m", "Owned empty file fixture"}} {
		if out, err := exec.Command("git", append([]string{"-C", s.repo.Path}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
	}
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	themeRun(t, a, "navigation.files.configure", tabExample{Revision: "HEAD"})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.activate", tabExample{Path: "empty.txt", Kind: "blame"})
	p := s.current()
	if p == origin || len(p.blame.Lines()) != 0 || !primaryPageReady(p) || !p.primaryReady || p.primaryJob.Completed {
		t.Fatal("valid empty primary data mistaken for missing task data")
	}
	// Preserve the actual successful empty snapshot despite a later refresh
	// failure; activation can reuse it without falsely claiming a new read.
	p.primaryJob.Err = "owned refresh failure"
	p.primaryJob.Completed = false
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: origin.ID()})
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	r := a.ExecuteUICommand(a.pageExportRequest("navigation.files.activate", tabExample{Path: "empty.txt", Kind: "blame"}))
	if r.Status != "completed" || s.current() != p || len(r.Tasks) != 0 || versionWindow(a).Open || len(presentationFacts(r, "page.activated")) != 1 {
		t.Fatal("last successful empty snapshot not distinguished from first failure", r.Status)
	}
}

func TestVersionFilesFormalEffectsContinueWhenRecordingDisabled(t *testing.T) {
	a, origin, wait := readingFixture(t)
	a.actions.Clear()
	a.actions.SetEnabled(false)
	a.prefs.OperationsDisabled = true
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	r := readRun(t, a, wait, "navigation.files.activate", tabExample{Path: "other.txt"})
	if a.current().current() == origin || versionWindow(a).Open || len(presentationFacts(r, "page.rebuilt")) != 1 || len(presentationFacts(r, "version-files.activated")) != 1 || len(a.actions.Snapshot()) != 0 {
		t.Fatal("recording controlled actual fixed navigation", r.Status)
	}
}

func TestVersionFilesFormalFailedOrLoadingEmptyCacheRequiresPrimaryRead(t *testing.T) {
	for _, mode := range []string{"failed", "loading"} {
		t.Run(mode, func(t *testing.T) {
			a, origin, wait := readingFixture(t)
			s := a.current()
			readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
			readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
			cached := newPage(s.repo, "pending file", "file")
			{
				nextQuery := cached.timeline.Query()
				cached.State, nextQuery.Path = cached.WithRevision(s.repo.Head).WithPath("other.txt"), "other.txt"
				cached.timeline = cached.timeline.WithQuery(nextQuery)
			}
			cached.timeline = cached.timeline.WithQuery(gitread.Query{Tips: []string{s.repo.Head}, Path: "other.txt", Kind: "提交", Limit: 200})
			s.pages.Append(cached)
			if mode == "failed" {
				cached.primaryJob.Err = "owned first read failure"
			} else {
				// A real read owns the completion that the second request joins.
				saved := capturePage(cached)
				cached.awaitRestore(&saved)
				a.readRestoredPage(s, cached)
				if !cached.primaryJob.Busy {
					t.Fatal("fixture did not start a snapshot read")
				}
			}
			generation := cached.primaryJob.Seq
			r := a.ExecuteUICommand(a.pageExportRequest("navigation.files.activate", tabExample{Path: "other.txt"}))
			if r.Status != "accepted" || s.current() != origin || !versionWindow(a).Open {
				t.Fatal("empty cache counted as primary success", r.Status)
			}
			if mode == "loading" && cached.primaryJob.Seq != generation {
				t.Fatal("joining the existing load restarted it")
			}
			r = wait(r)
			if r.Status != "completed" || s.current() != cached || !primaryPageReady(cached) || cached.timeline.Len() == 0 || versionWindow(a).Open || s.pages.Len() != 2 {
				t.Fatal("empty cache not read before reuse", r.Status)
			}
		})
	}
}

func TestFixedRecentCachedRestoreCannotOverrideLaterCommitSelection(t *testing.T) {
	a, origin, wait := readingFixture(t)
	s := a.current()
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.activate", tabExample{Path: "other.txt"})
	opened := s.current()
	saved := pageSnapshot(opened)
	recentID := ""
	for _, v := range a.prefs.NavigatorRecent.All() {
		if v.Kind == "page" && v.PageKind == "file" && v.Path == "other.txt" {
			recentID = navigator.RecordID(v)
			break
		}
	}
	if recentID == "" {
		t.Fatal("fixture lacks actual recent file page")
	}
	readRun(t, a, wait, "page.close", cmdexec.Empty{})
	placeholder := newPage(s.repo, opened.Title(), opened.Kind())
	applyPageInputs(placeholder, saved)
	placeholder.awaitRestore(&saved)
	s.pages.Append(placeholder)
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageExportRequest("navigation.recent.open", navigatorInput{Target: recentID}))
	if r.Status != "accepted" || s.current() != origin {
		t.Fatal(r.Status)
	}
	// Real semantic steering stays on the same origin page, with a new commit.
	selected := origin.timeline.ID(origin.timeline.Len() - 1)
	newer := a.ExecuteUICommand(a.pageExportRequest("history.select", historyChoiceInput{Mode: "replace", Commits: []string{selected}, Cursor: selected}))
	for newer.Status == "accepted" {
		fileSelectionApply(t, q)
		newer, _ = a.UICommandResult(newer.RequestID)
	}
	r, _ = a.UICommandResult(r.RequestID)
	if r.Status != "canceled" || s.current() != origin || origin.CommitID() != selected || len(presentationFacts(r, "page.activated")) != 0 {
		t.Fatal("cached restore stole later same-page intent", r.Status, newer.Status)
	}
	for _, ref := range a.commandJobRefs() {
		if ref.job.Command != nil && ref.job.Command.Execution == a.commands.Execution(r.RequestID) {
			t.Fatal("canceled root retained live task slot")
		}
	}
}

func TestVersionFilesFormalReadUsesLatestFilterWithoutRetargetingFixedTree(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("navigation.files.load", "{}"))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	readEpoch := versionWindow(a).ReadEpoch
	observed := a.UIState()
	token := observed.VersionFiles.Token
	at := slices.IndexFunc(observed.Jobs, func(j UIJobState) bool { return j.Name == "version-files" && j.Loading })
	if at < 0 || observed.Jobs[at].Lifecycle == nil || observed.Jobs[at].Lifecycle.Operation != "navigation.files.load" || observed.Jobs[at].Lifecycle.Phase != "requested" {
		t.Fatal("the running read does not say what it is", observed.Jobs)
	}
	themeRun(t, a, "navigation.files.filter", navigatorInput{Query: cmdexec.Text("other"), ProjectionToken: token})
	themeRun(t, a, "navigation.files.configure", tabExample{Kind: "blame", ProjectionToken: a.versions.Token(a.versionsHost())})
	if versionWindow(a).ReadEpoch != readEpoch {
		t.Fatal("reading preference replaced immutable Git request")
	}
	fileSelectionApply(t, q)
	r, _ = a.UICommandResult(r.RequestID)
	if r.Status != "completed" || !versionWindow(a).Loaded || versionWindow(a).Selected != "other.txt" || versionWindow(a).Kind != "blame" || versionWindow(a).Query != "other" || len(presentationFacts(r, "version-files.loaded")) != 1 {
		t.Fatal(r, a.UIState().VersionFiles)
	}
	before := versionWindow(a)
	stale := a.ExecuteUICommand(a.pageExportRequest("navigation.files.select", tabExample{Path: "other.txt", ProjectionToken: token}))
	if stale.Status != "rejected" || len(stale.Receipts) != 0 || versionWindow(a) != before {
		t.Fatal("stale chooser request accepted", stale)
	}
	token = a.versions.Token(a.versionsHost())
	themeRun(t, a, "navigation.files.close", cmdexec.Empty{})
	themeRun(t, a, "navigation.files.open", cmdexec.Empty{})
	stale = a.ExecuteUICommand(a.pageExportRequest("navigation.files.filter", navigatorInput{Query: cmdexec.Text(""), ProjectionToken: token}))
	if stale.Status != "rejected" || versionWindow(a).Query != "other" {
		t.Fatal("chooser reopen ABA accepted", stale)
	}
}

func TestVersionFilesFormalRepositoryCloseOwnsInvalidationAndPaintIsReadOnly(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	r := a.ExecuteUICommand(a.pageCommandRequest("repo.close", "{}"))
	if r.Status != "completed" || versionWindow(a).Open || versionWindow(a).Loaded || versionWindow(a).Count != 0 {
		t.Fatal("repository close left picker ownership", r)
	}
	if len(presentationFacts(r, "version-files.context.invalidated")) != 1 {
		t.Fatal("invalidation not on repository execution", r)
	}
	before := versionWindow(a)
	state := a.UIState()
	if after := a.UIState(); !reflect.DeepEqual(state.VersionFiles, after.VersionFiles) || versionWindow(a) != before {
		t.Fatal("query changed picker business state")
	}
}

func TestVersionFilesFormalLateFixedReadKeepsPickerKindAndOrigin(t *testing.T) {
	a, origin, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	// A newer picker selection must revoke this pending fixed navigation,
	// even though its original Git read was already admitted.
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageExportRequest("navigation.files.activate", tabExample{Path: "other.txt", Kind: "blame"}))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	themeRun(t, a, "navigation.files.filter", navigatorInput{Query: cmdexec.Text("README")})
	fileSelectionApply(t, q)
	r, _ = a.UICommandResult(r.RequestID)
	if r.Status != "canceled" || a.current().current() != origin || !versionWindow(a).Open || versionWindow(a).Kind != "history" || len(presentationFacts(r, "page.rebuilt")) != 0 || len(presentationFacts(r, "version-files.activated")) != 0 {
		t.Fatal("late navigation replaced new picker intent", r)
	}
}

func TestVersionFilesFormalCachedSnapshotRestoresBeforeActivation(t *testing.T) {
	for _, kind := range []string{"history", "blame"} {
		t.Run(kind, func(t *testing.T) {
			a, origin, wait := readingFixture(t)
			s := a.current()
			readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
			readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
			readRun(t, a, wait, "navigation.files.activate", tabExample{Path: "other.txt", Kind: kind})
			opened := s.current()
			opened.timeline = opened.timeline.WithDraft(opened.timeline.Draft().WithText("unsubmitted snapshot input"))
			saved := pageSnapshot(opened)
			readRun(t, a, wait, "page.close", cmdexec.Empty{})
			if s.current() != origin {
				t.Fatal("fixture origin lost")
			}
			// Install an inactive saved placeholder directly, as startup does.
			placeholder := newPage(s.repo, opened.Title(), opened.Kind())
			applyPageInputs(placeholder, saved)
			placeholder.awaitRestore(&saved)
			s.pages.Append(placeholder)
			readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageExportRequest("navigation.files.activate", tabExample{Path: "other.txt"}))
			if r.Status != "accepted" || s.current() != origin || !versionWindow(a).Open {
				t.Fatal("placeholder counted as navigation success", r.Status)
			}
			if kind == "history" {
				fileSelectionApply(t, q)
				if s.current() != origin || !versionWindow(a).Open || placeholder.timeline.Len() != 0 {
					t.Fatal("identity-only restore was mistaken for primary content")
				}
			}
			r = waitExport(t, a, q, r)
			if r.Status != "completed" || s.current() != placeholder || versionWindow(a).Open || s.pages.Len() != 2 || placeholder.parkedReading() != nil || placeholder.restoring() || placeholder.listTarget() != nil || placeholder.timeline.Draft().Text() != "unsubmitted snapshot input" {
				t.Fatal("cached snapshot not restored before activation", r.Status, s.current() == placeholder, s.pages.Len(), placeholder.parkedReading() != nil, placeholder.restoring(), placeholder.listTarget() != nil, placeholder.timeline.Draft().Text())
			}
			if kind == "history" && placeholder.timeline.Len() == 0 || kind == "blame" && len(placeholder.blame.Lines()) == 0 {
				t.Fatal("empty restored primary content")
			}
			if len(presentationFacts(r, "version-files.activated")) != 1 {
				t.Fatal("missing same-root attached close", r)
			}
		})
	}
}

func TestVersionFilesFormalTaskReleasesOwnedSlot(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("navigation.files.load", "{}"))
	tracked := a.current().versionFilesJob.Command
	if tracked == nil || tracked.Slot != &a.current().versionFilesJob || tracked.Generation != a.current().versionFilesJob.Seq {
		t.Fatal("task omitted original slot ownership")
	}
	fileSelectionApply(t, q)
	r, _ = a.UICommandResult(r.RequestID)
	if r.Status != "completed" || tracked.Slot != nil {
		t.Fatal("terminal retained writable task slot", r)
	}
}
