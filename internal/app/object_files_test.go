package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
	"xggit/internal/automation"
)

func TestObjectFileBatchAndByteReads(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	put := func(name, text string) {
		if err := os.WriteFile(filepath.Join(p.repo.Path, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	long := strings.Repeat("界🙂", 16000) + "seal"
	put("big #1", long)
	put("raw", "A\x00B\x01C\x02D\x03tail")
	put(".gitignore", "private\n")
	put("private", "untracked and ignored")
	creationGit(t, p.repo.Path, "add", "big #1", "raw", ".gitignore")
	creationGit(t, p.repo.Path, "commit", "-m", "files")
	a.prefs.AutomationEnabled = true
	a.prefs.AutomationContentRead = true
	instance, _ := a.cliInstance()
	req := automation.Request{Local: true, Method: "cli.object", Instance: instance, Run: a.commandRun(), Protocol: automation.CLIProtocol}
	a.uiPost = func(f func()) { f() }
	before := a.cliViewToken(a.current(), p)
	query := func(r automation.ObjectRequest) automation.Response {
		req.Arguments, _ = json.Marshal(r)
		return a.queryAutomation(t.Context(), req)
	}
	patch := contextData(t, query(automation.ObjectRequest{Action: "read", URI: "xggit://git/diff/raw?old=HEAD%5E&new=HEAD"}))
	for _, action := range patch["actions"].([]any) {
		if action == "open" {
			t.Fatal("binary patch advertised a text reader")
		}
	}
	b := &automation.ByteRange{Offset: 0, Length: 8, Format: "hex"}
	raw := contextData(t, query(automation.ObjectRequest{Action: "read", URI: "xggit://git/blob/raw", Bytes: b}))
	s := raw["source"].(map[string]any)
	if s["data"] != "4100420143024403" || s["size"] != float64(12) || s["nextOffset"] != float64(8) || s["eof"] != false {
		t.Fatal(s)
	}
	for _, addr := range []string{"xggit://git/blob/private?version=worktree", "xggit://git/blob/.git/config"} {
		if got := query(automation.ObjectRequest{Action: "read", URI: addr, Bytes: b}); got.Error == nil {
			t.Fatal("leaked file", addr)
		}
	}
	batch := contextData(t, query(automation.ObjectRequest{Action: "read", URI: "xggit://git/blobs?rev=HEAD", Paths: []string{"big #1", "raw", "missing"}}))
	items := batch["items"].([]any)
	if len(items) != 3 || batch["complete"] != false || items[1].(map[string]any)["status"] != "binary_or_non_utf8" || items[2].(map[string]any)["status"] != "path_unavailable" {
		t.Fatal("wrong partial result")
	}
	row := items[0].(map[string]any)
	addr := row["address"].(string)
	if strings.Contains(addr, "HEAD") {
		t.Fatal("moving address", addr)
	}
	var text strings.Builder
	for pages := 0; pages < 10; pages++ {
		src := row["source"].(map[string]any)
		line := src["lines"].([]any)[0].(map[string]any)
		piece := line["text"].(string)
		if line["number"] != float64(1) || !utf8.ValidString(piece) {
			t.Fatal("invalid line")
		}
		text.WriteString(piece)
		if row["complete"] == true {
			break
		}
		if src["partialLine"] != true || row["returned"] != float64(0) {
			t.Fatal("counted incomplete line")
		}
		row = contextData(t, query(automation.ObjectRequest{Action: "read", URI: addr, Cursor: row["nextCursor"].(string)}))
	}
	if text.String() != long {
		t.Fatal("lost bytes", text.Len())
	}
	read := automation.ObjectRequest{Action: "read", URI: "xggit://git/blob/big%20%231?version=worktree"}
	read.Cursor = contextData(t, query(read))["nextCursor"].(string)
	put("big #1", "new"+long)
	if got := query(read); got.Error == nil || got.Error.Code != "cursor_expired" {
		t.Fatal(got.Error)
	}
	if a.cliViewToken(a.current(), p) != before {
		t.Fatal("file reads changed view")
	}
}
