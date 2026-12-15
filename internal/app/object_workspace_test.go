package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"xggit/internal/automation"
)

func TestObjectWorkingDiffEndpoints(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	put := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(p.repo.Path, name), []byte(value+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const mixed = "a #1.txt"
	put(mixed, "base")
	put("undo", "base")
	put("delete", "old")
	creationGit(t, p.repo.Path, "add", mixed, "undo", "delete")
	creationGit(t, p.repo.Path, "commit", "-m", "working comparison")
	put(mixed, "index")
	put("undo", "transient")
	creationGit(t, p.repo.Path, "add", mixed, "undo")
	put(mixed, "tree")
	put("undo", "base")
	if err := os.Remove(filepath.Join(p.repo.Path, "delete")); err != nil {
		t.Fatal(err)
	}
	for i := range 10 {
		put(fmt.Sprint("unknown", i), "extra")
	}

	a.prefs.AutomationEnabled = true
	a.prefs.AutomationContentRead = true
	instance, _ := a.cliInstance()
	req := automation.Request{Local: true, Method: "cli.object", Instance: instance, Run: a.commandRun(), Protocol: automation.CLIProtocol}
	a.uiPost = func(f func()) { f() }
	before := a.cliViewToken(a.current(), p)
	query := func(action, uri, cursor string, limit int) automation.Response {
		req.Arguments, _ = json.Marshal(automation.ObjectRequest{Action: action, URI: uri, Cursor: cursor, Limit: limit})
		return a.queryAutomation(t.Context(), req)
	}
	const net = "xggit://git/diff?old=HEAD&new=WORKTREE"
	for _, tc := range []struct{ uri, scope, paths, old, new string }{
		{net, "all", "a #1.txt,delete", "base", "tree"},
		{"xggit://git/diff?old=HEAD&new=INDEX", "staged", "a #1.txt,undo", "base", "index"},
		{"xggit://git/diff?old=INDEX&new=WORKTREE", "unstaged", "a #1.txt,delete,undo", "index", "tree"},
	} {
		data := contextData(t, query("inspect", tc.uri, "", 0))
		if data["scope"] != tc.scope || data["includesUntracked"] != false || slices.Contains(data["actions"].([]any), any("open")) {
			t.Fatal(data)
		}
		var paths []string
		for _, item := range data["items"].([]any) {
			row := item.(map[string]any)
			path := row["path"].(string)
			paths = append(paths, path)
			file := contextData(t, query("read", row["address"].(string), "", 0))
			patch := file["source"].(map[string]any)["patch"].(string)
			if path == mixed && !strings.Contains(patch, "-"+tc.old+"\n+"+tc.new+"\n") || path == "delete" && !strings.Contains(patch, "-old\n") {
				t.Fatal(tc.scope, path, patch)
			}
		}
		if strings.Join(paths, ",") != tc.paths {
			t.Fatal(tc.scope, paths)
		}
	}
	const workspace = "xggit://git/workspace/untracked"
	first := contextData(t, query("read", workspace, "", 0))
	second := contextData(t, query("read", workspace, first["nextCursor"].(string), 0))
	if first["total"] != float64(10) || first["returned"] != float64(8) || second["returned"] != float64(2) || second["complete"] != true {
		t.Fatal(first, second)
	}
	first = contextData(t, query("read", net, "", 1))
	patchURI := first["items"].([]any)[0].(map[string]any)["address"].(string)
	patch := contextData(t, query("read", patchURI, "", 1))
	put(mixed, "changed again")
	if got := query("read", patchURI, patch["nextCursor"].(string), 1); got.Error == nil || got.Error.Code != "cursor_expired" {
		t.Fatal(got.Error)
	}
	put(mixed, "base")
	if got := query("read", net, first["nextCursor"].(string), 1); got.Error == nil || got.Error.Code != "cursor_expired" {
		t.Fatal(got.Error)
	}
	if a.cliViewToken(a.current(), p) != before {
		t.Fatal("working reads changed the view")
	}
}
