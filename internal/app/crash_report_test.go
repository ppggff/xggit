package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xggit/internal/feature/panels"
)

func TestCrashIsAnnouncedOnceAfterTheHistoryIsRestored(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "crash"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "crash", "run-1.log"), []byte("xggit 1\npanic: x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	earlier := panels.Record{ID: "earlier", Kind: "exported", Message: "file", At: time.Now()}
	for _, language := range []string{"zh-Hans", "en"} {
		a := &App{}
		a.prefs.Language = language
		a.notices = a.notices.Restore([]panels.Record{earlier})
		a.announceCrashReports(crashReports{found: []string{"old.log", "new.log"}})
		saved := a.notices.Save()
		if len(saved) != 2 || saved[0] != earlier || !saved[1].Unread || !saved[1].IsError() || !strings.HasSuffix(saved[1].Message, "new.log") || (language == "en") != strings.HasPrefix(saved[1].Message, "xggit quit unexpectedly") {
			t.Fatal(language, saved)
		}
		if a.error != "" {
			t.Error("an earlier crash became a current failure", a.error)
		}
	}
	settings := filepath.Join(dir, "settings.json")
	first := openCrashReports(settings)
	if first.err != nil || len(first.found) != 1 {
		t.Fatal(first)
	}
	if second := openCrashReports(settings); len(second.found) != 0 {
		t.Error("announced twice", second)
	}
	a := &App{}
	a.announceCrashReports(crashReports{})
	if a.notices.Count() != 0 {
		t.Error("ordinary start reported something")
	}
	a.announceCrashReports(crashReports{err: errors.New("disk full")})
	if a.notices.Count() != 1 || !strings.Contains(a.notices.At(0).Message, "disk full") {
		t.Error("failure to prepare was hidden")
	}
	if r := openCrashReports(""); r.log != nil || r.err != nil {
		t.Error("wrote without a state directory", r)
	}
}
