package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/feature/clipboard"

	"xggit/internal/collaboration"
	"xggit/internal/detailread"
	"xggit/internal/filebodyview"
	"xggit/internal/filecontent"
	"xggit/internal/filereading"
	"xggit/internal/gitread"
	"xggit/internal/stdreader"
)

// The readers of tests that need a document without opening it on a page. A
// test that passes its App shares that App's cache.
func readFile(ctx context.Context, r *gitread.Repo, comp gitread.Comparison, mode, side int, scope string, f gitread.File, preview ...*App) (*filecontent.Content, error) {
	return readFileLimit(ctx, r, comp, mode, side, scope, f, gitread.MaxBlob, preview...)
}

func readFileLimit(ctx context.Context, r *gitread.Repo, comp gitread.Comparison, mode, side int, scope string, f gitread.File, limit int, preview ...*App) (*filecontent.Content, error) {
	return readFilePolicy(ctx, r, comp, mode, side, scope, f, limit, false, preview...)
}

func readFilePolicy(ctx context.Context, r *gitread.Repo, comp gitread.Comparison, mode, side int, scope string, f gitread.File, limit int, strict bool, preview ...*App) (*filecontent.Content, error) {
	reader := filecontent.Reader{Cache: &filecontent.Cache{}, BlockKey: clipboard.TextKey}
	if len(preview) > 0 && preview[0] != nil {
		reader = preview[0].fileReader()
	}
	return reader.Read(ctx, r, detailread.FileRequest{Comparison: comp, Mode: mode, Side: side, Scope: scope, File: f, Limit: limit, Strict: strict})
}

func parsedMarkdownTOC(source string) *markdownTOC {
	return newMarkdownTOC(filecontent.NewOutline(source, clipboard.TextKey))
}

