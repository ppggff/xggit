package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"xggit/internal/automation"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
)

func readListObject(t *testing.T, a *App) func(string, string, int) automation.Response {
	t.Helper()
	a.prefs.AutomationEnabled = true
	a.prefs.AutomationContentRead = true
	id, err := a.cliInstance()
	if err != nil {
		t.Fatal(err)
	}
	a.uiPost = func(fn func()) { fn() }
	return func(uri, cursor string, limit int) automation.Response {
		args, _ := json.Marshal(automation.ObjectRequest{Action: "read", URI: uri, Cursor: cursor, Limit: limit})
		return a.queryAutomation(t.Context(), automation.Request{Local: true, Method: "cli.object", Instance: id, Run: a.commandRun(), Protocol: automation.CLIProtocol, Arguments: args})
	}
}

func TestObjectFileListPages(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	read := readListObject(t, a)
	const uri = "xggit://ui/current/files"
	p.files = p.files.Emptied()
	for i := range 235 {
		p.files = p.files.WithFiles(append(p.files.Files(), gitread.File{Path: fmt.Sprintf("bulk/%03d.txt", i), Status: "A"}), p.Mode() == 1)
	}
	p.files = p.files.Arranged(p.Mode() == 1, true)
	p.installPageState(p.WithPath("bulk/232.txt"))
	before := a.cliViewToken(a.current(), p)
	check := func(target string, size int) {
		t.Helper()
		var want, got, selected []string
		for f := range p.files.InOrder() {
			want = append(want, f.Path)
		}
		cursor := ""
		for {
			page := contextData(t, read(target, cursor, size))
			rows := page["items"].([]any)
			if page["total"] != float64(len(want)) || page["returned"] != float64(len(rows)) || page["complete"] != (len(got)+len(rows) == len(want)) {
				t.Fatalf("page metadata total=%v returned=%v complete=%v", page["total"], page["returned"], page["complete"])
			}
			for _, raw := range rows {
				row := raw.(map[string]any)
				name := row["path"].(string)
				got = append(got, name)
				if row["selected"] == true {
					selected = append(selected, name)
				}
			}
			cursor, _ = page["nextCursor"].(string)
			if cursor == "" {
				break
			}
			if len(rows) == 0 || len(got) >= len(want) {
				t.Fatal("bad cursor")
			}
		}
		var wantSelection []string
		if slices.Contains(want, p.CurrentPath()) {
			wantSelection = []string{p.CurrentPath()}
		}
		if !slices.Equal(got, want) || !slices.Equal(selected, wantSelection) {
			t.Fatalf("wanted %d got %d selected %v", len(want), len(got), selected)
		}
	}
	check(uri, 200)
	check("xggit://ui/tabs/"+p.ID()+"/files/items", 50)
	if a.cliViewToken(a.current(), p) != before {
		t.Fatal("paging changed the view")
	}
	first := contextData(t, read(uri, "", 0))
	if first["returned"] != float64(50) {
		t.Fatal(first["returned"])
	}
	cursor := first["nextCursor"].(string)
	expired := func(uri, c string) {
		t.Helper()
		if v := read(uri, c, 200); v.Error == nil || v.Error.Code != "cursor_expired" {
			t.Fatalf("wanted cursor_expired, got %v", v.Error)
		}
	}
	expired(uri, cursor+"junk")
	previousRun := a.commands.run
	a.commands.run = "another-run"
	expired(uri, cursor)
	a.commands.run = previousRun
	previousComparison := p.Comparison()
	{
		updatedComparison := p.Comparison()
		updatedComparison.Old = p.Comparison().New
		p.installPageState(p.WithComparison(updatedComparison))
	}
	expired(uri, cursor)
	p.installPageState(p.WithComparison(previousComparison))
	expired("xggit://ui/tabs/"+p.ID()+"/files", cursor)
	p.installPageState(p.WithPath("bulk/001.txt"))
	expired(uri, cursor)
	p.installPageState(p.WithPath("bulk/232.txt"))
	p.files = p.files.WithOptions(filelist.OrderChange(filelist.Order{Sort: "name-desc", FoldersFirst: true}).Apply(p.files.Options()))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	expired(uri, cursor)
	check(uri, 200)
	cursor = contextData(t, read(uri, "", 200))["nextCursor"].(string)
	p.files = p.files.WithOptions(filelist.LayoutChange(true, false).Apply(p.files.Options()))
	p.files = p.files.WithOptions(p.files.Options().WithFilter("bulk/2"))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	expired(uri, cursor)
	check(uri, 10)
	cursor = contextData(t, read(uri, "", 10))["nextCursor"].(string)
	p.files.Files()[200].Path = "bulk/299.txt"
	p.files = p.files.Arranged(p.Mode() == 1, true)
	expired(uri, cursor)
	p.files = p.files.WithOptions(p.files.Options().WithFilter("no matches"))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	check(uri, 10)
}

