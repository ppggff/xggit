package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type recoveryStore struct {
	pending                        bool
	settings, recovered, written   string
	recoveryErr, saveErr, clearErr error
	calls                          string
}

func (s *recoveryStore) HasPairedSnapshot() bool { s.calls += "H"; return s.pending }
func (s *recoveryStore) RecoverPairedSnapshot(data, settings []byte) ([]byte, bool, error) {
	s.calls += "R"
	s.settings = string(settings)
	if s.recovered != "" {
		data = []byte(s.recovered)
	}
	return data, s.pending, s.recoveryErr
}
func (s *recoveryStore) Save(data []byte) error {
	s.calls += "S"
	s.written = string(data)
	return s.saveErr
}
func (s *recoveryStore) ClearPairedSnapshot() error { s.calls += "C"; return s.clearErr }
func TestRecoverWorkspaceOnlyConfirmsValidPairedState(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "prefs")
	tr := func(s string) string { return "translated " + s }
	if Directory(path) != filepath.Join(root, "workspace") {
		t.Fatal(Directory(path))
	}
	empty := &recoveryStore{}
	got, err := Recover(empty, path, nil, nil, tr)
	if err != nil || got.Present || empty.calls != "HR" {
		t.Fatal(got, err, empty.calls)
	}
	if err := os.WriteFile(path, []byte("settings"), 0600); err != nil {
		t.Fatal(err)
	}
	fail := errors.New("bad")
	for _, v := range []struct {
		version                      int
		decodeErr, saveErr, clearErr error
		calls, warning               string
	}{
		{0, fail, nil, nil, "HRD", ""},
		{3, nil, nil, nil, "HRD", ""},
		{1, nil, fail, nil, "HRDS", "配对快照已恢复，保存仍失败：bad"},
		{1, nil, nil, fail, "HRDSC", "配对快照清理失败：bad"},
		{Version, nil, nil, nil, "HRDSC", ""},
	} {
		st := &recoveryStore{pending: true, recovered: "restored", saveErr: v.saveErr, clearErr: v.clearErr}
		var source []byte
		r, err := Recover(st, path, []byte("old"), func(raw []byte) (int, error) { source = raw; st.calls += "D"; return v.version, v.decodeErr }, tr)
		if string(source) != "restored" || st.settings != "settings" || st.calls != v.calls || r.Warning != v.warning {
			t.Fatal(v, r, err, *st)
		}
		if v.calls == "HRD" {
			if err == nil || !strings.HasPrefix(err.Error(), "translated ") || r.Present {
				t.Fatal(v, err, r)
			}
			continue
		}
		if err != nil || !r.Present || st.written != "restored" {
			t.Fatal(v, r, err, *st)
		}
		source[0] = '!'
		if v.version == 1 {
			if string(r.Legacy) != "restored" || r.ValidatedSize != 0 {
				t.Fatal(r)
			}
		} else if len(r.Legacy) != 0 || r.ValidatedSize != len(source) {
			t.Fatal(r)
		}
	}
	for _, v := range []struct{ path, calls string }{{root, ""}, {filepath.Join(root, "absent", "prefs"), "H"}, {path, "HR"}} {
		st := &recoveryStore{pending: true, recoveryErr: fail}
		r, err := Recover(st, v.path, nil, nil, tr)
		if err == nil || r.Present || st.calls != v.calls {
			t.Fatal(v, err, r, st.calls)
		}
	}
}
func TestSaveAndNotificationPolicy(t *testing.T) {
	e := errors.New("write")
	for _, s := range []*recoveryStore{{saveErr: e}, {clearErr: e}, {}} {
		saved, err := SaveNow(s, []byte("data"))
		want, calls := s.saveErr, "S"
		if want == nil {
			want, calls = s.clearErr, "SC"
		}
		if saved != (s.saveErr == nil) || err != want || s.written != "data" || s.calls != calls {
			t.Fatal(*s, saved, err)
		}
	}
	if !LatestResult(nil, nil) || !LatestResult(e, errors.New("write")) || LatestResult(nil, e) || LatestResult(e, nil) || LatestResult(e, errors.New("other")) {
		t.Fatal("stale result")
	}
	tr := func(s string) string { return "*" + s }
	msg, changed := SaveMessage(e, "", tr)
	if !changed || msg != "*保存会话失败：write" {
		t.Fatal(msg)
	}
	if _, changed := SaveMessage(e, msg, tr); changed {
		t.Fatal("duplicate")
	}
	if msg, changed := SaveMessage(nil, msg, tr); !changed || msg != "" {
		t.Fatal(msg)
	}
	if MaySave(true, true) == nil || MaySave(false, false) == nil || MaySave(false, true) != nil {
		t.Fatal("store availability")
	}
	for n := range 16 {
		d := CheckpointDelay(n&1 != 0, n&2 != 0, n&4 != 0, n&8 != 0)
		if n == 5 && d != time.Second || n != 5 && d != 0 {
			t.Fatal(n, d)
		}
	}
}

func TestOwnsSessionsRequiresUnblockedDurability(t *testing.T) {
	if OwnsSessions(true, true, nil) || !OwnsSessions(false, true, nil) || !OwnsSessions(false, false, func() bool { return true }) || OwnsSessions(false, false, func() bool { return false }) {
		t.Fatal("lost or duplicated session mirror")
	}
}
