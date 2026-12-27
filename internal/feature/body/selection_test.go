package body

import (
	"errors"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/detailread"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

type fixture struct {
	featuretest.Host
	page                   Page
	file                   FilePage
	binding                *gitread.Binding
	handoff, bind, capture error
	selected               string
	ready                  bool
	sent                   int
	before, after          feature.PresentationSummary
	loaded                 int
	reader                 Reader
	edit                   ReaderUpdate
	installed              bool
}

func (h *fixture) commands() featuretest.Commands[Host] {
	return featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
}
func (h *fixture) FilePage(string) FilePage            { return h.file }
func (h *fixture) HandoffFileInput() error             { return h.handoff }
func (h *fixture) BindFile() (*gitread.Binding, error) { return h.binding, h.bind }
func (h *fixture) BeginFile(e *cmdexec.Execution, name string, ready bool) error {
	h.selected, h.ready = name, ready
	return nil
}
func (h *fixture) Place() (string, cmdkernel.Guard) { return "here", h.file.Guard }
func (h *fixture) CaptureBody() error               { return h.capture }
func (h *fixture) ContentAccess() ContentStatus {
	return ContentStatus{State: h.page.State, Busy: h.page.Busy, Preview: h.page.Preview, Path: h.page.Path}
}
func (h *fixture) BodyPage() Page { return h.page }
func (h *fixture) PublishBody(_ *cmdexec.Execution, _ string, before, after feature.PresentationSummary, u Update) bool {
	h.sent++
	h.before, h.after = before, after
	h.page.State = u.State
	if u.Show {
		h.page.Preview = u.Preview
	}
	return true
}
func (h *fixture) LoadMore(n int)                                { h.loaded = n }
func (h *fixture) Reader(ReaderRequest, bool) (Reader, error)    { return h.reader, nil }
func (h *fixture) InstallReader(_ ReaderRequest, u ReaderUpdate) { h.installed = true; h.edit = u }
func fileFixture() *fixture {
	return &fixture{binding: gitread.NewBinding(gitread.Executor{}), file: FilePage{Guard: cmdkernel.Guard{Owner: cmdkernel.Owner{PageID: "tab"}, PageIncarnation: 2}, Choice: Choice{ReadingTarget: readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: "before", New: "after"}}, Selection: 12, Result: "hit"}, Repo: &gitread.Repo{Path: "/repo"}, Known: true, Current: "a", Document: 5, Expansion: 20}}
}

func TestFileAdmissionAndReuse(t *testing.T) {
	h := fileFixture()
	c := h.commands()
	c.Refuses(t, "file.select", `{"path":"a"}`, "明确指定")
	args := `{"page":"tab","path":"b"}`
	h.file.Blocked = "blocked"
	c.Refuses(t, "file.select", args, "blocked")
	h.file.Blocked = ""
	h.file.Known = false
	c.Refuses(t, "file.select", args, "没有此路径")
	h.file.Tree = true
	if err := ValidateFile("../other", true, true); err == nil {
		t.Fatal("parent path admitted")
	}
	h.handoff = errors.New("draft")
	c.Refuses(t, "file.select", args, "draft")
	current := `{"page":"tab","path":"a"}`
	h.bind = errors.New("missing binding")
	c.Run(t, "file.select", current)
	if h.selected != "a" || !h.ready {
		t.Fatalf("same file %+v", h)
	}
	h.file.Busy = true
	c.Refuses(t, "file.select", current, "draft")
	h.file.Busy, h.file.Failed = false, true
	c.Refuses(t, "file.select", current, "draft")
	h.handoff = nil
	v, err := c.Prepare("file.select", args)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Start(h); !errors.Is(err, h.bind) {
		t.Error(err)
	}
	h.bind = nil
	c.Run(t, "file.select", args)
	if h.ready || h.selected != "b" {
		t.Fatal(h.selected, h.ready)
	}
}

