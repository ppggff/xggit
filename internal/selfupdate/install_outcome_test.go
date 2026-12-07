package selfupdate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestInstallOutcomeSettlesActualReplacementAndLateCancellation(t *testing.T) {
	for _, mode := range []string{"before-replacement", "after-replacement", "after-success", "restore-failed", "journal-failed"} {
		t.Run(mode, func(t *testing.T) {
			m := fixture(t)
			tx := prepare(t, m)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			restoreFailure := errors.New("owned restoration unavailable")
			if mode == "restore-failed" {
				m.copy = func(context.Context, string, string) error { return restoreFailure }
			}
			outcome, err := m.Install(ctx, tx, func(context.Context) error {
				if mode == "after-replacement" || mode == "after-success" || mode == "restore-failed" {
					if e := os.WriteFile(filepath.Join(m.Target, "version"), []byte("1.1.0"), 0600); e != nil {
						return e
					}
				}
				if mode == "journal-failed" {
					p := filepath.Join(m.root, "transaction.json")
					if e := os.Rename(p, p+".retained"); e != nil {
						return e
					}
					if e := os.Mkdir(p, 0700); e != nil {
						return e
					}
				}
				cancel()
				if mode == "after-success" {
					return nil
				}
				return ctx.Err()
			})
			if !outcome.Started || outcome.LastSaved.ID != tx.ID {
				t.Fatal("lost original transaction prefix", outcome, err)
			}
			if mode == "after-success" {
				current, readErr := m.Load()
				if err != nil || readErr != nil || outcome.Phase != "installed" || !outcome.CandidateVerified || !outcome.TerminalSaved || current.Phase != "installed" || version(t, m) != "1.1.0" {
					t.Fatal("late cancellation undid actual success", outcome, err, readErr)
				}
				return
			}
			if !errors.Is(err, context.Canceled) || outcome.CandidateVerified {
				t.Fatal("lost actual canceled installation", outcome, err)
			}
			switch mode {
			case "before-replacement":
				if !outcome.PreviousVerified || outcome.Restored || !outcome.TerminalSaved || outcome.Phase != "failed" || version(t, m) != "1.0.0" {
					t.Fatal(outcome, err)
				}
			case "after-replacement":
				if outcome.PreviousVerified || !outcome.Restored || !outcome.TerminalSaved || outcome.Phase != "failed" || version(t, m) != "1.0.0" {
					t.Fatal("replacement was not actually restored", outcome, err)
				}
			case "restore-failed":
				if !errors.Is(err, restoreFailure) || outcome.Restored || outcome.PreviousVerified || !outcome.TerminalSaved || outcome.Phase != "recovery-failed" || version(t, m) != "1.1.0" {
					t.Fatal("restoration failure hidden by cancellation", outcome, err)
				}
			case "journal-failed":
				if outcome.TerminalSaved || outcome.LastSaved.Phase != "installing" || !outcome.PreviousVerified || outcome.Phase != "failed" || !strings.Contains(err.Error(), "saving failed update transaction") {
					t.Fatal("failed journal was reported saved", outcome, err)
				}
				if _, e := m.Load(); e == nil {
					t.Fatal("fixture no longer obstructs real journal")
				}
				return
			}
			current, readErr := m.Load()
			if readErr != nil || current != outcome.LastSaved || current.Phase != outcome.Phase {
				t.Fatal("outcome disagrees with actual saved journal", outcome, current, readErr)
			}
		})
	}
}

func TestInstallOutcomeReportsVerifiedReplacementAndFailedJournalSeparately(t *testing.T) {
	m := fixture(t)
	tx := prepare(t, m)
	outcome, err := m.Install(context.Background(), tx, func(context.Context) error {
		if e := os.WriteFile(filepath.Join(m.Target, "version"), []byte("1.1.0"), 0600); e != nil {
			return e
		}
		p := filepath.Join(m.root, "transaction.json")
		if e := os.Rename(p, p+".retained"); e != nil {
			return e
		}
		return os.Mkdir(p, 0700)
	})
	if err == nil || !outcome.Started || !outcome.CandidateVerified || !outcome.Restored || outcome.TerminalSaved || outcome.LastSaved.Phase != "installing" || outcome.Phase != "failed" || version(t, m) != "1.0.0" {
		t.Fatal("verified candidate was confused with committed installation", outcome, err)
	}
}

func TestInstallOutcomeRejectsMissingInstallerWithoutJournalMutation(t *testing.T) {
	m := fixture(t)
	tx := prepare(t, m)
	outcome, err := m.Install(context.Background(), tx, nil)
	current, readErr := m.Load()
	if err == nil || readErr != nil || outcome.Started || outcome.TerminalSaved || outcome.Phase != "" || current != tx || version(t, m) != "1.0.0" {
		t.Fatal("missing installer mutated transaction", outcome, err, current, readErr)
	}
}

func TestInstallOutcomeLastSavedMatchesBoundedUTF8Journal(t *testing.T) {
	m := fixture(t)
	tx := prepare(t, m)
	message := strings.Repeat("x", 4095) + "错误" + strings.Repeat("y", 1000)
	outcome, err := m.Install(context.Background(), tx, func(context.Context) error { return errors.New(message) })
	current, readErr := m.Load()
	if err == nil || readErr != nil || !outcome.TerminalSaved || outcome.LastSaved != current || !utf8.ValidString(current.Error) || len(current.Error) > 4096 || len(current.Error) >= len(message) {
		t.Fatal("saved receipt differs from journal", len(outcome.LastSaved.Error), len(current.Error), err, readErr)
	}
	if !strings.Contains(err.Error(), message) {
		t.Fatal("business error was truncated with durable metadata")
	}
}

func TestInstallOutcomeRejectsChangedPreparedVersionBeforeInstaller(t *testing.T) {
	m := fixture(t)
	original := prepare(t, m)
	changed := original
	changed.Version = "2.0.0"
	called := false
	outcome, err := m.Install(context.Background(), changed, func(context.Context) error { called = true; return nil })
	current, readErr := m.Load()
	if err == nil || readErr != nil || called || outcome.Started || outcome.LastSaved.ID != "" || current != original || version(t, m) != "1.0.0" {
		t.Fatal("changed prepared version was executed", outcome, err, current, readErr)
	}
}

func TestInstallOutcomeSmallInvalidUTF8ErrorMatchesSavedJournal(t *testing.T) {
	m := fixture(t)
	tx := prepare(t, m)
	outcome, err := m.Install(context.Background(), tx, func(context.Context) error { return errors.New("invalid \xff error") })
	current, readErr := m.Load()
	if err == nil || readErr != nil || !outcome.TerminalSaved || outcome.LastSaved != current || !utf8.ValidString(current.Error) {
		t.Fatal("JSON-normalized error differs from receipt", outcome, current, err, readErr)
	}
}
