package app

import (
	"errors"
	"reflect"
	"testing"
	"xggit/internal/feature/workspace"
)

func TestWorkspaceStartupCopiesEveryRecordWithoutNormalization(t *testing.T) {
	var saved savedSession
	populatedWorkspaceValue(reflect.ValueOf(&saved).Elem())
	saved.Pages[0].liveViewport = true
	saved.WorkPages[0].liveViewport = true
	saved.Trail.Visits[0].liveViewport = true
	saved.Undo[0].Closed.liveViewport = true
	saved.Redo[0].Closed.liveViewport = true
	a := &App{prefs: defaults()}
	a.prefs.OpenSessions = []savedSession{saved}
	a.prefs.ActiveRepo = saved.Path
	a.queueWorkspaceStartup(nil)
	got := a.startup.Sessions()[0]
	if !reflect.DeepEqual(got, saved) {
		t.Fatal("startup changed retained fields")
	}
	got.WorkPages[0].Inputs.Text = "changed"
	got.Pages[0].Reading.Code.Selections[0].Head = 200
	got.Trail.Visits[0].FailedQuery.Query.Tips[0] = "changed"
	got.Undo[0].Closed.Inputs.Text = "changed"
	saved.Redo[0].Closed.Inputs.Text = "changed"
	current := a.startup.Sessions()[0]
	if current.WorkPages[0].Inputs.Text == "changed" || current.Pages[0].Reading.Code.Selections[0].Head == 200 || current.Trail.Visits[0].FailedQuery.Query.Tips[0] == "changed" || current.Undo[0].Closed.Inputs.Text == "changed" || current.Redo[0].Closed.Inputs.Text == "changed" {
		t.Fatal("startup shares a mutable field with its input or output")
	}
	a.steerStartup()
	a.queueWorkspaceStartup([]string{"/explicit"})
	if a.startup.Navigated() || a.startup.Active() != "" || !a.startup.Pending(saved.Path) || len(a.openQueue) != 1 || a.openQueue[0] != "/explicit" {
		t.Fatal("explicit startup replaced pending recovery")
	}
}

func TestWorkspaceUnavailableSnapshotsKeepIdentityAndDraft(t *testing.T) {
	a := &App{prefs: defaults()}
	saved := savedSession{Path: "/unavailable", Pages: []savedPage{{Inputs: &pageInputs{Text: "original"}}}}
	s := a.addUnavailable(saved, errors.New("missing"), true)
	initial := s.unavailable
	saved.Pages[0].Inputs.Text = "late edit"
	captureSessionReading(s).Pages[0].Inputs.Text = "external mutation"
	retried := a.addUnavailable(saved, errors.New("retry"), false)
	if retried != s || !retried.unavailable.SameRecord(initial) || retried.unavailable.Reason() != "retry" || initial.Reason() != "missing" || captureSessionReading(s).Pages[0].Inputs.Text != "original" {
		t.Fatal("failed retry replaced the placeholder or lost its draft")
	}
}

func savedPlaceholder(v savedSession) unavailableSession { return workspace.Unavailable(v) }
