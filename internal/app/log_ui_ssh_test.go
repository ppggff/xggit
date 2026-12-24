package app

import (
	"context"
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
	"xggit/internal/workspacenav"
)

func TestLogConsoleRealSSHActualCopyAndSnapshotRestore(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "logs")
	prior := diagnostic.Default
	store := diagnostic.New()
	diagnostic.Default = store
	cfg := store.Config()
	cfg.Level = "debug"
	cfg.Save = true
	cfg.CaptureGit = true
	store.Configure(cfg)
	store.StartDisk(t.TempDir())
	t.Cleanup(func() { store.Close(context.Background()); diagnostic.Default = prior })
	a, _, _ := operationFixture(t)
	a.sessions = workspacenav.Tabs[*session]{}
	_, wait := gitSettingQueue(t, a)
	t.Cleanup(func() {
		a.cancelUICommands()
		a.releaseDiagnosticLifetime()
		a.diagnostic.job.Stop()
		a.diagnostic.liveJob.Stop()
		for _, s := range a.sessions.All() {
			s.stop()
		}
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	r := a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.open", string(cmdexec.EncodeArgs(cmdexec.Args{Host: f.Host, Path: f.Repo, Git: dir + "/git", Adapter: "ssh-native"}))))
	if r = wait(r.RequestID); r.Status != "completed" {
		t.Fatal("real remote open", r.Status, r.Error)
	}
	var entry diagnostic.Entry
	for _, v := range store.Snapshot() {
		if v.Kind == "git" && v.Detail != nil && len(v.Detail.Stdout) > 0 {
			entry = v
			break
		}
	}
	if entry.ID == 0 {
		t.Fatal("real SSH did not produce captured Git output")
	}
	r = a.ExecuteUICommand(a.pageCommandRequest("diagnostics.open", `{}`))
	if r = wait(r.RequestID); r.Status != "completed" {
		t.Fatal("actual log snapshot", r.Status, r.Error)
	}
	diagnosticExecute(t, a, "select", `{"target":"`+diagnosticKey(entry)+`"}`)
	diagnosticExecute(t, a, "section", `{"section":"stdout"}`)
	tt := ui.NewTester(a.diagnosticsView, 1100, 800)
	if err := tt.Click("复制当前分区"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != diagnosticPayload(entry.Detail.Stdout) {
		t.Fatal("actual remote output copy mismatch", a.error)
	}
	if err := tt.Click("搜索输出"); err != nil {
		t.Fatal(err)
	}
	saved := a.snapshotLogView()
	roots := len(a.commands.order)
	a.restoreLogView(saved)
	a.resolveDiagnosticDetail()
	tt.Frame()
	if got := a.UIState().Diagnostics.Detail; got.Key != diagnosticKey(entry) || got.Section != "stdout" || !got.Find.Open || len(a.commands.order) != roots || a.diagnostic.bodyFocusSerial != 0 {
		t.Fatal("real output restore replayed or changed identity", got, a.error)
	}
	t.Log("real OpenSSH/native Git captured stdout; actual isolated SDK copy/search; direct snapshot restore without new roots; source Git fingerprint preserved")
}
