package app

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"xggit/internal/colors"
	"xggit/internal/gitread"
	"xggit/internal/previewresource"

	"github.com/egoist/mygo/ui"
)

func TestMarkdownImagesStayBoundToRevisionAndIndex(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.test", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.test")
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(args, e, string(b))
		}
	}
	git("init", "-q")
	os.MkdirAll(filepath.Join(dir, "assets"), 0700)
	file := filepath.Join(dir, "assets", "image space.png")
	writeImage := func(width int) {
		img := image.NewRGBA(image.Rect(0, 0, width, 2))
		img.Set(0, 0, color.RGBA{R: 255, A: 255})
		f, e := os.Create(file)
		if e != nil {
			t.Fatal(e)
		}
		if e = png.Encode(f, img); e != nil {
			t.Fatal(e)
		}
		f.Close()
	}
	writeImage(3)
	git("add", ".")
	git("commit", "-qm", "old")
	r, e := gitread.Open(context.Background(), dir)
	if e != nil {
		t.Fatal(e)
	}
	a := &App{}
	options := func(revision string) previewresource.Client {
		p := newPage(r, "Markdown", "history")
		setBodySourceFixture(p, textCode("docs/readme.md", nil))
		a.installMarkdownRead(p, r, revision, "docs/readme.md", gitread.NewBinding(gitread.Executor{}))
		p.previewResources.Start()
		t.Cleanup(func() { stopPreviewResources(p) })
		return p.previewResources.Client()
	}
	old := options(r.Head)
	writeImage(5)
	git("add", ".")
	staged := options("INDEX")
	writeImage(7)
	work := options("WORKTREE")
	for _, entry := range []struct {
		load  func(string) (ui.ImageSource, error)
		width int
	}{{old.LoadImage, 3}, {staged.LoadImage, 5}, {work.LoadImage, 7}} {
		src, e := entry.load("/assets/image%20space.png?raw=1#image")
		if e != nil {
			t.Fatal(e)
		}
		w, h := src.(*ui.Bitmap).Size()
		if w != entry.width || h != 2 {
			t.Fatal("wrong revision image", w, h)
		}
	}
	before, _ := os.ReadFile(file)
	if _, e = old.LoadImage("https://example.test/image.png"); e == nil {
		t.Fatal("external image loaded")
	}
	after, _ := os.ReadFile(file)
	if !bytes.Equal(before, after) {
		t.Fatal("preview wrote file")
	}
}

// Component-internal success rendering is covered in markdownui; this test
// verifies the real command-backed copy and mode through the isolated UI.
func TestMermaidPreviewSourceCopyAndErrorFallback(t *testing.T) {
	const code = "graph TD\n A --> B\n"
	a, _, p := operationFixture(t)
	p.installPageState(p.WithPath("README.md"))
	p.fileBody = p.fileBody.WithRaw([]byte("```mermaid\n" + code + "```"))
	p.fileBody = p.fileBody.WithOutline(parsedMarkdownTOC(p.fileBody.Text()))
	p.installPageState(p.WithPreview(2))
	installMarkdownViewFixture(p)
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(colors.Theme("gitweb")); a.markdownPreview(c, p) }, 600, 400)
	if err := tt.Click("复制图表源码"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != code {
		t.Fatal("copy lost source")
	}
	if !tt.HasText("图表无法渲染，已显示源码") {
		t.Fatal("error fallback absent")
	}
	if err := tt.Click("源码"); err != nil {
		t.Fatal(err)
	}
	if markdownUIState(p).Diagrams[0].Mode != "source" {
		t.Fatal("source toggle failed")
	}
}
