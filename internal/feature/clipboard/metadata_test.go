package clipboard

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
	"xggit/internal/gitread"
)

type firstDigit struct{}

func (firstDigit) Short(id string) string { return id[:1] }

func TestCopyRejectsMissingRowsAndObsoleteContent(t *testing.T) {
	c := gitread.Commit{OID: "now", Parents: []string{"parent"}}
	rows := []gitread.Commit{{OID: "other"}, {OID: "first"}}
	elsewhere := func(id string) gitread.Commit {
		if id == "side" {
			return gitread.Commit{OID: id}
		}
		return gitread.Commit{}
	}
	for _, v := range []struct {
		target string
		parent bool
		want   string
	}{
		{"", false, "now"}, {"now", true, "now"}, {"first", true, "first"}, {"side", false, "side"}, {"parent", false, ""}, {"parent", true, "parent"}, {"gone", true, ""},
	} {
		if got := Commit(c, slices.All(rows), elsewhere, v.target, v.parent); got.OID != v.want {
			t.Fatal(v, got)
		}
	}
	blame := []gitread.BlameLine{{OID: "x"}, {OID: "old", Author: "a", Email: "a@test", Committer: "b", CommitterEmail: "b@test"}}
	co := Blame(slices.Values(blame), "old")
	for k, want := range map[string]string{"hash": "old", "short-hash": "o", "message": "", "author-name": "a", "author-email": "a@test", "committer-name": "b", "committer-email": "b@test", "other": ""} {
		d := Describe(k)
		if k == "other" {
			if d.format != nil || d.Source != unknown {
				t.Fatal("unknown format acquired a projection")
			}
			continue
		}
		if got := d.format.text(commitValue{co, firstDigit{}}); got != want {
			t.Fatal(k, got)
		}
	}
	if Blame(slices.Values(blame), "none").OID != "" {
		t.Fatal("picked another line")
	}
	h := &source{file: "path", text: "# Title\n\n```mermaid\ngraph LR\n```\n"}
	for _, target := range []string{"0", "-1", "800", "no"} {
		if _, e := Resolve(h, Request{Kind: "diagram", Target: target}); e == nil {
			t.Fatal(target)
		}
	}
	raw := ""
	for i := 1; i < 6; i++ {
		v, e := Resolve(h, Request{Kind: "diagram", Target: strconv.Itoa(i)})
		if e != nil {
			continue
		}
		if v.Revision != "rev" || v.Path != "path" || !strings.Contains(v.Text, "graph LR") {
			t.Fatal(v)
		}
		raw = strconv.Itoa(i)
	}
	if _, e := block(h.text, "NaN", false); e == nil || e.Error() != "请选择图表源码块" {
		t.Fatal(e)
	}
	if raw == "" {
		t.Fatal("missing diagram")
	}
	h.text = strings.ReplaceAll(h.text, "mermaid", "text")
	if _, e := Resolve(h, Request{Kind: "diagram", Target: raw}); e == nil {
		t.Fatal("diagram accepted an ordinary block")
	}
	if _, e := Resolve(h, Request{Kind: "markdown-code", Target: raw}); e != nil {
		t.Fatal(e)
	}
	h.text = "# Title\n\n```text\n```\n"
	if _, e := Resolve(h, Request{Kind: "markdown-code", Target: raw}); e != nil {
		t.Fatal(e)
	}
	if _, e := block("# Topic\n\nbody\n\nline", "1", false); e == nil {
		t.Fatal("body is not a code block")
	}
	h.text = "# Title\n\n```mermaid\ngraph LR\n```\n"
	for _, src := range []string{strings.ReplaceAll(h.text, "mermaid", "text"), strings.TrimSuffix(h.text, "```\n"), "# Title\n\nParagraph\n"} {
		if _, e := block(src, raw, true); e == nil {
			t.Fatal(src)
		}
	}
	if v, e := block(strings.ReplaceAll(h.text, "mermaid", "text"), raw, false); e != nil || !strings.Contains(v, "graph LR") {
		t.Fatal(v, e)
	}
}
func TestCopyTargetsOnlyDescribeVisibleMetadata(t *testing.T) {
	repo := &gitread.Repo{Path: "/test"}
	full := Paths("a/b", "old", false, repo)
	if len(full) != 4 || full[0].Text != "b" || full[0].Label != "复制文件名" || full[2].Text != "/test/a/b" || full[3].Text != "old" {
		t.Fatal(full)
	}
	check := func(v []Option) {
		t.Helper()
		if len(v) != 2 || v[0].Label != "复制名称" {
			t.Fatal(v)
		}
	}
	check(Paths("a", "a", true, nil))
	check(Paths("../b", "", true, repo))
	repo.Bare = true
	check(Paths("a", "", true, repo))
	repo.Bare = false
	repo.Endpoint.Host = "remote"
	check(Paths("a", "", true, repo))
	if _, e := Metadata("worktree-path", "missing", nil, nil, nil, nil); e == nil {
		t.Fatal("nil repo")
	}
	if v := Headers("missing", []string{"unparsed"}); len(v) != 1 {
		t.Fatal(v)
	}
	headers := Headers("document", []string{"@@ -2 +3 @@ hello", "@@ -7 +8 @@", "@@ -1 +2 @@ "})
	if len(headers) != 4 || headers[1].Text != "hello" || headers[0].Target != headers[1].Target || headers[0].Target == headers[2].Target || Headers("other", []string{headers[0].Text})[0].Target == headers[0].Target {
		t.Fatal(headers)
	}
	refs := []gitread.Ref{{Name: "refs/heads/x"}, {Name: "refs/heads/main"}}
	work := []gitread.Worktree{{Path: "/one"}, {Path: "/two"}}
	for _, v := range []struct{ kind, target, want string }{
		{"file-name", "a/b", "b"}, {"file-absolute", "a/b", "/test/a/b"}, {"ref-full", "refs/heads/main", "refs/heads/main"}, {"ref-name", "refs/heads/main", "main"}, {"worktree-path", "/test", "/test"}, {"worktree-path", "/two", "/two"},
		{"ref-name", "gone", ""}, {"file-name", "old", ""}, {"worktree-path", "gone", ""}, {"invalid", "a/b", ""},
	} {
		text, err := Metadata(v.kind, v.target, full, repo, refs, work)
		if text != v.want || (err != nil) != (v.want == "") {
			t.Fatal(v, text, err)
		}
	}
	items := Targets(append(full, make([]Option, 150)...))
	if len(items) != 128 || items[0].Kind != "file-name" || items[0].Target != "a/b" || items[0].Revision != cmdkernel.Key("b") || Targets(nil) == nil {
		t.Fatal("targets", len(items))
	}
	for _, k := range []string{"file-old-path", "ref-name", "worktree-path", "hunk-section"} {
		if !MetadataKind(k) || !FormField("target", map[string]string{"kind": k}) {
			t.Fatal(k)
		}
	}
	for _, k := range []string{"command-result", "operation", "notification", "cli-connection", "cli-ai", "cli-usage"} {
		if NeedsPage("", "page", k) || NeedsPage("", "", k) {
			t.Fatal(k)
		}
	}
	if !NeedsPage("", "page", "hash") || !NeedsPage("", "", "hash") || NeedsPage("", "message-panel", "hash") {
		t.Fatal("page binding")
	}
	for _, k := range []string{"diagram", "markdown-code", "condition", "operation", "command-result", "hash", "short-hash", "message", "author-name", "committer-email"} {
		if !FormField("target", map[string]string{"kind": k}) {
			t.Fatal(k)
		}
	}
	for _, field := range []string{"repository", "page"} {
		if !FormField(field, map[string]string{"kind": "path"}) || FormField(field, map[string]string{"scope": "message-panel"}) {
			t.Fatal(field)
		}
		for _, k := range []string{"notification", "command-result", "operation"} {
			if FormField(field, map[string]string{"kind": k}) {
				t.Fatal(k)
			}
		}
	}
	if FormField("target", map[string]string{"kind": "artifact"}) || FormField("scope", map[string]string{"kind": "notification"}) || !FormField("kind", nil) || !FormField("target", map[string]string{"kind": "notification"}) {
		t.Fatal("field visibility")
	}
}
func TestCopyDeclarationOwnsTargetsAndDependentFields(t *testing.T) {
	names := kindNames()
	seen := map[string]bool{}
	for _, id := range names {
		d := Describe(id)
		if id == "" || seen[id] || d.Source == unknown || d.Kind != id {
			t.Fatal("ambiguous kind", id)
		}
		seen[id] = true
		if (d.Source == commit) != (d.format != nil) || d.format != nil && (d.format.text == nil || d.format.input < parentID || d.format.input > fullMessage) {
			t.Fatal("invalid commit projection", id)
		}
		v := map[string]string{"kind": id, "scope": "page"}
		if FormField("repository", v) != NeedsPage("", "page", id) || FormField("page", v) != NeedsPage("", "page", id) {
			t.Error("page policy", id)
		}
		if FormField("scope", v) != (id == "hash" || id == "message") {
			t.Error("message scope", id)
		}
		if (d.Source == PublicNumber) != (d.NumberKind != "") || d.NumberKind != "" && (!FormField("target", v) || d.NumberKind+"-number" != id) {
			t.Error("number selector", id)
		}
	}
	names[0] = "mutated"
	if kindNames()[0] != "hash" {
		t.Fatal("shared enum")
	}
	change := func(from, to string, explicit bool) map[string]string {
		old := map[string]string{"scope": "message-panel", "kind": from, "target": "old"}
		v := map[string]string{"scope": "message-panel", "kind": to, "target": "old"}
		if explicit {
			v["target"] = "new"
		}
		AdjustFields(old, v, map[string]bool{"kind": true, "target": explicit})
		if old["target"] != "old" {
			t.Fatal("changed the prior form")
		}
		return v
	}
	if v := change("hash", "todo-number", false); v["target"] != "" || v["scope"] != "page" {
		t.Fatal(v)
	}
	if v := change("hash", "message", false); v["target"] != "old" || v["scope"] != "message-panel" {
		t.Fatal(v)
	}
	if v := change("todo-number", "comment-number", true); v["target"] != "new" {
		t.Fatal(v)
	}
}

func TestBindingSourcesFollowCopySelection(t *testing.T) {
	for kind, want := range map[string]commandschema.Outputs{
		"hash": commandschema.Commit, "path": commandschema.Path, "operation": commandschema.ActionID,
		"command-result": commandschema.RequestID, "unknown": 0, "todo-number": 0,
	} {
		v, _ := json.Marshal(kind)
		if got := copySources("target", map[string]json.RawMessage{"kind": v}, commandschema.AllOutputs); got != want {
			t.Fatal(kind, got)
		}
	}
	if copySources("target", nil, commandschema.Commit) != commandschema.Commit {
		t.Fatal("pending kind")
	}
}
