package app

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"xggit/internal/cmdkernel"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestCopyMetadataCommandsPreservePageAndRejectUnavailable(t *testing.T) {
	a, p, tt := clipboardFixture(t)
	s := a.current()
	name := "src/中文 space.go"
	p.files = p.files.WithFiles(append(slices.Clone(p.files.Files()), gitread.File{Path: name, OldPath: "old name.go", Status: "R"}), false)
	s.refs = append(s.refs, gitread.Ref{Name: "refs/heads/feature/中文", Kind: "branch", OID: p.CommitID()})
	before := capturePage(p)
	for _, test := range []struct{ kind, target, want string }{
		{"file-name", name, "中文 space.go"}, {"file-path", name, name}, {"file-old-path", name, "old name.go"},
		{"file-absolute", name, filepath.Join(p.repo.Path, name)}, {"file-name", "src", "src"},
		{"ref-name", "refs/heads/feature/中文", "feature/中文"}, {"ref-full", "refs/heads/feature/中文", "refs/heads/feature/中文"},
		{"worktree-path", p.repo.Path, p.repo.Path},
	} {
		result := copyRun(t, a, copyExample{Kind: test.kind, Target: test.target, Revision: cmdkernel.Key(test.want)})
		fact := presentationFacts(result, "clipboard.written")[0].After
		wantPath := ""
		if strings.HasPrefix(test.kind, "file-") {
			wantPath = test.target
			if test.kind == "file-old-path" {
				wantPath = test.want
			}
		}
		if fact.Path != wantPath || fact.Revision != "" {
			t.Fatal("copied target metadata refers to current file", test, fact)
		}
		if tt.Clipboard() != test.want {
			t.Fatal(test, tt.Clipboard())
		}
	}
	if !reflect.DeepEqual(before, capturePage(p)) {
		t.Fatal("copy changed page, drafts, or reading")
	}
	for _, args := range []copyExample{{Kind: "file-path", Target: "missing"}, {Kind: "file-path", Target: name, Revision: "stale"}, {Kind: "ref-full", Target: "refs/heads/gone"}, {Kind: "hunk-header", Target: "gone"}} {
		old := tt.Clipboard()
		r := a.ExecuteUICommand(a.pageCommandRequest("clipboard.copy", string(cmdexec.EncodeArgs(args))))
		if r.Status != "rejected" || tt.Clipboard() != old {
			t.Fatal(args, r)
		}
	}
	p.repo.Endpoint.Host = "example.invalid"
	if _, err := a.copyMetadata(s, p, "file-absolute", name); err == nil {
		t.Fatal("SSH path presented as local")
	}
	if _, err := a.copyMetadata(s, p, "file-path", name); err != nil {
		t.Fatal(err)
	}
}

