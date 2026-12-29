package app

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/feature/catalog"
)

func TestWorkspaceDirectDecodeRejectsTrailingBytesBeforeInstallation(t *testing.T) {
	for _, bad := range []string{`{"Version":2} null`, `{"Version":2} trailing`, `{"Version":2,"Sessions":[{}`, `{"Version":2,"ActiveRepo":false}`, `{"Version":1.5}`} {
		v := workspaceState{Version: 1, ActiveRepo: "unchanged"}
		if err := v.UnmarshalJSON([]byte(bad)); err == nil || v.Version != 1 || v.ActiveRepo != "unchanged" || v.Sessions != nil {
			t.Fatalf("installed invalid checkpoint %q", bad)
		}
	}
	var v workspaceState
	if err := v.UnmarshalJSON([]byte(" \n" + `{"Version":2,"ActiveRepo":"有效","Future":{}}` + "\t ")); err != nil || v.ActiveRepo != "有效" || v.Version != 2 {
		t.Fatal("valid checkpoint rejected", err)
	}
}

func TestLargeWorkspaceCatalogSnapshotsKeepDraftAndWireBytes(t *testing.T) {
	a, p, ref, _ := catalogActivationFixture(t)
	draft := strings.Repeat("unsubmitted <&> 草稿\n", 4500)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText(draft))
	r := waitReadLifecycle(t, a, fileSelectionQueue(a), a.ExecuteUICommand(a.pageExportRequest("repo.source.configure", sourceExample{Repository: ref.SourceID, Git: "/usr/bin/git"})))
	if r.Status != "completed" || a.current().current() != p || p.timeline.Draft().Text() != draft {
		t.Fatal("source reload lost the draft", r.Status, r.Error)
	}
	data, err := os.ReadFile(filepath.Join(workspacePath(), "session.json"))
	var persisted workspaceState
	if err != nil || len(data) <= 64<<10 || json.Unmarshal(data, &persisted) != nil || len(persisted.Sessions) != 1 || persisted.Sessions[0].Pages[0].Inputs.Text != draft {
		t.Fatal("missing reconfigured reading", err)
	}
	s := a.current()
	plan, err := a.prepareCatalogClosingSnapshot([]*session{s})
	if err != nil {
		t.Fatal(err)
	}
	expected, err := json.Marshal(plan.state)
	saved := plan.state.SourceReadings[catalog.SessionKey(ref)]
	if err != nil || !bytes.Equal(expected, plan.data) || len(saved.Pages) != 1 || saved.Pages[0].Inputs.Text != draft || a.current() != s {
		t.Fatal("closing snapshot changed its source or wire representation", err)
	}
}

func TestLargePairedSnapshotKeepsIndependentRecoveryBytes(t *testing.T) {
	a, _, p, _ := catalogClosureFixture(t)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText(strings.Repeat("draft<&>\n", 9500)))
	next := a.prefs
	next.HistoryBatch += 10
	pair, err := a.preparePairedPreferenceSnapshot(next)
	if err != nil || len(pair.before) <= 64<<10 {
		t.Fatal("prepare", err)
	}
	pair.after.Sessions[0].SidePosition.Offset = math.Inf(1)
	if err := a.writePairedPreferenceSnapshot(pair); err == nil || pair.store.HasPairedSnapshot() {
		t.Fatal("invalid candidate reached storage")
	}
	pair.after.Sessions[0].SidePosition.Offset = 3.25
	expected, err := json.Marshal(pair.after)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.writePairedPreferenceSnapshot(pair); err != nil {
		t.Fatal(err)
	}
	pair.after.Sessions[0].Pages[0].Inputs.Text = "edited"
	settings, err := os.ReadFile(prefPath())
	if err != nil {
		t.Fatal(err)
	}
	data, pending, err := pair.store.RecoverPairedSnapshot(pair.before, settings)
	if err != nil || !pending || !bytes.Equal(expected, data) || bytes.Equal(pair.before, data) {
		t.Fatal("paired recovery lost original candidate", pending, err)
	}
}
