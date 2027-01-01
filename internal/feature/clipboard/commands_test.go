package clipboard

import (
	"fmt"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

type source struct {
	Host
	parent                 bool
	file                   string
	closed, missing, blame bool
	co                     gitread.Commit
	text                   string
	issue                  error
	pageError              error
	called                 int
	staged                 *Value
	module                 *gitread.SubmoduleInfo
}

func (s *source) Closing() bool                               { return s.closed }
func (s *source) Ready() bool                                 { return !s.missing }
func (s *source) Window() Window                              { return s }
func (s *source) Page(repo, id string) (Page, error)          { s.called++; return s, s.pageError }
func (s *source) Stage(v Value) (feature.Intent[Host], error) { s.staged = &v; return nil, nil }
func (s *source) Message() (gitread.Commit, bool)             { return s.co, s.issue == nil }
func (s *source) Usage() (string, error)                      { return s.text, s.issue }
func (s *source) Assistant() (string, error)                  { return "guide", s.issue }
func (s *source) Connection() (string, error)                 { return "profile", s.issue }
func (s *source) Result() (string, string)                    { return "r", s.text }
func (s *source) Operation(id string) (string, error)         { return id, s.issue }
func (s *source) Notice(id string) string                     { return s.text }
func (s *source) Number(kind, id string) (uint64, bool) {
	if kind != "thread" {
		return 0, s.issue == nil
	}
	return 24, s.issue == nil
}
func (s *source) Commit(_ string, parent bool) (gitread.Commit, bool) {
	s.parent = parent
	return s.co, s.blame
}
func (s *source) Short(string) string                          { return "abc" }
func (s *source) File() (string, string)                       { return s.file, "rev" }
func (s *source) Markdown() (string, bool)                     { return s.text, s.issue == nil }
func (s *source) Metadata(kind, target string) (string, error) { return "meta", s.issue }
func (s *source) Condition(target string) (string, error)      { return target, s.issue }
func (s *source) Artifact() (string, string, bool)             { return "p", s.text, s.issue == nil }
func (s *source) Tag(object bool) (string, string, error) {
	if object {
		return "v", "object", s.issue
	}
	return "v", "commit", s.issue
}
func (s *source) Module() *gitread.SubmoduleInfo { return s.module }

func TestDeferredCommitUsesTheOriginalFieldAndVersion(t *testing.T) {
	row := gitread.Commit{OID: "original", Author: "author", Message: "subject", SummaryOnly: true}
	full := gitread.Commit{OID: row.OID, Author: row.Author, Message: "subject\n\nbody\n"}.WithIdentity(gitread.CommitIdentity{
		Email: "author@example.test", Committer: "committer", CommitterEmail: "committer@example.test",
	})
	for _, kind := range []string{"message", "author-email", "committer-name", "committer-email"} {
		req := Request{Kind: kind, Target: row.OID}
		want, err := Resolve(&source{co: full}, req)
		if err != nil || want.Text == "" {
			t.Fatal(kind, want, err)
		}
		req.Revision = want.Summary.Key
		v, err := Resolve(&source{co: row}, req)
		if err != nil || !v.Pending.SummaryOnly || v.Expected == "" {
			t.Fatal(kind, v, err)
		}
		got, err := FinishCommit(v.Summary, v.Expected, full)
		if err != nil || got.Text != want.Text || got.Summary != want.Summary || got.Revision != want.Revision {
			t.Fatal(kind, got, err)
		}
		if _, err := FinishCommit(v.Summary, "old", full); err == nil {
			t.Fatal(kind, "stale text")
		}
		if _, err := FinishCommit(v.Summary, "", row); err == nil {
			t.Fatal(kind, "still partial")
		}
		if _, err := FinishCommit(v.Summary, "", gitread.Commit{OID: "other"}); err == nil {
			t.Fatal(kind, "another commit")
		}
	}
	if _, err := FinishCommit(feature.ClipboardSummary{Kind: "message"}, "", full); err == nil {
		t.Fatal("deferred copy without an original target")
	}
	for _, kind := range []string{"hash", "author-name", "path", "unknown"} {
		if _, err := FinishCommit(feature.ClipboardSummary{Kind: kind, Target: row.OID}, "", full); err == nil {
			t.Fatal("unrequested metadata", kind)
		}
	}
	empty := gitread.Commit{OID: row.OID}
	for _, kind := range []string{"message", "author-email"} {
		got, err := FinishCommit(feature.ClipboardSummary{Kind: kind, Target: row.OID}, "", empty)
		if (err == nil) != (kind == "message") || err == nil && (got.Summary.Key != TextKey("") || got.Summary.Bytes != 0) {
			t.Fatal(kind, got, err)
		}
	}
}

func TestPrepareOnlyStagesAnAvailableMatchingValue(t *testing.T) {
	h := &source{file: "path", co: gitread.Commit{OID: "hash", Author: "name", Message: "subject"}, text: "raw"}
	bad := func(r Request, message string) {
		t.Helper()
		h.staged = nil
		if _, e := prepare(h, r); e == nil || e.Error() != message || h.staged != nil {
			t.Fatal(r, e, h.staged)
		}
	}
	good := func(r Request, text, target string) Value {
		t.Helper()
		h.staged = nil
		if _, e := prepare(h, r); e != nil || h.staged == nil {
			t.Fatal(r, e)
		}
		v := *h.staged
		if v.Summary.Kind != r.Kind || v.Text != text || v.Summary.Target != target || v.Summary.Bytes != len(text) || v.Summary.Key != cmdkernel.Key(text) {
			t.Fatal(v)
		}
		return v
	}
	fail := fmt.Errorf("refused")
	h.closed = true
	bad(Request{}, "剪贴板窗口不可用")
	h.closed = false
	h.missing = true
	bad(Request{}, "剪贴板窗口不可用")
	h.missing = false
	panel := Request{Scope: "message-panel", Kind: "message"}
	if v := good(panel, "subject", "hash"); v.Revision != "hash" {
		t.Fatal(v)
	}
	panel.Kind = "hash"
	good(panel, "hash", "hash")
	panel.Target = "hash"
	good(panel, "hash", "hash")
	h.co.OID = ""
	panel.Target = ""
	bad(panel, "提交信息面板已变化")
	h.co.OID = "hash"
	panel.Target = "stale"
	bad(panel, "提交信息面板已变化")
	panel.Target = "hash"
	panel.Kind = "path"
	bad(panel, "提交信息面板已变化")
	h.issue = fail
	panel.Kind = "hash"
	bad(panel, "提交信息面板已变化")
	h.issue = nil
	for _, tt := range []struct{ kind, text, target string }{
		{"cli-usage", "raw", ""}, {"cli-ai", "guide", ""}, {"cli-connection", "profile", ""},
		{"operation", "op", "op"}, {"command-result", "raw", "r"}, {"notification", "raw", "id"},
	} {
		good(Request{Kind: tt.kind, Target: tt.target}, tt.text, tt.target)
	}
	good(Request{Kind: "command-result"}, "raw", "r")
	bad(Request{Kind: "command-result", Target: "gone"}, "命令结果已变化，请重新选择")
	bad(Request{Kind: "notification", Revision: "changed"}, "复制内容已变化，请重新查询")
	if h.called != 0 {
		t.Fatal("window source resolved an unrelated page")
	}
	h.text = ""
	bad(Request{Kind: "notification"}, "原通知已变化")
	bad(Request{Kind: "command-result"}, "命令结果已变化，请重新选择")
	bad(Request{Kind: "cli-usage"}, "复制内容为空")
	h.pageError = fail
	bad(Request{Kind: "hash"}, "refused")
	h.pageError = nil
	h.issue = fail
	for _, kind := range []string{"cli-ai", "cli-usage", "cli-connection", "operation", "hunk-header", "condition", "tag-object"} {
		bad(Request{Kind: kind}, "refused")
	}
	bad(Request{Kind: "thread-number"}, "协作存储不可用")
	bad(Request{Kind: "artifact"}, "Diff/Patch 尚未读取")
	bad(Request{Kind: "diagram"}, "Markdown 文件尚未读取")
	h.issue = nil
	good(Request{Kind: "thread-number", Target: "t"}, "#24", "t")
	bad(Request{Kind: "comment-number"}, "公开编号不可用")
	good(Request{Kind: "artifact"}, "", "p")
	good(Request{Kind: "tag-object", Target: "v"}, "object", "v")
	good(Request{Kind: "tag-target"}, "commit", "v")
	bad(Request{Kind: "tag-target", Target: "gone"}, "复制目标已变化，请重新选择")
	bad(Request{Kind: "submodule-head"}, "子模块尚未读取")
	h.module = &gitread.SubmoduleInfo{Recorded: "old", LocalHead: "new", Path: "d"}
	good(Request{Kind: "submodule-recorded"}, "old", "d")
	good(Request{Kind: "submodule-head"}, "new", "d")
	good(Request{Kind: "condition", Target: "literal"}, "literal", "literal")
	h.file = ""
	bad(Request{Kind: "path"}, "文件路径已变化")
	h.file = "path"
	good(Request{Kind: "path", Target: "path"}, "path", "path")
	bad(Request{Kind: "path", Target: "missing"}, "文件路径已变化")
	if v := good(Request{Kind: "path", Revision: cmdkernel.Key("path")}, "path", "path"); v.Path != "path" {
		t.Fatal(v)
	}
	if v := good(Request{Kind: "hunk-section", Target: "t"}, "meta", "t"); v.Path != "path" || v.Revision != "rev" {
		t.Fatal(v)
	}
	if v := good(Request{Kind: "file-name", Target: "a/b"}, "meta", "a/b"); v.Path != "a/b" {
		t.Fatal(v)
	}
	if v := good(Request{Kind: "file-old-path", Target: "x"}, "meta", "x"); v.Path != "meta" {
		t.Fatal(v)
	}
	h.blame = true
	bad(Request{Kind: "message", Target: "hash"}, "Blame 行尚未读取完整提交信息")
	good(Request{Kind: "message"}, "subject", "hash")
	h.blame = false
	good(Request{Kind: "message", Target: "hash"}, "subject", "hash")
	h.co.Message = ""
	good(Request{Kind: "message"}, "", "hash")
	h.blame = true
	good(Request{Kind: "hash", Target: "hash"}, "hash", "hash")
	if !h.parent {
		t.Fatal("hash may refer to a parent")
	}
	good(Request{Kind: "author-name", Target: "hash"}, "name", "hash")
	if h.parent {
		t.Fatal("parent identity is not loaded")
	}
	h.blame = false
	h.co.SummaryOnly = true
	bad(Request{Kind: "message", Target: "other"}, "复制目标已变化，请重新选择")
	for _, kind := range []string{"message", "author-email", "committer-name", "committer-email"} {
		v, e := Resolve(h, Request{Kind: kind, Revision: "expected"})
		if e != nil || !v.Pending.SummaryOnly || v.Expected != "expected" || v.Text != "" || v.Summary.Key != "" || v.Summary.Target != "hash" || v.Summary.Kind != kind || v.Revision != "hash" {
			t.Fatal(v, e)
		}
	}
	good(Request{Kind: "hash"}, "hash", "hash")
	good(Request{Kind: "short-hash"}, "abc", "hash")
	good(Request{Kind: "author-name"}, "name", "hash")
	h.co = gitread.Commit{}
	bad(Request{Kind: "hash"}, "提交尚未读取或已不在该页面")
	bad(Request{Kind: "unknown"}, "复制内容类型无效")
}
