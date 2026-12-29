package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/preferences"
)

func TestHistoryReadAllPreservesRangeAndCancels(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=Tester", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=Tester", "GIT_COMMITTER_EMAIL=test@example.com")
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("git %v: %v %s", args, e, b)
		}
		return string(b)
	}
	git("init", "-q")
	for i := 0; i < 7; i++ {
		git("commit", "--allow-empty", "-qm", "keep")
	}
	r, e := gitread.Open(context.Background(), dir)
	if e != nil {
		t.Fatal(e)
	}
	headBefore, e := os.ReadFile(filepath.Join(dir, ".git", "HEAD"))
	if e != nil {
		t.Fatal(e)
	}
	q := gitread.Query{Tips: []string{strings.TrimSpace(git("rev-parse", "HEAD"))}, Limit: 2}
	first, more, snapshot, e := historyread.Indexed(context.Background(), r, q, false, nil)
	if e != nil || len(first) != 2 || !more {
		t.Fatal(len(first), more, e)
	}
	for _, tc := range []struct{ limit, want int }{{0, 2}, {6, 2}, {7, 7}, {-1, 7}} {
		cs, hasMore, _, err := historyread.Indexed(context.Background(), r, q, false, snapshot, tc.limit)
		if err != nil || len(cs) != tc.want || hasMore != (tc.want < 7) {
			t.Fatalf("auto threshold %d: %d more=%v err=%v", tc.limit, len(cs), hasMore, err)
		}
	}
	q.Skip = 2
	rest, more, nextSnapshot, e := historyread.Indexed(context.Background(), r, q, true, snapshot)
	if nextSnapshot != snapshot {
		t.Fatal("continuation rebuilt traversal")
	}
	if e != nil || len(rest) != 5 || more {
		t.Fatal(len(rest), more, e)
	}
	seen := map[string]bool{}
	for _, co := range append(first, rest...) {
		if seen[co.OID] {
			t.Fatal("duplicate page boundary")
		}
		seen[co.OID] = true
	}
	q.Text = "absent"
	q.Kind = "提交信息"
	empty, more, _, e := historyread.Indexed(context.Background(), r, q, true, nil)
	if e != nil || len(empty) != 0 || more {
		t.Fatal("filter lost", len(empty), more, e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, _, e = historyread.Indexed(ctx, r, q, true, nil); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	after, _ := os.ReadFile(filepath.Join(dir, ".git", "HEAD"))
	if string(after) != string(headBefore) {
		t.Fatal("HEAD changed")
	}
}

func TestHistoryBatchPreferenceMigrationAndDraft(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	if e := os.WriteFile(prefPath(), []byte(`{"FontSize":13}`), 0600); e != nil {
		t.Fatal(e)
	}
	a := &App{}
	a.load()
	if a.prefs.HistoryBatch != 200 || a.prefs.AutoHistoryLimit != 100000 {
		t.Fatal("old profile lost default")
	}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.HistoryBatch = 0 })
	showSettings(a, false)
	if a.prefs.HistoryBatch != 200 {
		t.Fatal("cancel applied draft")
	}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.HistoryBatch = 0 })
	a.applySettings()
	a.save()
	a.load()
	if a.prefs.HistoryBatch != 0 || preferences.HistoryPageSize(a.prefs.HistoryBatch) != 1000 {
		t.Fatal("all preference not retained")
	}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.HistoryBatch = 500 })
	a.applySettings()
	if preferences.HistoryPageSize(a.prefs.HistoryBatch) != 500 || preferences.HistoryBatch(2000) != 1000 || preferences.HistoryBatch(-1) != 200 {
		t.Fatal("batch normalization")
	}
}

func TestAutoHistoryLimitDraftAndPersistence(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := &App{prefs: defaults()}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.AutoHistoryLimit = -1 })
	showSettings(a, false)
	a.save()
	a.load()
	if a.prefs.AutoHistoryLimit != 100000 {
		t.Fatal("cancel leaked threshold")
	}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.AutoHistoryLimit = -1 })
	a.applySettings()
	a.save()
	a.load()
	if a.prefs.AutoHistoryLimit != -1 {
		t.Fatal("unlimited not retained")
	}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.AutoHistoryLimit = 123456 })
	a.applySettings()
	a.save()
	a.load()
	if a.prefs.AutoHistoryLimit != 123456 || history.AutoLoad(123457, 123456) || !history.AutoLoad(123456, 123456) {
		t.Fatal("threshold boundary")
	}
}
