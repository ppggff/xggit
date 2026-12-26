package cli

import (
	"strings"
	"testing"
	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/sourceread"
)

func TestTodoScopeDoesNotResolveANumberInAnotherSpaceOrKind(t *testing.T) {
	s := TodoScope{Instance: "i", Spaces: map[string]bool{"r": true, "other": true}, State: collaboration.NewState()}
	s.State.Todos["todo"] = collaboration.Todo{ID: "todo", Space: "r", PublicNumber: 13}
	s.State.Threads["thread"] = collaboration.Thread{ID: "thread", Space: "r", PublicNumber: 14}
	s.State.Comments["comment"] = collaboration.Comment{ID: "comment", Thread: "thread", PublicNumber: 15}
	for _, test := range []struct{ kind, num string }{{"todo", "13"}, {"thread", "14"}, {"comment", "15"}} {
		qualified := "xggit:i:r:" + test.kind + ":" + test.num
		for _, ref := range []string{test.num, qualified} {
			for _, kind := range []string{"", test.kind, "unrelated"} {
				v, err := s.Object(ref, kind)
				if kind == "unrelated" || kind == "" && test.kind == "comment" {
					if err == nil {
						t.Fatal("wrong kind", ref, kind)
					}
				} else if err != nil || v.Kind != test.kind || v.ID != test.kind || v.Space != "r" || v.Ref(s.Instance) != qualified {
					t.Fatal(ref, kind, v, err)
				}
			}
		}
		if _, err := s.Object(strings.Replace(qualified, ":r:", ":other:", 1), test.kind); err == nil || err.(*automation.Error).Code != "not_found" {
			t.Fatal("crossed space", test, err)
		}
		if _, err := s.Object("999", test.kind); err == nil || err.(*automation.Error).Code != "not_found" {
			t.Fatal("changed number", test, err)
		}
	}
	for _, v := range []struct{ ref, kind string }{
		{"wrong:i:r:todo:13", "todo"}, {"xggit:i:r:todo:13:extra", "todo"}, {"xggit:i:r::13", ""}, {"xggit:bad:r::13", ""},
		{"xggit:i:r:todo:13", "thread"}, {"xggit:i:r:thread:14", "todo"}, {"18446744073709551616", "todo"},
	} {
		if _, err := s.Object(v.ref, v.kind); err == nil || err.(*automation.Error).Code != "invalid_arguments" {
			t.Fatal(v, err)
		}
	}
}
func TestObjectCursorBoundariesAndInitialTextPage(t *testing.T) {
	for _, v := range []struct {
		cursor       string
		line, offset int
	}{{"", 0, 0}, {"p:1", 1, 0}, {"p:0:1", 0, 1}, {"p:1000000000:8", 1000000000, 8}} {
		if n, o, err := textPosition(v.cursor); err != nil || n != v.line || o != v.offset {
			t.Fatal(v, n, o, err)
		}
	}
	for _, bad := range []string{"3", "x:9223372036854775808:1", "x:bad:1", "x:0:9223372036854775808"} {
		if _, _, err := textPosition(bad); err == nil {
			t.Fatal(bad)
		}
	}
	if _, _, err := ObjectListPage(Data{}, automation.ObjectRequest{Cursor: "2"}, 9, 2, "scope"); err == nil {
		t.Fatal("accepted missing key")
	}
	p := GitPlan{}
	s := sourceread.Result{TotalLines: 3}
	s.NextPage.Line = 1
	out := Data{}
	if err := p.publishTextPage(out, address.Address{}, s, "key", 0); err != nil || !strings.HasSuffix(out["nextCursor"].(string), ":1") {
		t.Fatal(out, err)
	}
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	if _, ok := FixedDiffAddress(Repository{}, b, a, b, "f"); ok {
		t.Fatal("empty tree as right target")
	}
	if _, ok := FixedDiffAddress(Repository{}, "", "", b, "f"); ok {
		t.Fatal("empty base without a known tree")
	}
}
