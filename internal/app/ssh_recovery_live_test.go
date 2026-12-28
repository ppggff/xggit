package app

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/discussion"
	"xggit/internal/feature/workspace"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

type appSSHRecoveryFixture struct{ Host, Root, Repo, Git string }

func sshRecoveryShellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
func (f appSSHRecoveryFixture) remote(t *testing.T, script string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/ssh", "-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=8", "-o", "ControlMaster=no", "-o", "ControlPath=none", f.Host, "/bin/sh -s")
	cmd.Stdin = strings.NewReader(script)
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("controlled SSH: %v: %s", err, b)
	}
	return string(b)
}
func TestRealAppSSHDisconnectRetryCancelAndCurrentRestore(t *testing.T) {
	file := os.Getenv("XGGIT_APP_SSH_FIXTURE")
	if file == "" {
		t.Skip("opt-in application-owned SSH recovery fixture")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var f appSSHRecoveryFixture
	if err = json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.Host != os.Getenv("XGGIT_TEST_SSH_HOST") || (gitread.SSHConfig{Host: f.Host}).Validate() != nil || !strings.HasPrefix(f.Root, "/tmp/xggit-k5b.") || strings.ContainsAny(strings.TrimPrefix(f.Root, "/tmp/xggit-k5b."), "/\x00\r\n") || f.Repo != f.Root+"/repository" || f.Git != f.Root+"/controlled-git" {
		t.Fatal("not an owned recovery fixture")
	}
	root := sshRecoveryShellQuote(f.Root)
	if strings.TrimSpace(f.remote(t, "cat "+root+"/owner")) != "xggit-owned-k5b" {
		t.Fatal("missing fixture ownership marker")
	}
	mode := func(value string) {
		f.remote(t, "rm -f "+root+"/ready; printf '%s\\n' "+sshRecoveryShellQuote(value)+" > "+root+"/mode")
	}
	mode("normal")
	defer mode("normal")
	fingerprint := func() string {
		return f.remote(t, "cd "+sshRecoveryShellQuote(f.Repo)+" && find . -type f -exec shasum -a 256 {} \\; | LC_ALL=C sort")
	}
	beforeRepo := fingerprint()
	if !strings.Contains(beforeRepo, "./.git/HEAD") || !strings.Contains(beforeRepo, "./README.md") {
		t.Fatal("incomplete owned repository fingerprint")
	}
	defer func() {
		if got := fingerprint(); got != beforeRepo {
			t.Error("read-only acceptance changed owned Git repository")
		}
	}()
	a, _, _ := operationFixture(t)
	a.sessions = workspacenav.Tabs[*session]{}
	catalogLoadForTest(t, a)
	a.loadCollaboration()
	if a.collaboration.store == nil {
		t.Fatal(a.collaboration.err)
	}
	t.Cleanup(a.collaboration.store.Close)
	queue := make(chan func(), 200)
	a.uiPost = func(fn func()) { queue <- fn }
	wait := func(r cmdexec.Result) cmdexec.Result {
		t.Helper()
		deadline := time.After(25 * time.Second)
		for r.Status == "accepted" {
			select {
			case fn := <-queue:
				fn()
			case <-deadline:
				t.Fatalf("application SSH command timeout %s", r.CommandID)
			}
			r, _ = a.UICommandResult(r.RequestID)
		}
		return r
	}
	// Record only control-path options of children started by this test App.
	// The client still executes real OpenSSH, not a fake remote command.
	bin := t.TempDir()
	controlLog := filepath.Join(bin, "controls")
	wrapper := "#!/bin/sh\nfor arg do case \"$arg\" in ControlPath=/tmp/xggit-ssh-*) printf '%s\\n' \"${arg#ControlPath=}\" >> " + sshRecoveryShellQuote(controlLog) + ";; esac; done\nexec /usr/bin/ssh \"$@\"\n"
	if err = os.WriteFile(filepath.Join(bin, "ssh"), []byte(wrapper), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	defer func() {
		a.cancelUICommands()
		for _, s := range a.sessions.All() {
			s.stop()
		}
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	}()
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Empty{})
	auxiliaryRun(t, a, "repo.draft", formExample{Target: "ssh", Fields: []cmdexec.FormField{{Name: "host", Value: f.Host}, {Name: "path", Value: f.Repo}, {Name: "git", Value: f.Git}, {Name: "adapter", Value: "ssh-native"}}})
	tt := ui.NewTester(a.sshOpenView, 700, 700)
	roots := a.commands.Len()
	if err := tt.Click(a.tr("打开")); err != nil {
		t.Fatal(err)
	}
	if a.commands.Len() != roots+1 {
		t.Fatal("real SSH open UI did not submit one root", a.error)
	}
	opened, _ := a.UICommandResult(a.commands.LatestID())
	opened = wait(opened)
	if len(presentationFacts(opened, "ssh.connection.saved")) != 1 || len(presentationFacts(opened, "panel.closed")) != 1 || sshForm(a).Open {
		t.Fatal("real SSH open lacks actual saved endpoint and original-root closure", opened.Status, opened.Error)
	}
	if opened.Status != "completed" {
		t.Fatal("open", opened.Error)
	}
	s, p := a.current(), a.current().current()
	if p.CommitID() == "" || p.CurrentPath() == "" || p.timeline.Len() != 2 {
		t.Fatal("remote reading not loaded")
	}
	const searchDraft = "unsent remote recovery"
	const commentDraft = "未提交的 SSH 恢复测试草稿"
	draft := a.ExecuteUICommand(a.pageCommandRequest("search.input", string(cmdexec.EncodeArgs(termExample{Query: cmdexec.Text(searchDraft)}))))
	if draft.Status != "completed" {
		t.Fatal("edit draft", draft.Error)
	}
	editor := "thread:commit:" + p.CommitID()
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: editor})
	comment, _, err := discussion.DraftRequest(a.collaboration.store.Snapshot(), a.collaborationSpace(s), p.ID(), editor)
	if err != nil {
		t.Fatal(err)
	}
	comment.Body = commentDraft
	if result := collabRun(t, a, p, "collaboration.draft", comment); result.Status != "completed" {
		t.Fatal("save comment draft", result)
	}
	draftKey := p.ID() + "/" + editor
	originalDraft := a.collaboration.store.Snapshot().Drafts[draftKey]
	if originalDraft.Body != commentDraft || originalDraft.Page != p.ID() {
		t.Fatal("test comment draft was not saved to the current page")
	}
	body := func() string {
		value := p.fileBody.Text()
		if p.hasSource() {
			value += bodyTextForTest(t, p, "source")
		}
		if p.hasDiff() {
			value += bodyTextForTest(t, p, "old") + bodyTextForTest(t, p, "new")
		}
		return value
	}
	selected, path, pageID, content := p.CommitID(), p.CurrentPath(), p.ID(), body()
	if content == "" {
		t.Fatal("remote file body not loaded")
	}
	profiles := cmdkernel.Key(a.prefs.SSHProfiles)
	checkDraft := func(store *collaboration.Store) {
		t.Helper()
		state := store.Snapshot()
		if !reflect.DeepEqual(state.Drafts[draftKey], originalDraft) || len(state.Drafts) != 1 || len(state.Threads) != 0 || len(state.Comments) != 0 {
			t.Fatal("test comment draft was changed, moved, or published")
		}
	}
	checkReading := func(stage string) {
		t.Helper()
		if a.sessions.Len() != 1 || s.pages.Len() != 1 || a.current() != s || s.current() != p || p.ID() != pageID || p.CommitID() != selected || p.CurrentPath() != path || body() != content {
			t.Fatalf("%s changed the active repository, page or file content", stage)
		}
		if p.timeline.Draft().Text() != searchDraft || p.timeline.Query().Text != "" || p.notes.Editing() != editor {
			t.Fatalf("%s changed the search draft, applied query or comment editor", stage)
		}
		checkDraft(a.collaboration.store)
		if profiles != cmdkernel.Key(a.prefs.SSHProfiles) {
			t.Fatalf("%s changed the saved connection", stage)
		}
	}
	checkRefresh := func(result cmdexec.Result, status, taskStatus string, publications int) {
		t.Helper()
		if result.Status != status || len(presentationFacts(result, "repository.refreshed")) != publications {
			t.Fatalf("refresh outcome: status=%s error=%v receipts=%v", result.Status, result.Error, result.Receipts)
		}
		for _, task := range result.Tasks {
			if task.Kind == "refresh-repository" && task.Status == taskStatus && task.Binding != nil && task.Binding.Backend == "ssh-native" {
				return
			}
		}
		t.Fatalf("refresh has no real SSH task with status %s: %+v", taskStatus, result.Tasks)
	}
	ready := func() []string {
		t.Helper()
		deadline := time.Now().Add(12 * time.Second)
		for time.Now().Before(deadline) {
			if pids := strings.Fields(f.remote(t, "cat "+root+"/ready 2>/dev/null || :")); len(pids) > 0 {
				return pids
			}
			select {
			case fn := <-queue:
				fn()
			default:
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatal("remote controlled read did not start")
		return nil
	}
	mode("slow")
	interrupted := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", `{}`))
	closedOwned := ready()
	controls, err := os.ReadFile(controlLog)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Fields(string(controls))
	if len(lines) == 0 {
		t.Fatal("no owned control socket recorded")
	}
	socket := lines[len(lines)-1]
	if !strings.HasPrefix(socket, "/tmp/xggit-ssh-") || filepath.Dir(socket) == "/tmp" {
		t.Fatal("not our private socket")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	output, err := exec.CommandContext(ctx, "/usr/bin/ssh", "-T", "-o", "BatchMode=yes", "-S", socket, "-O", "exit", f.Host).CombinedOutput()
	cancel()
	if err != nil {
		t.Fatal("close own private master", err, string(output))
	}
	failed := wait(interrupted)
	checkRefresh(failed, "failed", "ssh-error", 0)
	if failed.Error == nil || failed.Error.Code != "task_failed" {
		t.Fatal("socket interruption did not surface application failure", failed.Status, failed.Error)
	}
	checkReading("disconnect")
	t.Log("real private master terminated during App refresh: failed, previous reading and input retained")
	mode("normal")
	recovered := wait(a.ExecuteUICommand(a.pageCommandRequest("page.refresh", `{}`)))
	checkRefresh(recovered, "completed", "ok", 1)
	checkReading("reconnect")
	t.Log("same App and source explicitly refreshed after private-connection loss; no duplicate repository/page")
	mode("slow")
	pending := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", `{}`))
	cancelOwned := ready()
	var cancelRequest *UICommandRequest
	for _, j := range a.UIState().Jobs {
		if j.Owner == pageID && j.ExecutionID == pending.RequestID && j.Loading && j.Cancel != nil {
			cancelRequest = j.Cancel
			break
		}
	}
	if cancelRequest == nil {
		t.Fatal("loading job has no stable cancellation command")
	}
	canceled := wait(a.ExecuteUICommand(*cancelRequest))
	if canceled.Status != "completed" || len(presentationFacts(canceled, "task.cancel.requested")) != 1 {
		t.Fatal("task.cancel did not cancel refresh", canceled.Error)
	}
	stopped := wait(pending)
	if stopped.Status != "canceled" || len(presentationFacts(stopped, "repository.refreshed")) != 0 {
		t.Fatal("canceled refresh published a result", stopped.Status, stopped.Error)
	}
	checkReading("cancel")
	mode("normal")
	last := wait(a.ExecuteUICommand(a.pageCommandRequest("page.refresh", `{}`)))
	checkRefresh(last, "completed", "ok", 1)
	checkReading("retry after cancel")
	// Current-version workspace retains inputs and source, never a command to
	// resume. Actual native process restart is validated separately.
	snapshot, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(snapshot, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Sessions) != 1 || saved.ActiveRepo != s.repo.Location() || saved.Sessions[0].Path != saved.ActiveRepo || len(saved.Sessions[0].Pages) != 1 {
		t.Fatal("workspace lost the remote owner or duplicated the page")
	}
	savedPage := saved.Sessions[0].Pages[0]
	if savedPage.PageID != pageID || savedPage.Commit != selected || savedPage.CurrentPath != path || savedPage.Inputs == nil || savedPage.Inputs.Text != searchDraft || savedPage.Collaboration.Editing != editor {
		t.Fatal("workspace lost the page, reading target or draft")
	}
	b := &App{prefs: defaults(), resume: &workspaceRuntime{panels: &saved.Panels, input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}}
	b.restorePanels()
	if b.commands.Len() != 0 {
		t.Fatal("panel restoration replayed an operation")
	}
	for _, job := range b.UIState().Jobs {
		if job.Loading {
			t.Fatal("panel restoration started a job", job.Name)
		}
	}
	a.collaboration.store.Close()
	reopened, err := collaboration.Open(filepath.Dir(prefPath()))
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	checkDraft(reopened)
	// Assert all recorded controlled slow PIDs disappeared, not merely that UI
	// returned canceled. The remote supervisor owns these processes.
	pids := append(closedOwned, cancelOwned...)
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal(err)
		}
		if alive := strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null; then printf alive; fi")); alive != "" {
			t.Fatal("canceled owned remote process survived", pid)
		}
	}
	if report := os.Getenv("XGGIT_APP_SSH_REPORT"); report != "" {
		result := map[string]any{"host": f.Host, "repo": f.Repo, "disconnectStatus": failed.Status, "retryStatus": recovered.Status, "cancelStatus": stopped.Status, "retryAfterCancelStatus": last.Status, "page": pageID, "commit": selected, "file": path, "inputPreserved": true, "commentDraftReopened": true, "connectionProfileUnchanged": true, "snapshotNoReplay": true, "scope": "application commands over real SSH with own private-master termination; not physical network loss"}
		raw, _ := json.MarshalIndent(result, "", "  ")
		if err = os.WriteFile(report, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("application SSH recovery passed at %s / %s", selected, path)
}
