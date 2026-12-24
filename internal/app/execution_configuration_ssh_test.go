package app

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/workspacenav"
)

func TestExecutionConfigurationRealSSHProbeCancellation(t *testing.T) {
	file := os.Getenv("XGGIT_APP_SSH_FIXTURE")
	if file == "" {
		t.Skip("opt-in owned SSH configuration fixture")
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
		t.Fatal("not an owned probe fixture")
	}
	root := sshRecoveryShellQuote(f.Root)
	if strings.TrimSpace(f.remote(t, "cat "+root+"/owner")) != "xggit-owned-k5b" {
		t.Fatal("missing fixture owner")
	}
	probeDir := strings.TrimSpace(f.remote(t, "set -eu\ntest \"$(cat "+root+"/owner)\" = xggit-owned-k5b\nmktemp -d "+sshRecoveryShellQuote(f.Root+"/probe.XXXXXXXX")+"\n"))
	if !strings.HasPrefix(probeDir, f.Root+"/probe.") || strings.ContainsAny(probeDir, "\r\n") {
		t.Fatal("invalid owned probe directory")
	}
	probeRoot := sshRecoveryShellQuote(probeDir)
	defer f.remote(t, "test \"$(cat "+root+"/owner)\" = xggit-owned-k5b && rm -rf -- "+probeRoot)
	script := "#!/bin/sh\nroot=$(dirname \"$0\")\ncase $(cat \"$root/mode\") in slow) printf '%s\\n' \"$$\" >> \"$root/ready\"; exec /bin/sleep 30;; esac\nexec /usr/bin/git \"$@\"\n"
	f.remote(t, "set -eu\ntest \"$(cat "+root+"/owner)\" = xggit-owned-k5b\nprintf '%s' "+sshRecoveryShellQuote(script)+" > "+probeRoot+"/git\nchmod 700 "+probeRoot+"/git\n")
	mode := func(value string) {
		f.remote(t, "set -eu\ntest \"$(cat "+root+"/owner)\" = xggit-owned-k5b\nrm -f "+probeRoot+"/ready\nprintf '%s\\n' "+sshRecoveryShellQuote(value)+" > "+probeRoot+"/mode")
	}

	mode("normal")
	defer mode("normal")
	fingerprint := func() string {
		return f.remote(t, "cd "+sshRecoveryShellQuote(f.Repo)+" && find . -type f -exec shasum -a 256 {} \\; | LC_ALL=C sort")
	}
	before := fingerprint()
	defer func() {
		if fingerprint() != before {
			t.Error("probe changed remote Git data")
		}
	}()
	a, _, _ := operationFixture(t)
	a.sessions = workspacenav.Tabs[*session]{}
	queue, wait := gitSettingQueue(t, a)
	t.Cleanup(func() {
		a.cancelUICommands()
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	profiles := cmdkernel.Key(a.prefs.SSHProfiles)
	args := cmdexec.Args{Host: f.Host, Git: probeDir + "/git", Adapter: "ssh-native"}
	run := func() cmdexec.Result { return a.ExecuteUICommand(a.pageExportRequest("repo.ssh.probe", args)) }
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
	auxiliaryRun(t, a, "repo.draft", cmdexec.Args{Target: "ssh", Fields: []cmdexec.FormField{{Name: "host", Value: f.Host}, {Name: "git", Value: probeDir + "/git"}, {Name: "adapter", Value: "ssh-native"}}})
	tt := ui.NewTester(a.sshOpenView, 700, 650)
	roots := len(a.commands.order)
	if err := tt.Click(a.tr("测试连接")); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) != roots+1 {
		t.Fatal("real SSH UI probe did not submit one root", a.error)
	}
	r, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	r = wait(r.RequestID)
	if r.Status != "completed" || len(presentationFacts(r, "ssh.probed")) != 1 || testedServer(a) == nil || testedServer(a).GitVersion == "" || a.sessions.Len() != 0 || cmdkernel.Key(a.prefs.SSHProfiles) != profiles {
		t.Fatal("real SSH verification did not publish isolated success", r.Status, r.Error)
	}
	mode("slow")
	r = run()
	deadline := time.Now().Add(12 * time.Second)
	var pids []string
	for time.Now().Before(deadline) {
		pids = strings.Fields(f.remote(t, "cat "+probeRoot+"/ready 2>/dev/null || :"))
		if len(pids) > 0 {
			break
		}
		select {
		case fn := <-queue:
			fn()
		default:
		}
		time.Sleep(30 * time.Millisecond)
	}
	if len(pids) == 0 {
		t.Fatal("controlled remote probe did not start")
	}
	tt = ui.NewTester(a.sshOpenView, 700, 650)
	roots = len(a.commands.order)
	if err := tt.Click(a.tr("取消")); err != nil {
		t.Fatal(err)
	}
	c, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if c.Status != "completed" || c.CommandID != "task.cancel" || len(a.commands.order) != roots+1 {
		t.Fatal("real SSH UI cancellation failed", c.Status, c.CommandID, a.error)
	}
	r = wait(r.RequestID)
	if r.Status != "canceled" || len(presentationFacts(r, "ssh.probed")) != 0 || testedServer(a) != nil {
		t.Fatal("canceled remote probe published success", r.Status)
	}
	mode("normal")
	r = run()
	r = wait(r.RequestID)
	if r.Status != "completed" || testedServer(a) == nil || a.sessions.Len() != 0 || cmdkernel.Key(a.prefs.SSHProfiles) != profiles {
		t.Fatal("explicit probe retry changed repositories or saved connections", r.Status)
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("invalid owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null; then printf alive; fi")) != "" {
			t.Fatal("canceled remote probe left owned process")
		}
	}
	t.Log("real SSH probe/actual fact, cancellation/no success, explicit retry, no endpoint save or repository open, full Git fingerprint and owned PID release verified")
}