// changedFile opens a page on a file whose lines 10 and 30 of 40 were changed
// and whose line 20 was removed.
func changedFile(t *testing.T) (*App, *page, *filecontent.Content) {
	t.Helper()
	a, p, _ := readingFixture(t)
	lines := make([]string, 40)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d\n", i+1)
	}
	path := filepath.Join(p.repo.Path, "other.txt")
	commit := func(message string) string {
		t.Helper()
		if err := os.WriteFile(path, []byte(strings.Join(lines, "")), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("git", "-C", p.repo.Path, "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-am", message).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		out, err := exec.Command("git", "-C", p.repo.Path, "rev-parse", "HEAD").Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	old := commit("before")
	lines[9], lines[19], lines[29] = "ten\n", "", "thirty\n"
	p.installPageState(p.WithComparison(gitread.Comparison{Old: old, New: commit("after")}))
	f := gitread.File{Path: "other.txt", Status: "M"}
	v, err := readFile(context.Background(), p.repo, p.Comparison(), 0, 0, "", f)
	if err != nil {
		t.Fatal(err)
	}
	installFileIdentity(p, f)
	return a, p, v
}

// caretLine is the text of the line that has the caret.
func caretLine(t *testing.T, p *page, side string) string {
	t.Helper()
	text, err := p.fileBody.Model().Text(side)
	if err != nil {
		t.Fatal(err)
	}
	r := p.fileBody.Reading()
	pose := map[string]stdreader.ReadingState{"source": r.Code, "old": r.Diff.Sides[0], "new": r.Diff.Sides[1]}[side]
	if len(pose.Selections) != 1 {
		return ""
	}
	at := pose.Selections[0].Head
	line, _, _ := strings.Cut(text[strings.LastIndex(text[:at], "\n")+1:], "\n")
	return line
}

func single(p *page, side int) {
	target := p.ReadingTarget()
	target.SinglePath, target.Side = "other.txt", side
	p.installPageState(p.WithTarget(target))
}

func TestInstalledFileStartsWhereItWasAskedFor(t *testing.T) {
	for name, c := range map[string]struct {
		prepare func(*page)
		check   func(*page) bool
	}{
		"plain": {func(p *page) {}, func(p *page) bool {
			return !p.fileBody.Reading().Diff.OldActive && p.bodyViewport.Delivery().Kind == ""
		}},
		"one old file": {func(p *page) { single(p, 1) }, func(p *page) bool { return p.fileBody.Reading().Diff.OldActive }},
		"one new file": {func(p *page) { single(p, 0) }, func(p *page) bool { return !p.fileBody.Reading().Diff.OldActive }},
		"old side":     {func(p *page) { p.installPageState(p.WithSide(1)) }, func(p *page) bool { return !p.fileBody.Reading().Diff.OldActive }},
		"whole file":   {func(p *page) { p.fileBody = p.fileBody.WithContext("full", p.fileBody.Full()) }, func(p *page) bool { return p.fileBody.Reading().Diff.ExpandUnchanged }},
		"source line": {func(p *page) { p.notes = p.notes.WithLine(25) }, func(p *page) bool {
			return p.notes.Line() == 0 && caretLine(t, p, "source") == "line 26" && p.bodyViewport.Delivery() == filebodyview.Delivery{Kind: "reveal", Version: p.bodyViewport.Version()}
		}},
		"old comment": {func(p *page) {
			p.notes = p.notes.WithComment(&collaboration.Anchor{Path: "other.txt", Side: "old", Line: 20})
		}, func(p *page) bool {
			return p.notes.Comment() == nil && caretLine(t, p, "old") == "line 20" && p.fileBody.Reading().Diff.OldActive && p.bodyViewport.Delivery() == filebodyview.Delivery{Kind: "reveal", Version: p.bodyViewport.Version()}
		}},
		"comment on the last old line": {func(p *page) {
			p.notes = p.notes.WithComment(&collaboration.Anchor{Path: "other.txt", Side: "old", Line: 40})
		}, func(p *page) bool {
			return caretLine(t, p, "old") == "line 40"
		}},
		"new comment": {func(p *page) {
			p.notes = p.notes.WithComment(&collaboration.Anchor{Path: "other.txt", Side: "new", Line: 29})
		}, func(p *page) bool {
			return p.notes.Comment() == nil && caretLine(t, p, "new") == "thirty" && !p.fileBody.Reading().Diff.OldActive
		}},
		"comment of another file": {func(p *page) {
			p.notes = p.notes.WithComment(&collaboration.Anchor{Path: "README.md", Side: "old", Line: 20})
		}, func(p *page) bool {
			return p.notes.Comment() != nil && p.bodyViewport.Delivery().Kind == ""
		}},
	} {
		t.Run(name, func(t *testing.T) {
			a, p, v := changedFile(t)
			c.prepare(p)
			p.bodyViewport = p.bodyViewport.Place(true)
			version := p.bodyViewport.Version()
			a.installFileContent(p, v)
			if !c.check(p) || (p.bodyViewport.Delivery().Kind != "") != (p.bodyViewport.Version() == version+1) {
				t.Errorf("%+v %+v %+v", p.fileBody.Reading(), p.bodyViewport.Delivery(), p.notes.Comment())
			}
			if p.File().Stats == nil || p.File().Stats.Added != 2 || p.File().Stats.Deleted != 3 {
				t.Error("the lines are not counted", p.File().Stats)
			}
		})
	}
}

func TestInstalledNoticeReplacesTheFormerDocument(t *testing.T) {
	a, p, v := changedFile(t)
	a.installFileContent(p, v)
	model, module := &filereading.Model{}, &gitread.SubmoduleInfo{Path: "module"}
	a.installFileContent(p, &filecontent.Content{NoticeOnly: true, Model: model, Module: module, Message: "large", Large: true, FileSize: 3, DiffSize: 4, Revision: "r", Path: "p"})
	if p.fileBody.Model() != model || p.fileBody.Module() == nil || *p.fileBody.Module() != *module || p.Preview() != 1 || p.info.Notice() != "large" || !p.fileBody.Large() || p.fileBody.Size() != 3 || p.fileBody.DiffSize() != 4 || p.SourceRevision() != "r" || p.SourcePath() != "p" {
		t.Error(p.fileBody.Model() != model, p.fileBody.Module(), p.Preview(), p.info.Notice(), p.fileBody.Large(), p.fileBody.Size(), p.fileBody.DiffSize())
	}
}
