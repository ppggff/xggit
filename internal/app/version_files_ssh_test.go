package app

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/operation"
	"xggit/internal/workspacenav"
)

func TestVersionFilesRealSSH(t *testing.T) {
	host, repo := os.Getenv("XGGIT_VERSION_FILES_SSH_HOST"), os.Getenv("XGGIT_VERSION_FILES_SSH_REPO")
	if host == "" || repo == "" {
		t.Skip("opt-in owned SSH fixture")
	}
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	transport, err := gitread.NewSSHTransport()
	if err != nil {
		t.Fatal(err)
	}
	defer transport.Close()
	cfg, err := transport.Bind(gitread.SSHConfig{Host: host, Adapter: "ssh-native"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	ctx = gitread.WithSSH(ctx, cfg)
	r, err := gitread.Open(ctx, cfg.Location(repo))
	if err != nil {
		t.Fatal(err)
	}
	queue := make(chan func(), 100)
	a := &App{prefs: defaults(), actions: operation.New(), sshTransport: transport, uiPost: func(fn func()) { queue <- fn }}
	p := newPage(r, "history", "history")
	s := &session{repo: r, pages: workspacenav.Of(p)}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{})
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{})
	a.sessions = workspacenav.Of(s)
	t.Cleanup(func() {
		s.stop()
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	a.refreshTheme()
	wait := func(result cmdexec.Result) cmdexec.Result {
		deadline := time.After(60 * time.Second)
		for result.Status == "accepted" {
			select {
			case fn := <-queue:
				fn()
			case <-deadline:
				t.Fatal("SSH read timeout")
			}
			result, _ = a.UICommandResult(result.RequestID)
		}
		return result
	}
	for _, kind := range []string{"history", "blame"} {
		readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
		readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
		readRun(t, a, wait, "navigation.files.filter", navigatorInput{Query: cmdexec.Text("README")})
		if versionWindow(a).Revision != r.Head || versionWindow(a).Count == 0 {
			t.Fatal("wrong SSH snapshot")
		}
		readRun(t, a, wait, "navigation.files.activate", tabExample{Path: "README.md", Kind: kind})
		page := s.current()
		if pageIdentityFor(page).Key != r.Head || page.timeline.Query().Path != "README.md" || kind == "history" && page.timeline.Len() == 0 || kind == "blame" && len(page.blame.Lines()) == 0 {
			t.Fatal("wrong SSH open")
		}
		t.Log(kind, r.Head, versionWindow(a).Count)
		closePageForTest(t, a, s)
	}
	latest, err := gitread.Open(ctx, r.Location())
	if err != nil || latest.Head != r.Head {
		t.Fatal("HEAD changed", err)
	}
}

// The controlled executable and every PID below belong to the explicitly
// marked remote fixture. Normal tests never opt in or touch a remote mode.
func TestVersionFilesRealSSHCancelAndLateActivation(t *testing.T) {
	file := os.Getenv("XGGIT_APP_SSH_FIXTURE")
	if file == "" {
		t.Skip("opt-in owned SSH cancellation fixture")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var f appSSHRecoveryFixture
	if err = json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(f.Root, "/tmp/xggit-k5b.") || f.Repo != f.Root+"/repository" || f.Git != f.Root+"/controlled-git" || f.Host == "" {
		t.Fatal("not an owned picker fixture")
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
	before := fingerprint()
	defer func() {
		if got := fingerprint(); got != before {
			t.Error("picker acceptance changed remote Git data")
		}
	}()
	a, _, _ := operationFixture(t)
	a.sessions = workspacenav.Tabs[*session]{}
	queue := make(chan func(), 200)
	a.uiPost = func(fn func()) { queue <- fn }
	defer func() {
		a.cancelUICommands()
		for _, s := range a.sessions.All() {
			s.stop()
		}
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	}()
	wait := func(r cmdexec.Result) cmdexec.Result {
		deadline := time.After(30 * time.Second)
		for r.Status == "accepted" {
			select {
			case fn := <-queue:
				fn()
			case <-deadline:
				t.Fatal("owned SSH picker command timeout", r.CommandID)
			}
			r, _ = a.UICommandResult(r.RequestID)
		}
		return r
	}
	ready := func() []string {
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
		t.Fatal("owned remote picker read did not start")
		return nil
	}
	readRun(t, a, wait, "repo.ssh.open", sourceExample{Host: f.Host, Path: f.Repo, Git: f.Git, Adapter: "ssh-native"})
	s, p := a.current(), a.current().current()
	commit, path := p.CommitID(), p.CurrentPath()
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	mode("slow")
	pending := a.ExecuteUICommand(a.pageExportRequest("navigation.files.load", cmdexec.Empty{}))
	loadPIDs := ready()
	readRun(t, a, wait, "navigation.files.cancel", cmdexec.Empty{})
	canceled := wait(pending)
	if canceled.Status != "canceled" || versionWindow(a).Loaded || len(presentationFacts(canceled, "version-files.loaded")) != 0 || s.current() != p {
		t.Fatal("canceled SSH tree published a snapshot", canceled.Status)
	}
	mode("normal")
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	oid, snapshot := versionWindow(a).Revision, versionWindow(a).Snapshot
	mode("slow")
	pending = a.ExecuteUICommand(a.pageExportRequest("navigation.files.activate", tabExample{Path: "README.md"}))
	activationPIDs := ready()
	readRun(t, a, wait, "navigation.files.filter", navigatorInput{Query: cmdexec.Text("README")})
	canceled = wait(pending)
	if canceled.Status != "canceled" || !versionWindow(a).Open || !versionWindow(a).Loaded || versionWindow(a).Snapshot != snapshot || s.current() != p || p.CommitID() != commit || p.CurrentPath() != path || len(presentationFacts(canceled, "page.rebuilt")) != 0 || len(presentationFacts(canceled, "version-files.activated")) != 0 {
		t.Fatal("late SSH activation changed the current reading", canceled.Status)
	}
	mode("normal")
	r := readRun(t, a, wait, "navigation.files.activate", tabExample{Path: "README.md"})
	if s.current() == p || s.current().SourceRevision() != oid || s.current().timeline.Query().Path != "README.md" || len(s.current().timeline.Commits()) == 0 || versionWindow(a).Open || len(presentationFacts(r, "page.rebuilt")) != 1 || len(presentationFacts(r, "version-files.activated")) != 1 {
		t.Fatal("explicit SSH retry lacks actual fixed-page success")
	}
	for _, pid := range append(loadPIDs, activationPIDs...) {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("invalid fixture PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null; then printf alive; fi")) != "" {
			t.Fatal("canceled owned SSH process survived")
		}
	}
	t.Log("actual remote tree cancellation and stale fixed-file cancellation retained reading; explicit retry installed fixed OID; all owned PIDs released; full Git fingerprint unchanged")
}