func TestCopyFileTreeMenusTargetRowAndKeepOriginalNavigation(t *testing.T) {
	a, p, _ := clipboardFixture(t)
	p.files = p.files.WithFiles(append(p.files.Files(), gitread.File{Path: "sub/other.go", Status: "A"}), p.Mode() == 1)
	p.files = p.files.Arranged(p.Mode() == 1, true)
	p.files = p.files.Opening("sub")
	tt := ui.NewTester(func(c *ui.Context) { a.bindClipboard(c); a.filesView(c, p) }, 650, 450)
	before := capturePage(p)
	if err := tt.RightClick("other.go"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if !slices.Contains(tt.Menu(), "文件历史") || !slices.Contains(tt.Menu(), "复制文件名") {
		t.Fatal(tt.Menu())
	}
	if err := tt.ChooseMenuItem("复制文件名"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != "other.go" || p.CurrentPath() != before.CurrentPath || p.fileJob.Busy {
		t.Fatal("copy navigated", tt.Clipboard(), p.CurrentPath())
	}
	if err := tt.RightClick("sub"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("复制仓库相对路径"); err != nil {
		t.Fatal(err, tt.Menu())
	}
	if tt.Clipboard() != "sub" {
		t.Fatal(tt.Clipboard())
	}
	if !reflect.DeepEqual(before.Inputs, capturePage(p).Inputs) {
		t.Fatal("draft changed")
	}
}

func TestCopyHunkCommandsSelectionAndExpansionBothLayouts(t *testing.T) {
	for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
		t.Run(string(rune('0'+layout)), func(t *testing.T) {
			a, p := dynamicFixture(t, layout)
			tt := ui.NewTester(func(c *ui.Context) { a.bindClipboard(c); a.fileView(c, a.current(), p) }, 1100, 600)
			values := a.copyHeaderValues(p)
			var header, section copyValue
			for _, v := range values {
				if header.Text == "" && v.Kind == "hunk-header" {
					header = v
				}
				if section.Text == "" && v.Kind == "hunk-section" {
					section = v
				}
			}
			if !strings.Contains(section.Text, "first") {
				t.Fatal(values)
			}
			if err := tt.RightClick(header.Text); err != nil {
				t.Fatal(err, tt.Texts())
			}
			if !slices.Contains(tt.Menu(), "Copy") || !slices.Contains(tt.Menu(), "Select All") {
				t.Fatal("native edit items lost", tt.Menu())
			}
			if err := tt.ChooseMenuItem("复制函数上下文"); err != nil {
				t.Fatal(err, tt.Menu())
			}
			if tt.Clipboard() != section.Text {
				t.Fatal(tt.Clipboard(), section)
			}
			if err := tt.Click(header.Text); err != nil {
				t.Fatal(err)
			}
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Key(ui.Cmd, ui.KeyC)
			if tt.Clipboard() != header.Text {
				t.Fatal("selection copy", tt.Clipboard(), header.Text)
			}
			if err := tt.Click("展开上方 20 行"); err != nil {
				t.Fatal(err)
			}
			if _, err := a.copyMetadata(a.current(), p, "hunk-header", header.Target); err == nil {
				t.Fatal("expanded stale header still valid")
			}
			if a.error != "" {
				t.Fatal(a.error)
			}
		})
	}
}

func TestCopyPathNativeSelectionPreservesMenusAndDocumentIdentity(t *testing.T) {
	a, p, _ := clipboardFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.fileView(c, a.current(), p) }, 1000, 500)
	if err := tt.Click(p.CurrentPath()); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != p.CurrentPath() {
		t.Fatal(tt.Clipboard(), p.CurrentPath())
	}
	if err := tt.RightClick(p.CurrentPath()); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("复制文件名"); err != nil {
		t.Fatal(err, tt.Menu())
	}
	if tt.Clipboard() != filepath.Base(p.CurrentPath()) {
		t.Fatal(tt.Clipboard())
	}
	for _, target := range a.copyTargets(p) {
		if target.Revision == "" {
			t.Fatal("missing query key")
		}
	}
}

func TestCopyHunkTakesFocusFromDraftInput(t *testing.T) {
	a, p := dynamicFixture(t, editor.DiffSplit)
	draft := "unsubmitted draft"
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			ui.TextInput(c, &draft).Label("Draft")
			a.bindClipboard(c)
			a.fileView(c, a.current(), p)
		})
	}, 1100, 600)
	if err := tt.Click("Draft"); err != nil {
		t.Fatal(err)
	}
	var header string
	for _, v := range a.copyHeaderValues(p) {
		if v.Kind == "hunk-header" {
			header = v.Text
			break
		}
	}
	if err := tt.Click(header); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != header {
		t.Fatal("previous input kept focus", tt.Clipboard(), header)
	}
	if draft != "unsubmitted draft" {
		t.Fatal(draft)
	}
}

func TestCopyTargetsDiscoveryDoesNotChangeUIModelToken(t *testing.T) {
	a, p, _ := clipboardFixture(t)
	short := a.observeUIState(false)
	full := a.UIState()
	again := a.observeUIState(false)
	if short.Token != full.Token || full.Token != again.Token {
		t.Fatal("copy discovery changed token", short.Token, full.Token, again.Token)
	}
	found := false
	for _, repo := range full.Repositories {
		for _, page := range repo.Pages {
			if page.ID == p.ID() && len(page.CopyTargets) > 0 {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("copy targets missing")
	}
	for _, repo := range short.Repositories {
		for _, page := range repo.Pages {
			if len(page.CopyTargets) != 0 {
				t.Fatal("hot observation builds targets")
			}
		}
	}
}