func TestFileRequestKeepsIdentityButReleasesServices(t *testing.T) {
	h := fileFixture()
	v, err := prepareSelect(h, SelectRequest{Address: Address{Page: "tab"}, Path: "b"})
	if err != nil {
		t.Fatal(err)
	}
	intent := v.(*Selection)
	start, err := intent.Start(h)
	if err != nil || start.Target.Path != "b" || start.Target.Side != "0:0:" || start.Binding != h.binding {
		t.Fatal(start, err)
	}
	if g := intent.TaskGuard(17); len(g.Requests) != 1 || g.Requests[0].Generation != 17 || g.Requests[0].Lane != "file" {
		t.Fatal(g)
	}
	initial := h.file
	for name, change := range map[string]func(){
		"document": func() { h.file.Document++ }, "selection": func() { h.file.Selection++ },
		"scope": func() { h.file.Scope = "worktree" }, "result": func() { h.file.Result = "elsewhere" }, "mode": func() { h.file.Mode++ },
		"full": func() { h.file.Full = true }, "repository": func() { h.file.Repo = &gitread.Repo{Path: "/different"} },
		"owner": func() { h.file.Guard.PageIncarnation++ },
	} {
		h.file = initial
		change()
		if err := intent.Apply(h, nil); err == nil {
			t.Error("accepted stale " + name)
		}
	}
	h.file = initial
	current, err := intent.CheckSelection(start.Target, h.binding, "a", nil, false, false, true)
	if err == nil || len(current.Effects) != 0 {
		t.Error(current, err)
	}
	result := filecontent.Selected{Selection: detailread.SelectionResult{File: gitread.File{Path: "b"}}, Content: &filecontent.Content{Repo: h.file.Repo, Binding: h.binding, Revision: "after", Path: "b"}}
	p, err := intent.CheckSelection(start.Target, h.binding, "a", &result, true, true, true)
	if err != nil || len(p.Effects) != 1 || p.Effects[0].Before.Path != "a" || p.Effects[0].After.Path != "b" || p.Expansion != 20 {
		t.Fatal(p, err)
	}
	if start.Target.Path != "b" {
		t.Fatal("mutated original")
	}
	for name, alter := range map[string]func(*filecontent.Selected){
		"repo":     func(r *filecontent.Selected) { r.Content.Repo = &gitread.Repo{Path: "/repo"} },
		"revision": func(r *filecontent.Selected) { r.Content.Revision = "before" },
		"source":   func(r *filecontent.Selected) { r.Content.Path = "other" },
		"binding":  func(r *filecontent.Selected) { r.Content.Binding = nil },
		"file":     func(r *filecontent.Selected) { r.Selection.File.Path = "a" },
		"missing":  func(r *filecontent.Selected) { r.Content = nil },
		"tree":     func(r *filecontent.Selected) { r.Selection.Dirs = map[string][]gitread.File{} },
	} {
		r := result
		content := *r.Content
		r.Content = &content
		alter(&r)
		if _, err := intent.CheckSelection(start.Target, h.binding, "a", &r, true, true, false); err == nil {
			t.Error(name)
		}
	}
	for _, flags := range [][2]bool{{false, true}, {true, false}} {
		if _, err := intent.CheckSelection(start.Target, h.binding, "a", &result, flags[0], flags[1], true); err == nil {
			t.Error("task", flags)
		}
	}
	start.Release()
	if intent.repo != nil || intent.h != nil || intent.TaskGuard(3).Owner.PageID != "" {
		t.Fatal("kept an owner")
	}
	if path, ok := intent.Requested(h.file.Choice, h.file.Guard); !ok || path != "b" {
		t.Fatal(path, ok)
	}
	h.file.Guard.PageIncarnation++
	if _, ok := intent.Requested(h.file.Choice, h.file.Guard); ok {
		t.Error("crossed a page lifetime")
	}
}

func TestDocumentAndArtifactSource(t *testing.T) {
	h := fileFixture()
	req := Read{Kind: "artifact", ArtifactKind: "comment-snapshot", SnapshotPatch: "a\nb", FileRequest: detailread.FileRequest{Comparison: h.file.Comparison}}
	got := req.Load(t.Context(), h.file.Repo, filecontent.Reader{})
	if req.Operation() != "generate-artifact" || got.Failure != nil || string(got.Artifact) != "a\nb" || !req.Matches(h.file.Repo, nil, got) {
		t.Fatal(got)
	}
	got.Body.Bytes++
	if req.Matches(h.file.Repo, nil, got) {
		t.Error("wrong byte count")
	}
	req.Kind = "file"
	req.File = gitread.File{Path: "x"}
	req.Side = 1
	got = Result{Body: feature.BodySummary{Kind: "file", Revision: "after", Path: "x", SourceRevision: "before", SourcePath: "x", Status: "ready"},
		Content: &filecontent.Content{Repo: h.file.Repo, Binding: h.binding, Revision: "before", Path: "x"}}
	if req.Operation() != "load-file" || !req.Matches(h.file.Repo, h.binding, got) {
		t.Fatal(got)
	}
	if req.Matches(h.file.Repo, nil, got) {
		t.Fatal("different binding")
	}
	got.Body.SourceRevision = "after"
	if req.Matches(h.file.Repo, h.binding, got) {
		t.Fatal("wrong source")
	}
	got.Body.Status = "failed"
	got.Failure = errors.New("read")
	if !req.Matches(h.file.Repo, h.binding, got) {
		t.Fatal("failure discarded")
	}
	got.Body.Bytes = 1
	if req.Matches(h.file.Repo, h.binding, got) {
		t.Fatal("failure claimed a body")
	}
}

func (h *fixture) FileSelection() SelectionHost { return h }
func (h *fixture) Document() DocumentHost       { return h }
