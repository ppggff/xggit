package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/cmdkernel"

	"xggit/internal/diagnostic"
	"xggit/internal/feature"
	"xggit/internal/feature/export"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestDiagnosticClipboardUsesActualContentAndReleasesPayload(t *testing.T) {
	a := diagnosticCommandFixture(t)
	diagnosticExecute(t, a, "select", `{"target":"`+diagnostic.Default.Run()+"/2"+`"}`)
	tt := ui.NewTester(func(c *ui.Context) { a.bindClipboard(c) }, 500, 300)
	diagnosticExecute(t, a, "section", `{"section":"stderr"}`)
	want := logBinary([]byte{'e', 0, 255})
	for scope, expected := range map[string]string{"section": want, "filtered": ""} {
		public := diagnosticExecute(t, a, "copy", `{"scope":"`+scope+`","projectionToken":"`+a.logs.Token(a.commandRun())+`"}`)
		facts, copied := presentationFacts(public, "clipboard.written"), tt.Clipboard()
		if expected != "" && copied != expected || expected == "" && !strings.Contains(copied, "timeout") {
			t.Fatal("copy lost the actual content", scope)
		}
		if len(facts) != 1 || feature.ClipboardFact.In(facts[0].After).Bytes != len(copied) || feature.ClipboardFact.In(facts[0].After).Key != cmdkernel.Key(copied) || clipboardOf(a.commands.Execution(public.RequestID)).text != "" {
			t.Fatal("public copy lacked actual content fact or retained payload")
		}
	}
	before := tt.Clipboard()
	if r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.copy", `{"scope":"record","projectionToken":"stale"}`)); r.Status != "rejected" || tt.Clipboard() != before {
		t.Fatal("stale copy wrote clipboard")
	}
}

func TestDiagnosticTransferMissingFormalContentCannotStartAJob(t *testing.T) {
	a := diagnosticCommandFixture(t)
	fileSelectionQueue(a)
	if v, err := export.Save(availabilityContext{App: a}.exportHost(), feature.Export{}); err == nil || v != nil || a.exports.Slot().Busy {
		t.Fatal("an export without content was accepted")
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.export", `{"scope":"filtered","projectionToken":"stale"}`)); r.Status != "rejected" || a.exports.Slot().Busy {
		t.Fatal("stale export started dialog")
	}
}

func TestDiagnosticExportLateCommitOwnsDestinationAndFrozenSection(t *testing.T) {
	for _, mode := range []string{"cancel", "close-console"} {
		t.Run(mode, func(t *testing.T) {
			a := diagnosticCommandFixture(t)
			diagnosticExecute(t, a, "select", `{"target":"`+diagnostic.Default.Run()+"/2"+`"}`)
			diagnosticExecute(t, a, "section", `{"section":"stderr"}`)
			q := fileSelectionQueue(a)
			path := filepath.Join(t.TempDir(), "frozen.bin")
			a.exportSave = func(mygo.SaveDialogOptions) (string, error) { return path, nil }
			r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.export", `{"scope":"section"}`))
			if r.Status != "accepted" {
				t.Fatal(r.Status, r.Error)
			}
			late := awaitDiagnosticOwner(t, q)
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("worker installed before original owner commit", err)
			}
			if mode == "cancel" {
				diagnosticExecute(t, a, "cancel", `{"target":"export"}`)
			} else {
				diagnosticExecute(t, a, "close", `{}`)
			}
			late()
			done, _ := a.UICommandResult(r.RequestID)
			if mode == "cancel" {
				if done.Status != "canceled" || len(presentationFacts(done, "file.exported")) != 0 {
					t.Fatal("canceled export reported success", done.Status)
				}
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("canceled export installed destination", err)
				}
			} else {
				data, err := os.ReadFile(path)
				want := []byte{'e', 0, 255}
				facts := presentationFacts(done, "file.exported")
				if err != nil || !bytes.Equal(data, want) || done.Status != "completed" || len(facts) != 1 || feature.ExportFact.In(facts[0].After).Destination != path || feature.ExportFact.In(facts[0].After).Bytes != int64(len(want)) || feature.ExportFact.In(facts[0].After).Key != fmt.Sprintf("%x", sha256.Sum256(want)) {
					t.Fatal("closed source lost captured export or actual physical fact", done.Status, err)
				}
			}
			if leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".xggit-export-*")); len(leftovers) > 0 {
				t.Fatal("prepared file leaked", leftovers)
			}
		})
	}
}

func TestDiagnosticBundleSaveDelayCannotRetargetStoreOrIncludeLaterCommands(t *testing.T) {
	prior := diagnostic.Default
	store, other := diagnostic.New(), diagnostic.New()
	diagnostic.Default = store
	t.Cleanup(func() {
		store.Close(context.Background())
		other.Close(context.Background())
		diagnostic.Default = prior
	})
	store.StartDisk(t.TempDir())
	_, finish := store.Begin(context.Background(), "", "git", "log")
	finish("ok", 0)
	a := diagnosticCommandFixture(t)
	q := fileSelectionQueue(a)
	path := filepath.Join(t.TempDir(), "bundle.txt")
	entered, release := make(chan struct{}), make(chan struct{})
	a.exportSave = func(mygo.SaveDialogOptions) (string, error) { close(entered); <-release; return path, nil }
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.export", `{"scope":"bundle"}`))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	<-entered
	diagnostic.Default = other
	_, late := store.Begin(context.Background(), "", "git", "status")
	late("ok", 0)
	close(release)
	awaitDiagnosticOwner(t, q)()
	done, _ := a.UICommandResult(r.RequestID)
	data, err := os.ReadFile(path)
	if err != nil || done.Status != "completed" || !bytes.Contains(data, []byte(store.Run())) || bytes.Contains(data, []byte(other.Run())) || strings.Contains(string(data), "status") || feature.ExportFact.In(*done.Target).CutID != 1 || feature.ExportFact.In(*done.Target).StoreRun != store.Run() || len(presentationFacts(done, "file.exported")) != 1 {
		t.Fatal("bundle borrowed Default/future commands or omitted physical fact", done.Status, done.Error, err)
	}
}