func TestObjectTagListAddresses(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	read := readListObject(t, a)
	tag := func(args ...string) {
		creationGit(t, p.repo.Path, append([]string{"-c", "tag.gpgSign=false", "-c", "advice.nestedTag=false", "tag"}, args...)...)
	}
	tag("light", "HEAD")
	tag("-a", "release", "-m", "release notes", "HEAD")
	tag("blob", "HEAD:other.txt")
	tag("-a", "long#tag", "-m", strings.Repeat("界", 11000), "HEAD:other.txt")
	tag("-a", "tree/sub", "-m", "directory snapshot", "HEAD:deep")
	tag("-a", "nested", "-m", "nested annotation", "refs/tags/blob")
	tag("-a", "alias", "-m", "also a commit", "refs/tags/release")
	want := map[string]string{"release": "commit", "light": "commit", "alias": "commit", "blob": "blob", "long#tag": "blob", "nested": "blob", "tree/sub": "tree"}
	before := a.cliViewToken(a.current(), p)
	var pinned string
	for _, resource := range []string{"tags", "refs"} {
		seen := 0
		for _, raw := range contextData(t, read("xggit://git/"+resource, "", 0))["items"].([]any) {
			row := raw.(map[string]any)
			if row["kind"] != "tag" {
				continue
			}
			name := strings.TrimPrefix(row["name"].(string), "refs/tags/")
			typ := want[name]
			if typ == "" {
				continue
			}
			seen++
			uri := row["address"].(string)
			if row["targetType"] != typ || row["objectOID"] == nil {
				t.Fatalf("%s: %v", name, row)
			}
			v := contextData(t, read(uri, "", 0))
			if v["oid"] != row["oid"] {
				t.Fatalf("wrong target %s %v", name, v)
			}
			if typ == "commit" {
				if !strings.Contains(uri, "/git/commit/") || v["kind"] != "commit" {
					t.Fatal(row, v)
				}
			} else {
				if !strings.Contains(uri, "/git/tag/") || v["kind"] != "tag" || v["targetType"] != typ || v["name"] != row["name"] || v["objectOID"] != row["objectOID"] || v["annotated"] != (name != "blob") {
					t.Fatal(row, v)
				}
				if name == "long#tag" && (v["truncated"] != true || v["message"] != strings.Repeat("界", automation.CLISourceBytes/3)) {
					t.Fatal("long tag annotation corrupted")
				}
				if name == "nested" && !strings.Contains(v["message"].(string), "nested annotation") {
					t.Fatal(v)
				}
				if name == "blob" {
					pinned = uri
				}
			}
		}
		if seen != len(want) {
			t.Fatal(seen)
		}
	}
	tag("-f", "blob", "HEAD")
	if v := read(pinned, "", 0); v.Error == nil || v.Error.Code != "source_changed" {
		t.Fatal("tag was silently retargeted", v.Error)
	}
	if a.cliViewToken(a.current(), p) != before {
		t.Fatal("tag reads navigated")
	}
}
