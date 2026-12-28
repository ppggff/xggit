package cli

import (
	"slices"
	"strings"
	"testing"
	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"

	"github.com/egoist/mygo/ui/editor"
)

func objectDocument(t *testing.T) Reading {
	t.Helper()
	patch := editor.FilePatch{OldName: "old", NewName: "file", Hunks: []editor.PatchHunk{
		{OldStart: 2, NewStart: 5, OldLines: 2, NewLines: 2, Lines: []string{"-旧", "+新", " body"}},
		{OldStart: 9, NewStart: 12, OldLines: 1, NewLines: 1, Lines: []string{" tail"}},
	}}
	doc := filebodyview.NewDocument(filebodyview.DocumentValues{Source: "一\r\nsecond\rthird\n", SourcePath: "file", HasPatch: true}, patch, nil)
	m, err := filereading.New(doc, true)
	if err != nil {
		t.Fatal(err)
	}
	return Reading{Model: m, Preview: 1}
}

func TestObjectBodyHonorsTheMountedSelectionAndSourceRange(t *testing.T) {
	r := objectDocument(t)
	out := Data{}
	location := ReadingAddress{ViewTarget: ViewTarget{Kind: "source", Path: "file", Version: "WORKTREE"}}
	repo := Repository{Alias: "repo"}
	mounted := true
	pose := filebodyview.Reading{}
	pose.Code.Selections = []editor.Selection{{Anchor: 3, Head: 0}}
	run := func(a address.Address, region string, want string) {
		t.Helper()
		err := r.Body(out, repo, "", a, region, 1, func() (filebodyview.Reading, bool) { return pose, mounted }, func(string) ReadingAddress { return location })
		if (err != nil) != (want != "") || err != nil && err.Error() != want {
			t.Fatal(a, region, err, want)
		}
	}
	run(address.Address{}, "selection", "")
	first := out["selection"].([]Data)[0]
	if first["text"] != "一" || !strings.Contains(first["address"].(string), "worktree") || len(first["context"].([]string)) != 2 {
		t.Fatal(first)
	}
	mounted = false
	run(address.Address{}, "selection", "no_selection")
	mounted = true
	run(address.Address{}, "viewer/new/selection", "no_selection")
	a := address.Address{Start: 2, End: 3}
	run(a.With("side", "old"), "viewer/lines", "invalid_side")
	location.Version = strings.Repeat("b", 40)
	run(a, "viewer/lines", "")
	if item := out["lines"].([]Data)[0]; item["text"] != "second\nthird" || !strings.Contains(item["address"].(string), location.Version) {
		t.Fatal(item)
	}
	r.Blocked = true
	run(a, "viewer/lines", "content_unavailable")
	r.Blocked = false
	location.Kind = "commit"
	run(a, "viewer/lines", "unsupported_page")
	location.Kind, location.Side, location.ListPath, location.Version = "diff", "old", "file", "abc"
	run(a, "viewer/lines", "")
	if item := out["lines"].([]Data)[0]; item["text"] != "旧\nbody" || item["side"] != "old" {
		t.Fatal(item)
	}
	run(address.Address{Start: 3, End: 9}, "viewer/lines", "lines_unavailable")
	snap := editor.NewBuffer("a\nb\nc").Snapshot()
	if _, _, e := rangeLines(snap, []int{1}, Span{Start: 1, End: 1}, 1); e != nil {
		t.Fatal(e)
	}
	if _, _, e := rangeLines(editor.NewBuffer(strings.Repeat("x", automation.CLISourceBytes)).Snapshot(), nil, Span{Start: 1, End: 1}, 0); e == nil || e.Error() != "source_too_large" {
		t.Fatal(e)
	}
}

func TestVisibleRowsRespectFoldsLineMappingAndByteBudget(t *testing.T) {
	r := objectDocument(t)
	side := ViewTarget{Kind: "source"}
	read := func(want string, rows ...int) Data {
		t.Helper()
		out := Data{}
		got := r.Viewport(out, side, "", func(s string) []int { return rows })
		if (got.Error != nil) != (want != "") || got.Error != nil && got.Error.Code != want {
			t.Fatal(got.Error, want)
		}
		return out
	}
	visible := read("", 0, 2, 3)["visible"].(Data)
	lines := visible["lines"].([]Data)
	if len(lines) != 3 || lines[0]["text"] != "一" || lines[1]["text"] != "third" || lines[2]["text"] != "" || visible["truncated"] != false {
		t.Fatal(visible)
	}
	if got := r.Viewport(nil, side, "old", nil); got.Error.Code != "unsupported_page" {
		t.Fatal(got)
	}
	read("viewport_unavailable")
	read("content_unavailable", 99)
	side = ViewTarget{Kind: "diff", Side: "new"}
	if got := ViewportRows(r.Model.Document(), "old", []int{0, 1, 2, 3}); !slices.Equal(got, []int{2, 3, 9}) {
		t.Fatal(got)
	}
	if got := ViewportRows(r.Model.Document(), "source", []int{0, -1, 2}); !slices.Equal(got, []int{1, 3}) {
		t.Fatal(got)
	}
	read("viewport_unavailable", 9)
	lines = read("", 0, 2)["visible"].(Data)["lines"].([]Data)
	if len(lines) != 2 || lines[0]["number"] != 5 || lines[1]["number"] != 12 || lines[1]["text"] != "tail" {
		t.Fatal(lines)
	}
	r = Reading{}
	side = ViewTarget{Kind: "source"}
	read("content_unavailable", 0)
	limited := editor.NewBuffer("a\n" + strings.Repeat("x", automation.CLISourceBytes) + "\nend").Snapshot()
	if got := visibleLines(limited, "source", []int{1, 2, 3}, nil); len(got) != 1 || got[0]["text"] != "a" {
		t.Fatal(len(got))
	}
	if got := visibleLines(limited, "source", []int{1, 3}, nil); len(got) != 2 || got[1]["text"] != "end" {
		t.Fatal(got)
	}
	if got := visibleLines(limited, "source", []int{1, 1}, nil); len(got) != 1 {
		t.Fatal(got)
	}
	if got := visibleLines(limited, "old", []int{1, 9}, []int{1, 4}); len(got) != 1 {
		t.Fatal(got)
	}
	rows := make([]int, automation.CLISourceLines+1)
	for i := range rows {
		rows[i] = i + 1
	}
	snap := editor.NewBuffer(strings.Repeat("x\n", len(rows))).Snapshot()
	if got := visibleLines(snap, "source", rows, nil); len(got) != automation.CLISourceLines {
		t.Fatal(len(got))
	}
}
