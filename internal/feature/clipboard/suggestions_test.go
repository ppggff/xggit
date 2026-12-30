package clipboard

import (
	"iter"
	"slices"
	"strconv"
	"testing"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
)

func TestClipboardMenusReadOnlyTheAddressedSource(t *testing.T) {
	h := SuggestionSource{
		Message: func() (string, bool) { return "message", true }, Result: func() string { return "request" },
		Operations: func(n int) []string {
			if n != 128 {
				t.Fatal(n)
			}
			return []string{"operation"}
		},
		Notices: 2, Notice: func(i int) string { return strconv.Itoa(i) },
	}
	if h.Suggestions("revision", nil) != nil {
		t.Fatal("treated content digest as a revision")
	}
	field := map[string]string{"scope": "message-panel"}
	value := func(key string) string { return field[key] }
	check := func(k string, want ...string) {
		t.Helper()
		field["kind"] = k
		actual := h.Suggestions("target", value)
		if !slices.Equal(actual, want) || (actual == nil) != (want == nil) {
			t.Fatal(k, actual, want)
		}
	}
	check("hash", "message")
	h.Message = func() (string, bool) { return "", false }
	check("hash")
	field["scope"] = "page"
	check("command-result", "request")
	h.Result = func() string { return "" }
	check("command-result")
	check("notification", "1", "0")
	check("operation", "operation")
	h.Page = func(repo, page string) (PageChoices, bool) { return PageChoices{}, false }
	check("hash")
	field["repository"], field["page"] = "repo", "page"
	h.Page = func(repo, page string) (PageChoices, bool) {
		if repo != "repo" || page != "page" {
			t.Fatal(repo, page)
		}
		return PageChoices{
			Refs:     []gitread.Ref{{Name: "one"}, {Name: "one"}, {Name: "two"}},
			Worktree: func() string { return "/a" }, Worktrees: []gitread.Worktree{{Path: "/b"}},
			Headers: func() []Option {
				return []Option{{Kind: "hunk-header", Target: "h"}, {Kind: "hunk-section", Target: "s"}}
			},
			Path: "now", Paths: func() []string { return []string{"now", "", "other"} },
			Blocks:     func(bool) []filecontent.CodeBlock { return []filecontent.CodeBlock{{Index: 4, Open: true}, {Index: 6}} },
			Conditions: func(add func(string)) { add("key") }, Commit: "abc", History: 2, ID: func(i int) string { return []string{"abc", "def"}[i] },
		}, true
	}
	check("ref-full", "one", "two")
	check("worktree-path", "/a", "/b")
	check("hunk-header", "h")
	check("hunk-section", "s")
	check("file-name", "now", "other")
	check("markdown-code", "6")
	check("diagram", "4", "6")
	check("condition", "key")
	check("hash", "abc", "def")
	check("todo-number")
	check("cli-ai")
	h.Page = func(repo, page string) (PageChoices, bool) {
		return PageChoices{Numbers: func(kind, query string, limit int) []string {
			if kind != "thread" || query != "#7" || limit != 128 {
				t.Fatal(kind, query, limit)
			}
			return []string{"thread-id"}
		}}, true
	}
	field["target"] = "#7"
	check("thread-number", "thread-id")
	field["scope"] = "message-panel"
	h.Message = func() (string, bool) { t.Fatal("used a hidden field from an earlier copy kind"); return "", false }
	check("thread-number", "thread-id")
	if !NeedsPage("", field["scope"], field["kind"]) || !FormField("page", field) || FormField("scope", field) {
		t.Fatal("restored form and submission disagree about the owner")
	}
}
func TestDuplicateRowsDoNotConsumeTheClipboardLimit(t *testing.T) {
	calls := 0
	next := func(i int) string {
		calls++
		if calls > 256 {
			t.Fatal("read beyond the limit")
		}
		return strconv.Itoa(i / 2)
	}
	p := PageChoices{History: 100000, ID: next}
	got := p.suggestions("hash")
	if calls != 255 || len(got) != 128 || got[127] != "127" {
		t.Fatal(calls, len(got))
	}
	calls = 0
	p.Blame = true
	p.Lines = func() iter.Seq[gitread.BlameLine] {
		return func(yield func(gitread.BlameLine) bool) {
			for i := range p.History {
				if !yield(gitread.BlameLine{OID: next(i)}) {
					return
				}
			}
		}
	}
	if rows := p.suggestions("hash"); calls != 255 || !slices.Equal(rows, got) {
		t.Fatal(calls, rows)
	}
}
