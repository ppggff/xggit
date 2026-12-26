package app

import (
	"testing"
	"xggit/internal/cmdexec"
)

func TestFileCacheCommandsTokenAndRestoration(t *testing.T) {
	a, p, wait := readingFixture(t)
	before := a.UIState()
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "other.txt"})
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "README.md"})
	if state := a.UIState(); state.FilePayloadCache.Hits <= before.FilePayloadCache.Hits || state.Token == before.Token {
		t.Fatal("command/query bypassed cache", state.FilePayloadCache)
	}
	oldDiff := p.fileBody.Model()
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "other.txt"})
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "README.md"})
	if p.fileBody.Model() == oldDiff {
		t.Fatal("mutable DiffState shared")
	}
	p.draft = p.draft.WithText("unsubmitted cache draft")
	saved := pageSnapshot(p)
	fresh := &App{prefs: defaults()}
	q := newPage(p.repo, "restored", "history")
	applyPageInputs(q, saved)
	if fresh.UIState().FilePayloadCache.Entries != 0 || fresh.UIState().FilePayloadCache.Hits != 0 || q.draft.Text() != p.draft.Text() {
		t.Fatal("cache restored or draft lost")
	}
}
