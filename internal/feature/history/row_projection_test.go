package history

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/historyview"
	"xggit/internal/navigationview"
)

func TestRowsInvalidateTokensWithoutReindexingAnUnchangedWindow(t *testing.T) {
	s := mergeWindow()
	var r RowProjection
	r.Observe(s, 7, 4)
	id, index := r.Token(), r.Index()
	r.Observe(s, 7, 4)
	if r.Token() != id || r.Version() != 1 || r.Rows() != s.RowsKey() || r.Selected(s, 4).Index != index {
		t.Fatal("unstable observation")
	}
	r.Observe(s, 8, 4)
	if r.Token() == id || r.Index() != index || r.Version() != 2 {
		t.Fatal("job and row identities were coupled")
	}
	g := r.Graph(s, r.Token())
	if g.FoldableCount != s.FoldableCount() || len(g.Candidates) != 1 || g.Candidates[0] != (GraphCandidate{Commit: tip, Foldable: true, Visible: true}) {
		t.Fatal(g)
	}
	g.Candidates[0].Commit = "changed"
	if r.Graph(s, r.Token()).Candidates[0].Commit != tip {
		t.Fatal("caller mutated cache")
	}
	before := r
	next := linear()
	if r.Selected(next, 4).Index != nil {
		t.Fatal("borrowed the preceding index")
	}
	r.Observe(next, 8, 4)
	if r.Version() != 3 || r.Index() == index || len(r.Graph(next, r.Token()).Candidates) != 0 || before.Graph(s, id).Candidates[0].Commit != tip {
		t.Fatal("replacement did not detach old rows")
	}
	commits := make([]gitread.Commit, 130)
	for i := range commits {
		commits[i] = gitread.Commit{OID: fmt.Sprintf("%040x", i+1), Parents: []string{mid, side}}
	}
	large := State{}.WithCommits(commits).Rebuilt(nil)
	r.Observe(large, 9, 4)
	if got := r.Graph(large, r.Token()); len(got.Candidates) != 128 || got.Omitted != 2 || got.Candidates[127].Commit != commits[127].OID {
		t.Fatal(got.Omitted, len(got.Candidates))
	}
}
func TestOriginalGraphOwnerAndDetailSelection(t *testing.T) {
	s := mergeWindow()
	if mode, ok := s.FoldAction(tip, true); !ok || mode != "collapse" {
		t.Fatal(mode)
	}
	if mode, ok := s.FoldAction(tip, false); !ok || mode != "expand" {
		t.Fatal(mode)
	}
	if _, ok := s.FoldAction(side, true); ok {
		t.Fatal("not foldable")
	}
	plan := Plan{Mode: "reveal", ProjectionToken: "rows"}
	if !plan.RevealFold(s) || plan.RevealFold(s.WithRow(-1)) || plan.FoldRequest().ProjectionToken != "rows" {
		t.Fatal("lost revealed row")
	}
	f := &Fold{projection: "old"}
	if f.Check(f, true) != nil || f.Check(f, false) == nil || f.Check(&Fold{projection: "new"}, true) == nil {
		t.Fatal("stale fold guard")
	}
	for _, c := range []gitread.Commit{{OID: side}, {OID: side, Parents: []string{base}}, {OID: side, Shallow: true, Parents: []string{base}}} {
		old := "empty"
		if len(c.Parents) > 0 {
			old = base
		}
		if c.Shallow {
			old = ""
		}
		v := DetailSelection{EmptyTree: "empty", Commit: side, Comparison: gitread.Comparison{Old: old, New: side}}
		if !s.SelectionMatches(c, v) {
			t.Fatal(c)
		}
		v.FileError = "failed"
		if s.SelectionMatches(c, v) {
			t.Fatal("reused a failed read")
		}
	}
	if x, moved := s.WithGraphX(1e4).RevealLane(0, 20); !moved || x != 0 {
		t.Fatal("unmeasured viewport", x)
	}
	if x, moved := s.WithRow(-1).WithGraphX(11).RevealLane(4, 20); moved || x != 11 {
		t.Fatal("missing cursor", x)
	}
	if x, moved := s.WithGraphX(0).RevealLane(5, 35); !moved || x <= 0 {
		t.Fatal("narrow viewport", x)
	}
}
func TestGraphSpacingMenuUsesCurrentValueAndRetainsWriteFailure(t *testing.T) {
	tr := func(s string) string { return s }
	menu := SpacingMenu(27, tr, func(name string, value int, disabled, checked bool) navigationview.MenuItem {
		return navigationview.MenuItem{Label: name, Disabled: disabled, Checked: checked, Key: strconv.Itoa(value)}
	})
	var checked []string
	for _, v := range menu.Children {
		if v.Checked {
			checked = append(checked, v.Key)
		}
	}
	last := menu.Children[len(menu.Children)-1]
	if !slices.Equal(checked, []string{"27"}) || last.InputValue != "27" || last.Key != historyview.GraphSpacingInputKey {
		t.Fatal(menu)
	}
	v, err := Spacing{from: 20, to: 27}, errors.New("failed")
	if !v.NeedsWrite() || !errors.Is(v.Persist(func(n int) error {
		if n != 27 {
			t.Fatal(n)
		}
		return err
	}, tr), err) || v.Persist(func(int) error { return nil }, tr) != nil {
		t.Fatal("lost write status")
	}
}
func TestCountAndScopeUseTheVisibleWindow(t *testing.T) {
	s := linear()
	tr := func(v string) string { return v }
	if groupedNumber(1234567) != "1,234,567" || s.CountLabel(false, nil, tr) != "3 条" || s.WithMore(true).CountLabel(false, nil, tr) != "3+ 条" || !strings.Contains(s.CountDetail(true, tr), "浅克隆") || !strings.Contains(s.WithMore(true).CountDetail(false, tr), "部分") {
		t.Fatal("history window")
	}
	if s.WithDraft(s.Draft().WithKind("版本代码")).SearchScope(func() string { return "HEAD" }, tr) != "搜索版本：HEAD" || !strings.Contains(s.WithDraft(s.Draft().WithKind("提交 ID / 引用")).SearchScope(nil, tr), "定位") || s.SearchScope(nil, tr) == "" {
		t.Fatal("search context")
	}
}

func TestRowTokenTracksPageEvenWhenReadAndRowsAreReused(t *testing.T) {
	s := linear()
	var r RowProjection
	r.Observe(s, 7, 11)
	if r.token != "" || r.Token() != "projection:11:1" {
		t.Fatal("unexpected initial token")
	}
	copyOfPage := r
	index := r.Index()
	r.Observe(s, 7, 12)
	if copyOfPage.Token() != "projection:11:1" || r.Token() != "projection:12:1" || copyOfPage.Index() != r.Index() || index != r.Index() {
		t.Fatal("page incarnation lost")
	}
	r.Observe(s, 8, 12)
	if r.Token() != "projection:12:2" || r.Index() != index {
		t.Fatal("generation did not invalidate token")
	}
	r.Observe(linear(), 8, 12)
	if r.Token() != "projection:12:3" || r.Index() == index {
		t.Fatal("row replacement did not invalidate token")
	}
}
