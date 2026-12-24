package app

import (
	"encoding/json"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/filelist"
	"xggit/internal/workspacesnapshot"
)

// Options is a value with private fields, so a state token sees it only through
// its own encoding. Losing a field there would accept clicks on a stale list.
func TestFileListTokenSeesEveryOption(t *testing.T) {
	a, p, _ := readingFixture(t)
	s, start := a.current(), p.fileOptions
	seen := map[string]string{a.fileTreeFrameToken(s, p): "start"}
	for name, next := range map[string]filelist.Options{
		"filter":  start.WithFilter("x"),
		"scope":   start.WithWhole(true),
		"layout":  filelist.LayoutChange(true, false).Apply(start),
		"sort":    filelist.OrderChange(filelist.Order{Sort: filelist.SortName}).Apply(start),
		"reverse": filelist.OrderChange(filelist.Order{Sort: filelist.SortNameDescending}).Apply(start),
		"folders": filelist.OrderChange(filelist.Order{FoldersFirst: true}).Apply(start),
	} {
		p.fileOptions = next
		token := a.fileTreeFrameToken(s, p)
		if other, ok := seen[token]; ok {
			t.Fatalf("%s and %s share a token", name, other)
		}
		seen[token] = name
	}
}

// Pages saved by earlier versions use these flat names in this order.
func TestSavedFileOptionsKeepTheirFormat(t *testing.T) {
	const fields = `"WholeTree":true,"FlatFiles":true,"SinglePath":"src/a.go","FileSort":"name-desc","FilesFoldersFirst":true`
	const input = `{"Kind":"history","FileFilter":"草稿 a",` + fields + `}`
	var stored workspacesnapshot.AppSavedPage
	if err := json.Unmarshal([]byte(input), &stored); err != nil {
		t.Fatal(err)
	}
	_, source, _ := readingFixture(t)
	p := newPage(source.repo, "restored", "history")
	applyPageInputs(p, decodeAppSavedPage(stored))
	want := filelist.Restore("草稿 a", workspacesnapshot.AppFilesLayout{WholeTree: true, FlatFiles: true}, workspacesnapshot.AppFilesOrder{FileSort: "name-desc", FilesFoldersFirst: true})
	if p.fileOptions != want {
		t.Fatalf("restored %+v", p.fileOptions)
	}
	saved := capturePage(p)
	saved.SinglePath = "src/a.go"
	for name, v := range map[string]any{"page": saved, "wire": encodeAppSavedPage(saved)} {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), fields) || !strings.Contains(string(raw), `"FileFilter":"草稿 a"`) {
			t.Fatalf("%s changed the saved format: %s", name, raw)
		}
	}
}

func TestDefaultFileOptionsAreNotSaved(t *testing.T) {
	_, p, _ := readingFixture(t)
	for _, order := range []filelist.Order{{}, {Sort: filelist.SortDefault}} {
		p.fileOptions = filelist.OrderChange(order).Apply(filelist.Options{})
		for name, v := range map[string]any{"page": capturePage(p), "wire": encodeAppSavedPage(capturePage(p))} {
			raw, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), `"FileSort"`) || strings.Contains(string(raw), `"FilesFoldersFirst"`) || !strings.Contains(string(raw), `"WholeTree":false,"FlatFiles":false`) {
				t.Fatalf("%s saved default options: %s", name, raw)
			}
		}
	}
}

func TestFilesCommandsRejectWrongTypesAsBefore(t *testing.T) {
	a, p, _ := readingFixture(t)
	before := p.fileOptions
	for _, raw := range []string{`{"foldersFirst":"x","page":"` + p.id + `"}`, `{"foldersFirst":1,"page":"` + p.id + `"}`, `{"foldersFirst":"x","page":"missing"}`} {
		got := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "files.sort", Arguments: json.RawMessage(raw), Source: "test"})
		if got.Status != "rejected" || got.Error == nil || got.Error.Code != "invalid_arguments" || got.Error.Message != "命令参数类型无效" {
			t.Fatalf("%s returned %+v %+v", raw, got.Status, got.Error)
		}
	}
	if p.fileOptions != before {
		t.Fatal("a rejected command changed the page")
	}
}

func TestRepeatedFileSortKeepsTheBuiltList(t *testing.T) {
	a, p, wait := readingFixture(t)
	sort := func() cmdexec.Result {
		return wait(a.ExecuteUICommand(a.pageCommandRequest("files.sort", `{"sort":"name-desc"}`)))
	}
	sort()
	built, position := p.treeProjection, p.filesRevealSerial
	if r := sort(); r.Status != "completed" || len(r.Receipts) != 1 || p.treeProjection != built || p.filesRevealSerial != position {
		t.Fatalf("status %s, projection %d to %d, reveal %d to %d", r.Status, built, p.treeProjection, position, p.filesRevealSerial)
	}
}

func TestComparisonInspectionReturnsToFileOptions(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	older, newer := p.commits[1].OID, p.commits[0].OID
	if r := wait(selectHistory(t, a, p, cmdexec.Args{Mode: "replace", Commits: []string{older, newer}})); r.Status != "completed" {
		t.Fatal(r.Error)
	}
	readRun(t, a, wait, "comparison.pin", cmdexec.Args{})
	p = a.current().current()
	saved := workspacesnapshot.AppFilesLayout{WholeTree: true, FlatFiles: true}
	kept := filelist.OrderChange(filelist.Order{Sort: filelist.SortName, FoldersFirst: true}).Apply(p.fileOptions)
	p.fileOptions = kept.WithView("draft", saved)
	inspect := func(oid string) {
		t.Helper()
		if r := wait(a.ExecuteUICommand(a.pageCommandRequest("comparison.inspect", string(cmdexec.EncodeArgs(cmdexec.Args{Target: oid}))))); r.Status != "completed" {
			t.Fatal(r.Error)
		}
	}
	inspect(older)
	if p.fileOptions != kept.WithView("", workspacesnapshot.AppFilesLayout{}) {
		t.Fatalf("inspection shows %+v", p.fileOptions)
	}
	p.fileOptions = p.fileOptions.WithFilter("temporary")
	inspect("")
	if p.fileOptions != kept.WithView("draft", saved) {
		t.Fatalf("returned to %+v", p.fileOptions)
	}
}

// Menus submit the typed requests. Their JSON stays what callers already see.
func TestFilesRequestsKeepTheirArguments(t *testing.T) {
	target := filesTarget{Repository: "r", Page: "p"}
	for _, tt := range []struct {
		request any
		shared  cmdexec.Args
	}{
		{filesFilterRequest{filesTarget: target, Query: cmdexec.Text("")}, cmdexec.Args{Query: cmdexec.Text("")}},
		{filesScopeRequest{filesTarget: target, Scope: "all", Query: cmdexec.Text("a")}, cmdexec.Args{Scope: "all", Query: cmdexec.Text("a")}},
		{filesSortRequest{filesTarget: target, Sort: "name"}, cmdexec.Args{Sort: "name"}},
		{filesSortRequest{filesTarget: target, FoldersFirst: cmdexec.Bool(false)}, cmdexec.Args{FoldersFirst: cmdexec.Bool(false)}},
		{filesLayoutRequest{filesTarget: target, Mode: "list"}, cmdexec.Args{Mode: "list"}},
	} {
		tt.shared.Repository, tt.shared.Page = target.Repository, target.Page
		got, err := json.Marshal(tt.request)
		if err != nil {
			t.Fatal(err)
		}
		if want := cmdexec.EncodeArgs(tt.shared); string(got) != string(want) {
			t.Fatalf("%T encodes as %s, want %s", tt.request, got, want)
		}
	}
}
