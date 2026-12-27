package browse

import (
	"testing"
	"xggit/internal/feature"
)

func (h *fakeHost) Archived(path string) bool { return h.archived != "" && h.archived == path }
func (h *fakeHost) Discover(d Discovery) (feature.Intent[Host], error) {
	h.discovered = &d
	return nil, nil
}

func TestOpeningFromTypedRequests(t *testing.T) {
	h := &fakeHost{archived: "/old"}
	for _, tc := range []struct{ id, raw, want string }{
		{"repo.open", `{"path":"/old"}`, "请先恢复已归档条目"},
		{"repo.open", `{"path":"/old","projectionToken":"stale"}`, "仓库浏览窗口已变化"},
		{"repo.ssh.open", `{"projectionToken":"stale"}`, "仓库浏览窗口已变化"},
		{"repo.ssh.open", `{"host":"example"}`, "远程仓库须为绝对路径"},
		{"repo.ssh.open", `{"host":"example","path":"/repo","port":"invalid"}`, ""},
	} {
		if _, err := h.commands().Prepare(tc.id, tc.raw); err == nil || tc.want != "" && err.Error() != tc.want || h.discovered != nil {
			t.Error(tc, err)
		}
	}
	for _, path := range []string{"", "/repo"} {
		h.discovered = nil
		if _, err := h.commands().Prepare("repo.open", `{"path":"`+path+`"}`); err != nil || h.discovered == nil || h.discovered.Choice.Command != "repo.open" || h.discovered.Location != path || h.discovered.Server != nil {
			t.Fatal(path, h.discovered, err)
		}
	}
	_, err := h.commands().Prepare("repo.ssh.open", `{"path":"/other","host":"example","user":"other","port":"2222","git":"/git","python":"/python","adapter":"ssh-helper"}`)
	if err != nil {
		t.Fatal(err)
	}
	d := h.discovered
	if d == nil || d.Choice.Command != "repo.ssh.open" || d.Choice.Path != "/other" || d.Location == "" || d.Server == nil || d.Server.Host != "example" || d.Server.User != "other" || d.Server.Port != 2222 || d.Server.Git != "/git" || d.Server.Python != "/python" || d.Server.Adapter != "ssh-helper" {
		t.Error(d)
	}
}

func (h *fakeHost) Repositories() Repositories { return h }
func (h *fakeHost) Opening() bool              { return h.busyOpening }

func TestDiscoveryAvailability(t *testing.T) {
	h := &fakeHost{}
	for _, flags := range []struct{ chooser, export, opening bool }{{}, {true, false, false}, {false, true, false}, {false, false, true}} {
		h.slot.Busy, h.exporting, h.busyOpening = flags.chooser, flags.export, flags.opening
		if (localUnavailable(h, feature.Question{}) != "") != (flags.chooser || flags.export) || (serverUnavailable(h, feature.Question{}) != "") != flags.opening {
			t.Error(flags)
		}
	}
}
