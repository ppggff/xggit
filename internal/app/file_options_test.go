package app

import (
	"encoding/json"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/files"
	"xggit/internal/filelist"
	"xggit/internal/workspacesnapshot"
)

// Options is a value with private fields, so a state token sees it only through
// its own encoding. Losing a field there would accept clicks on a stale list.
func TestFileListTokenSeesEveryOption(t *testing.T) {
	a, p, _ := readingFixture(t)
	s, start := a.current(), p.files.Options()
	seen := map[string]string{a.fileTreeFrameToken(s, p): "start"}
	for name, next := range map[string]filelist.Options{
		"filter":  start.WithFilter("x"),
		"scope":   start.WithWhole(true),
		"layout":  filelist.LayoutChange(true, false).Apply(start),
		"sort":    filelist.OrderChange(filelist.Order{Sort: filelist.SortName}).Apply(start),
		"reverse": filelist.OrderChange(filelist.Order{Sort: filelist.SortNameDescending}).Apply(start),
		"folders": filelist.OrderChange(filelist.Order{FoldersFirst: true}).Apply(start),
	} {
		p.files = p.files.WithOptions(next)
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
	applyPageInputs(p, checkpoints.page.Decoded(stored))
	want := filelist.Restore("草稿 a", workspacesnapshot.AppFilesLayout{WholeTree: true, FlatFiles: true}, workspacesnapshot.AppFilesOrder{FileSort: "name-desc", FilesFoldersFirst: true})
	if p.files.Options() != want {
		t.Fatalf("restored %+v", p.files.Options())
	}
	saved := capturePage(p)
	saved.SinglePath = "src/a.go"
	for name, v := range map[string]any{"page": saved, "wire": checkpoints.page.Encoded(saved)} {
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
		p.files = p.files.WithOptions(filelist.OrderChange(order).Apply(filelist.Options{}))
		for name, v := range map[string]any{"page": capturePage(p), "wire": checkpoints.page.Encoded(capturePage(p))} {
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
	before := p.files.Options()
	for _, raw := range []string{`{"foldersFirst":"x","page":"` + p.ID() + `"}`, `{"foldersFirst":1,"page":"` + p.ID() + `"}`, `{"foldersFirst":"x","page":"missing"}`} {
		got := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "files.sort", Arguments: json.RawMessage(raw), Source: "test"})
		if got.Status != "rejected" || got.Error == nil || got.Error.Code != "invalid_arguments" || got.Error.Message != "命令参数类型无效" {
			t.Fatalf("%s returned %+v %+v", raw, got.Status, got.Error)
		}
	}
	if p.files.Options() != before {
		t.Fatal("a rejected command changed the page")
	}
}

func TestRepeatedFileSortKeepsTheBuiltList(t *testing.T) {
	a, p, wait := readingFixture(t)
	sort := func() cmdexec.Result {
		return wait(a.ExecuteUICommand(a.pageCommandRequest("files.sort", `{"sort":"name-desc"}`)))
	}
	sort()
	built, position := p.files.Generation(), p.files.Place().Reveal
	if r := sort(); r.Status != "completed" || len(r.Receipts) != 1 || p.files.Generation() != built || p.files.Place().Reveal != position {
		t.Fatalf("status %s, projection %d to %d, reveal %d to %d", r.Status, built, p.files.Generation(), position, p.files.Place().Reveal)
	}
}

func TestComparisonInspectionReturnsToFileOptions(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	older, newer := p.timeline.ID(1), p.timeline.ID(0)
	if r := wait(selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{older, newer}})); r.Status != "completed" {
		t.Fatal(r.Error)
	}
	readRun(t, a, wait, "comparison.pin", cmdexec.Empty{})
	p = a.current().current()
	saved := workspacesnapshot.AppFilesLayout{WholeTree: true, FlatFiles: true}
	kept := filelist.OrderChange(filelist.Order{Sort: filelist.SortName, FoldersFirst: true}).Apply(p.files.Options())
	p.files = p.files.WithOptions(kept.WithView("draft", saved))
	inspect := func(oid string) {
		t.Helper()
		if r := wait(a.ExecuteUICommand(a.pageCommandRequest("comparison.inspect", string(cmdexec.EncodeArgs(filesExample{Target: oid}))))); r.Status != "completed" {
			t.Fatal(r.Error)
		}
	}
	inspect(older)
	if p.files.Options() != kept.WithView("", workspacesnapshot.AppFilesLayout{}) {
		t.Fatalf("inspection shows %+v", p.files.Options())
	}
	p.files = p.files.WithOptions(p.files.Options().WithFilter("temporary"))
	inspect("")
	if p.files.Options() != kept.WithView("draft", saved) {
		t.Fatalf("returned to %+v", p.files.Options())
	}
}

// Menus submit the typed requests. Their JSON stays what callers already see.
func TestFilesRequestsKeepTheirArguments(t *testing.T) {
	target := files.Target{Repository: "r", Page: "p"}
	for _, tt := range []struct {
		request any
		shared  filesExample
	}{
		{files.FilterRequest{Target: target, Query: cmdexec.Text("")}, filesExample{Query: cmdexec.Text("")}},
		{files.ScopeRequest{Target: target, Scope: "all", Query: cmdexec.Text("a")}, filesExample{Scope: "all", Query: cmdexec.Text("a")}},
		{files.SortRequest{Target: target, Sort: "name"}, filesExample{Sort: "name"}},
		{files.SortRequest{Target: target, FoldersFirst: cmdexec.Bool(false)}, filesExample{FoldersFirst: cmdexec.Bool(false)}},
		{files.LayoutRequest{Target: target, Mode: "list"}, filesExample{Mode: "list"}},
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

func TestFileColumnsRejectBlockedPageBeforeCheckingLayout(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	original := a.filesColumnsState(p).Token
	for _, tc := range []struct {
		covered bool
		want    string
	}{
		{false, "仓库暂不可用，请重试"},
		{true, "请先关闭当前面板"},
	} {
		s.unavailable = savedPlaceholder(savedSession{})
		a.messagePanel = a.messagePanel.WithOpen(tc.covered)
		for _, raw := range []string{`{}`, `{"columnOrder":["stats","name","status"]}`} {
			r := a.ExecuteUICommand(a.pageCommandRequest("files.columns", raw))
			if r.Status != "rejected" || r.Error == nil || r.Error.Message != tc.want || len(r.Receipts) != 0 || a.filesColumnsState(p).Token != original {
				t.Fatal(tc, r.Status, r.Error, r.Receipts)
			}
		}
		a.messagePanel = a.messagePanel.WithOpen(false)
		s.unavailable = unavailableSession{}
	}
}
