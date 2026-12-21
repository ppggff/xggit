package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/filetreeview"
)

const queryFilesURI = "xggit://ui/current/files"

// Compare the rendered tree's node order to independent, literal fixture
// paths. Enumerate loaded children even when a folder is collapsed. Calling
// orderedFiles here would test the CLI's implementation against itself.
func queryTreePaths(t *testing.T, model filetreeview.Snapshot) []string {
	t.Helper()
	var paths []string
	var visit func([]string)
	visit = func(keys []string) {
		for _, key := range keys {
			n, ok := model.Node(key)
			if !ok {
				t.Fatalf("missing node %q", key)
			}
			if n.Folder {
				visit(n.Children)
			} else {
				paths = append(paths, n.Tooltip)
			}
		}
	}
	visit(model.Roots())
	return paths
}

func TestCommandQueryFileOrder(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	const nested = "deep/nested/你好 file.go"
	var model filetreeview.Snapshot
	tt := ui.NewTester(func(c *ui.Context) { model = a.projectFileTree(c, a.current(), p).model }, 460, 500)
	check := func(want []string, selected string) string {
		t.Helper()
		tt.Frame()
		before, roots := queryCheckpoint(p), len(a.commands.order)
		state := f.state(t)
		files := state["files"].(map[string]any)
		native := model.Values()
		view := f.pageState(t).FilesView
		if view == nil || files["count"] != float64(len(want)) || files["path"] != selected || native.CurrentPath != selected ||
			files["sort"] != view.Sort || files["foldersFirst"] != view.FoldersFirst || files["layout"] != view.Layout ||
			files["filter"] != native.Input.Value || native.Flat != (view.Layout == "list") || native.Whole != (view.Scope == "all") {
			t.Fatalf("file options or selection disagree: CLI %v native path %q view %+v", files, native.CurrentPath, view)
		}
		if paths := queryTreePaths(t, model); !slices.Equal(paths, want) {
			t.Fatalf("UI order %v, want %v", paths, want)
		}
		var got []string
		cursor := ""
		for {
			data := f.object(t, automation.ObjectRequest{Action: "read", URI: queryFilesURI, Limit: 2, Cursor: cursor})
			if data["viewToken"] != state["viewToken"] || data["total"] != float64(len(want)) {
				t.Fatal("paging changed view or total")
			}
			items := data["items"].([]any)
			for _, raw := range items {
				item := raw.(map[string]any)
				path := item["path"].(string)
				if item["selected"] != (path == selected) {
					t.Fatal("wrong selection", path)
				}
				got = append(got, path)
			}
			cursor, _ = data["nextCursor"].(string)
			if cursor == "" {
				break
			}
			if len(items) == 0 || len(got) >= len(want) {
				t.Fatal("cursor did not advance")
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("CLI order %v, want %v", got, want)
		}
		if len(a.commands.order) != roots || queryCheckpoint(p) != before {
			t.Fatal("observing the file list changed the page")
		}
		return state["viewToken"].(string)
	}
	run := func(id string, args uiCommandArgs) { t.Helper(); readRun(t, a, f.wait, id, args) }
	run("detail.mode", uiCommandArgs{Mode: "tree"})
	check([]string{"README.md", "linked", "other.txt"}, "README.md")
	run("files.scope", uiCommandArgs{Scope: "all"})
	order := []string{"README.md", nested, "linked", "other.txt"}
	old := check(order, "README.md")
	first := f.object(t, automation.ObjectRequest{Action: "read", URI: queryFilesURI, Limit: 2})
	run("files.sort", uiCommandArgs{Sort: "name-desc", FoldersFirst: uiBool(true)})
	roots := len(a.commands.order)
	f.call(t, "cli.object", automation.ObjectRequest{Action: "read", URI: queryFilesURI, Cursor: first["nextCursor"].(string)}, 0, "cursor_expired")
	f.call(t, "cli.object", automation.ObjectRequest{Action: "open", URI: queryFilesURI + "/next", View: old}, 0, "view_changed")
	if len(a.commands.order) != roots {
		t.Fatal("a rejected file request recorded an execution")
	}
	desc := []string{nested, "README.md", "other.txt", "linked"}
	f.open(t, queryFilesURI+"/prev", check(desc, "README.md"), "file.select")
	f.open(t, queryFilesURI+"/next", check(desc, nested), "file.select")
	run("files.layout", uiCommandArgs{Mode: "list"})
	check([]string{"README.md", "other.txt", "linked", nested}, "README.md")
	run("files.filter", uiCommandArgs{Query: uiText(".go")})
	check([]string{nested}, "README.md")
	run("files.filter", uiCommandArgs{Query: uiText("")})
	run("files.layout", uiCommandArgs{Mode: "tree"})
	check(desc, "README.md")
}

// Read on the owner thread without dispatching a queued file completion.
// The GUI's pending highlight and the installed body have distinct lifetimes.
func TestCommandQueryFileSelection(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 500, 500)
	settleKeyboard(tt)
	var model filetreeview.Snapshot
	projection := ui.NewTester(func(c *ui.Context) { model = a.projectFileTree(c, a.current(), p).model }, 500, 500)
	uri, err := address.Parse(queryFilesURI)
	if err != nil {
		t.Fatal(err)
	}
	repo := a.objectRepos()[0]
	observe := func() objectData {
		t.Helper()
		projection.Frame()
		out := a.objectUI(f.req, automation.ObjectRequest{Action: "read", URI: queryFilesURI, Include: []string{"files"}}, uri, repo)
		if out.Error != nil {
			t.Fatal(out.Error)
		}
		return objectMap(out)
	}
	before := len(a.commands.order)
	if err := tt.Click("other.txt"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	pending := observe()
	current := f.pageState(t)
	if current.FileRequest == nil || current.FileRequest.Status != "accepted" || current.FileRequest.Path != "other.txt" || current.File != "README.md" {
		t.Fatal("the accepted file request must be distinct from the installed file", current.FileRequest, current.File)
	}
	if pending["readiness"] != "loading" || pending["selectedTarget"].(map[string]any)["path"] != "other.txt" ||
		model.Values().CurrentPath != "other.txt" || pending["displayedTarget"].(map[string]any)["path"] != "README.md" {
		t.Fatal("lost pending target or replaced the installed body")
	}
	t.Run("pending-row", func(t *testing.T) {
		var selected []string
		for _, raw := range pending["items"].([]any) {
			item := raw.(map[string]any)
			if item["selected"] == true {
				selected = append(selected, item["path"].(string))
			}
		}
		path := pending["files"].(map[string]any)["path"]
		if slices.Equal(selected, []string{"README.md"}) && path == "README.md" {
			knownQueryDifference(t, "UI and selectedTarget select other.txt while files.path and the selected CLI row still name README.md")
		}
		if !slices.Equal(selected, []string{"other.txt"}) || path != "other.txt" {
			t.Fatal("pending row selection", selected, path)
		}
	})
	if f.command(t, before, "file.select").RequestID != current.FileRequest.RequestID {
		t.Fatal("the displayed pending selection belongs to another command")
	}
	applied := observe()
	if applied["readiness"] != "ready" || applied["selectedTarget"].(map[string]any)["path"] != "other.txt" ||
		applied["displayedTarget"].(map[string]any)["path"] != "other.txt" || model.Values().CurrentPath != "other.txt" ||
		applied["files"].(map[string]any)["path"] != "other.txt" {
		t.Fatal("selection and reading did not converge on completion")
	}
	for _, raw := range applied["items"].([]any) {
		row := raw.(map[string]any)
		if row["selected"] != (row["path"] == "other.txt") {
			t.Fatal("wrong selected row after completion", row)
		}
	}
	fromClick := p.displayedReading()
	f.open(t, queryFilesURI+"/prev", applied["viewToken"].(string), "file.select")
	f.open(t, queryFilesURI+"/next", observe()["viewToken"].(string), "file.select")
	if p.displayedReading() != fromClick {
		t.Fatal("click and relative movement produced different readers")
	}
}

func TestCommandQueryFileRowIdentity(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	const name = "other.txt"
	row := func() map[string]any {
		t.Helper()
		out := f.object(t, automation.ObjectRequest{Action: "read", URI: queryFilesURI})
		for _, raw := range out["items"].([]any) {
			item := raw.(map[string]any)
			if item["path"] == name {
				return item
			}
		}
		t.Fatal("missing changed file")
		return nil
	}
	readRun(t, a, f.wait, "file.select", uiCommandArgs{Path: name})
	change := row()
	patch, err := address.Parse(change["address"].(string))
	if err != nil || patch.Path != "diff/"+name || change["status"] != "M" || patch.Get("new") != p.repo.Head || patch.Get("old") != p.commit.Parents[0] {
		t.Fatal("unexpected patch row", change)
	}
	readRun(t, a, f.wait, "file.view", uiCommandArgs{Mode: "source"})
	source := row()
	display := f.state(t)["relations"].(map[string]any)["displayed"].(string)
	blob, err := address.Parse(display)
	if err != nil || blob.Path != "blob/"+name || blob.Get("rev") != p.repo.Head || source["status"] != "M" || source["selected"] != true {
		t.Fatal("wrong displayed source", display, source)
	}
	t.Run("change-address", func(t *testing.T) {
		if source["address"] == display {
			knownQueryDifference(t, "switching the viewer to source also changes the selected change-list item from a patch to a blob")
		}
		if source["address"] != change["address"] {
			t.Fatal("wrong patch identity", source)
		}
	})
	readRun(t, a, f.wait, "detail.mode", uiCommandArgs{Mode: "tree"})
	var model filetreeview.Snapshot
	tt := ui.NewTester(func(c *ui.Context) { model = a.projectFileTree(c, a.current(), p).model }, 500, 500)
	tt.Frame()
	node, ok := model.Node(name)
	tree := row()
	if !ok || node.Status != "M" || tree["address"] != display {
		t.Fatal("expected modified file and a fixed tree blob", node.Status, tree)
	}
	t.Run("tree-status", func(t *testing.T) {
		if tree["status"] == "" {
			knownQueryDifference(t, "the tree marks other.txt as modified (M), the CLI tree item has an empty status")
		}
		if tree["status"] != "M" {
			t.Fatal("wrong file status", tree)
		}
	})
}
