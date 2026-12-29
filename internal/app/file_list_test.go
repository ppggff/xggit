package app

import (
	"slices"
	"testing"
	"xggit/internal/feature/cli"

	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/files"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func (f queryFixture) selectedFileRow(t *testing.T) map[string]any {
	t.Helper()
	out := f.object(t, automation.ObjectRequest{Action: "read", URI: queryFilesURI + "/selection"})
	items := out["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["selected"] != true {
		t.Fatal("expected exactly one selected file", items)
	}
	return items[0].(map[string]any)
}

func TestFileListPendingSelectionAndCursor(t *testing.T) {
	for _, end := range []string{"cancel", "replace"} {
		t.Run(end, func(t *testing.T) {
			f := newQueryFixture(t)
			a, p := f.app, f.page
			const installed, pending = "README.md", "other.txt"
			first := automation.ObjectRequest{Action: "read", URI: queryFilesURI, Limit: 1, Include: []string{"files"}}
			start := f.object(t, first)
			original := p.displayedReading()
			request := a.ExecuteUICommand(a.pageExportRequest("file.select", fileSelectionInput{Path: pending}))
			if request.Status != "accepted" {
				t.Fatal(request.Status, request.Error)
			}
			deliver := receiveProfileCallback(t, f.queue)
			oldPage := first
			oldPage.Cursor = start["nextCursor"].(string)
			f.call(t, "cli.object", oldPage, 0, "cursor_expired")
			during := f.object(t, first)
			if during["items"].([]any)[0].(map[string]any)["selected"] != false || f.selectedFileRow(t)["path"] != pending ||
				during["files"].(map[string]any)["path"] != pending || a.objectCurrent()["path"] != pending ||
				capturePage(p).CurrentPath != installed || p.displayedReading() != original {
				t.Fatal("pending highlight leaked into the checkpoint or did not reach the list")
			}
			switch end {
			case "cancel":
				readRun(t, a, f.wait, "task.cancel", a.cancelArguments(p.jobRefs(a.current())[pageFileSlot]))
			case "replace":
				// Previous is relative to the new highlight, not the old body.
				f.open(t, queryFilesURI+"/prev", during["viewToken"].(string), "file.select")
			}
			deliver()
			if result := mustUICommandResult(t, a, request.RequestID); result.Status != "canceled" || len(result.Receipts) != 0 {
				t.Fatal("stale selection published", result.Status)
			}
			oldPage.Cursor = during["nextCursor"].(string)
			f.call(t, "cli.object", oldPage, 0, "cursor_expired")
			if f.selectedFileRow(t)["path"] != installed || p.displayedReading() != original || p.CurrentPath() != installed {
				t.Fatal("late delivery replaced the installed file")
			}
		})
	}
}

func TestFileListPreviewKeepsPatchAndPagination(t *testing.T) {
	f := newQueryFixture(t)
	a := f.app
	readRun(t, a, f.wait, "file.select", fileSelectionInput{Path: "other.txt"})
	before := f.selectedFileRow(t)
	req := automation.ObjectRequest{Action: "read", URI: queryFilesURI, Limit: 1}
	first := f.object(t, req)
	readRun(t, a, f.wait, "file.view", displayExample{Mode: "source"})
	req.Cursor = first["nextCursor"].(string)
	last := f.object(t, req)
	row := last["items"].([]any)[0].(map[string]any)
	if row["address"] != before["address"] || row["selected"] != true || first["viewToken"] == last["viewToken"] {
		t.Fatal("viewer identity and list identity must be independent", row)
	}
	readRun(t, a, f.wait, "files.filter", filesExample{Query: cmdexec.Text("README")})
	only := f.object(t, automation.ObjectRequest{Action: "read", URI: queryFilesURI})
	if only["total"] != float64(1) || only["items"].([]any)[0].(map[string]any)["selected"] != false ||
		f.selectedFileRow(t)["address"] != before["address"] {
		t.Fatal("a filter changed the hidden selection or its patch")
	}
}

func TestFileListTreeStatusDoesNotChangeSource(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	readRun(t, a, f.wait, "detail.mode", compareExample{Mode: "tree"})
	listed := slices.Clone(p.files.Files())
	item := f.selectedFileRow(t)
	path := item["path"].(string)
	if source, _ := p.files.Listed(path); item["status"] != "M" || source.Status != "" || !slices.Equal(listed, p.files.Files()) {
		t.Fatal("the directory must keep unmodified tree entries", item)
	}
	// Reusing a rendered tree must respect the same comparison as the CLI.
	// Hold delivery between configuring whitespace and installing new stats.
	var frame fileTreeFrame
	tt := ui.NewTester(func(c *ui.Context) { frame = a.projectFileTree(c, a.current(), renderedDetailPage(p)) }, 500, 500)
	check := func(want string) {
		t.Helper()
		tt.Frame()
		node, ok := frame.model.Node(path)
		row := f.selectedFileRow(t)
		if !ok || row["status"] != want || node.Status != want || node.Stats.Known != (want != "") || row["address"] != item["address"] {
			t.Errorf("comparison status: UI %q (stats %v), CLI %v, want %q", node.Status, node.Stats.Known, row, want)
		}
	}
	check("M")
	request := a.ExecuteUICommand(a.pageExportRequest("comparison.configure", compareExample{IgnoreSpace: cmdexec.Bool(!p.Comparison().IgnoreSpace)}))
	if request.Status != "accepted" {
		t.Fatal(request.Status, request.Error)
	}
	deliver := receiveProfileCallback(t, f.queue)
	check("")
	deliver()
	if done := f.wait(mustUICommandResult(t, a, request.RequestID)); done.Status != "completed" {
		t.Fatal(done.Status, done.Error)
	}
	check("M")
}

func TestFileListRenameAndSourceOnlyTargets(t *testing.T) {
	f := newQueryFixture(t)
	p := f.page
	row := gitread.File{Path: "new name", OldPath: "old name", Status: "R100"}
	p.installPageState(p.WithSide(1).WithPreview(1).WithSinglePath(row.Path))
	check := func(path, rev string) {
		t.Helper()
		loc, ok := cli.ListedAddress(p.repo, p.ReadingTarget(), p.Mode(), p.files.Directory() != nil, p.SinglePath() != "", row).FixedAddress(objectRepo{}.Repository, p.repo.EmptyTree)
		if !ok || loc.Path != path || loc.Get("rev") != rev {
			t.Fatal("wrong file row identity", loc, path, rev)
		}
		if _, err := address.Parse(loc.String()); err != nil {
			t.Fatal(err)
		}
	}
	check("diff/"+row.Path, "")
	p.installPageState(p.WithMode(1))
	check("blob/"+row.OldPath, p.Comparison().Old)
	p.files = p.files.WithDirectory(files.NewDirectory(files.Read{Key: "fixture"}), true)
	check("blob/"+row.Path, p.Comparison().New)
}
