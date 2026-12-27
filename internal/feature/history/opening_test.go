package history

import (
	"strings"
	"testing"
	"xggit/internal/cmdexec"
)

func TestHistoryProjectionRequiresTheOriginalRevision(t *testing.T) {
	id := strings.Repeat("1", 40)
	missing := strings.Repeat("2", 40)
	exists := func(k string) bool { return k == id }
	entries := []struct {
		request            Plan
		restoring, history bool
		ok                 bool
		mode               string
	}{
		{Plan{Command: "future.unhandled"}, false, true, false, ""},
		{Plan{Command: "history.related.open", Target: id}, true, true, false, ""},
		{Plan{Command: "history.related.open", Target: id}, false, true, true, ""},
		{Plan{Command: "history.related.open", Target: "HEAD"}, false, true, false, ""},
		{Plan{Command: "identity.search", Target: id}, false, false, true, "new"},
		{Plan{Command: "identity.search", Target: id, Query: cmdexec.Text("user")}, false, true, false, ""},
		{Plan{Command: "identity.search", Target: missing}, false, true, false, ""},
		{Plan{Command: "identity.search", Target: "HEAD"}, false, true, false, ""},
		{Plan{Command: "identity.search"}, false, true, false, ""},
		{Plan{Command: "identity.search", Query: cmdexec.Text(" ")}, false, true, false, ""},
		{Plan{Command: "identity.search", Query: cmdexec.Text("text"), Mode: "current"}, false, false, false, ""},
		{Plan{Command: "identity.search", Query: cmdexec.Text("text"), Mode: "current"}, false, true, true, "current"},
	}
	for _, tc := range entries {
		plan, err := tc.request.Opening(tc.restoring, tc.history, func(k string) bool { return k == "HEAD" || exists(k) })
		if (err == nil) != tc.ok || plan.Mode != tc.mode || tc.ok && (plan.Command != tc.request.Command || plan.Target != tc.request.Target) {
			t.Error(tc, plan, err)
		}
	}
}
