package theme

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/themeedit"
)

const shared = `{"version":1,"id":"custom:foreign","name":"Shared","base":"gitweb","colors":{"ui.Background":"#102030"}}`

func themeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "theme.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func (h *fakeHost) importing(t *testing.T, path string) {
	t.Helper()
	h.do(t, "import", encoded(t, map[string]any{"path": path}))
}

func TestImportOpensTheFileInTheEditor(t *testing.T) {
	h := newHost()
	h.settings.form = Form{Open: true, Session: 2, Theme: "gitweb"}
	path := themeFile(t, shared)
	e := h.do(t, "import", encoded(t, map[string]any{"path": path}))
	if e.Result.Target.Path != path || EditorFact.In(*e.Result.Target).Open || h.engine.State.Open() || !h.files.slot.Busy {
		t.Error("before it is read", e.Result.Target)
	}
	h.Finish(t)
	h.Failed(t, "", false)
	featuretest.ExpectKinds(t, e, "theme.imported")
	effect := featuretest.Effects(e)[0]
	after := EditorFact.In(effect.After)
	if effect.After.Path != path || after.FilePath != path || after.FileBytes != len(shared) || after.FileKey != fmt.Sprintf("%x", sha256.Sum256([]byte(shared))) || !after.Open || after.EditorKey != cmdkernel.Key(h.engine.State.editor) || after.SettingsVisible || after.SettingsSession != 3 || after.Revision != 1 {
		t.Error("receipt", after)
	}
	if v := h.engine.State.editor; v.Draft.ID != "" || v.Draft.Name != "Shared" || v.Hex != "#102030" || !v.Preview || !v.ReturnSettings || h.settings.form != (Form{false, 3, "gitweb"}) || h.settings.writes != 0 || h.repaints != 1 {
		t.Error("opened", v.Draft.ID, v.Hex, h.settings.form, h.repaints)
	}
	if h.engine.State.reading.Version != 1 || h.engine.State.session != 1 {
		t.Error("the window goes on as before")
	}
	v := e.Result
	if held, ok := h.lastImport(t, path); ok && (held.palettes != nil || held.original.Open || held.path != "") {
		t.Error("an ended command keeps its draft", v.CommandID)
	}
}

// lastImport prepares and ends one more import to see what it keeps.
func (h *fakeHost) lastImport(t *testing.T, path string) (*importer, bool) {
	t.Helper()
	v, err := h.commands().Prepare("theme.import", encoded(t, map[string]any{"path": path}))
	if err != nil {
		t.Fatal(err)
	}
	h.commands().Start(t, "theme.import", v).Kernel.Cancel("canceled", "test")
	held, ok := v.(*importer)
	return held, ok
}

func TestImportThatFailsLeavesTheDraft(t *testing.T) {
	dir := t.TempDir()
	pipe := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{
		"another file": themeFile(t, `{"bad":true}`),
		"another base": themeFile(t, `{"version":1,"name":"X","base":"bad"}`),
		"two themes":   themeFile(t, shared+shared),
		"too large":    themeFile(t, string(bytes.Repeat([]byte("x"), themeedit.MaxFileBytes+1))),
		"one too many": themeFile(t, shared+string(bytes.Repeat([]byte(" "), themeedit.MaxFileBytes+1-len(shared)))),
		"a directory":  dir,
		"a pipe":       pipe,
		"missing":      filepath.Join(dir, "missing"),
	} {
		h := editing(t, "ocean")
		h.do(t, "draft", `{"fields":[{"name":"hex","value":"#12"}]}`)
		before, repaints := h.snapshot(), h.repaints
		h.importing(t, path)
		h.Finish(t)
		if h.Result.Error == nil || h.snapshot() != before || h.repaints != repaints {
			t.Error(name, h.Result.Error)
		}
	}
	h := newHost()
	h.refuses(t, "import", `{"path":"relative.json"}`, "导入路径须为绝对路径")
	h.files.windowless = true
	h.refuses(t, "import", `{"path":"/x"}`, "此命令需要应用窗口")
	h.do(t, "editor", `{}`)
	h.refuses(t, "export", `{}`, "此命令需要应用窗口")
}

func TestImportAsksForAFileWithoutAPath(t *testing.T) {
	h := newHost()
	h.files.choose = func() (string, error) { return themeFile(t, shared), nil }
	h.do(t, "import", `{}`)
	h.Finish(t)
	if h.engine.State.editor.Draft.Name != "Shared" {
		t.Error("read", h.Result.Error)
	}
	for _, answer := range []struct {
		err  error
		want error
	}{{errors.New("dialog failed"), errors.New("dialog failed")}, {nil, context.Canceled}} {
		h := newHost()
		h.files.choose = func() (string, error) { return "", answer.err }
		h.do(t, "import", `{}`)
		h.Finish(t)
		if h.Result.Error == nil || h.Result.Error.Message != answer.want.Error() || h.engine.State.Open() {
			t.Error(answer, h.Result.Error)
		}
	}
}

func TestImportEndsWhenTheEditorChanges(t *testing.T) {
	path := themeFile(t, shared)
	for name, meanwhile := range map[string]func(*testing.T, *fakeHost){
		"canceled": func(t *testing.T, h *fakeHost) { h.do(t, "cancel", `{}`) },
		"reopened": func(t *testing.T, h *fakeHost) {
			h.do(t, "cancel", `{}`)
			h.do(t, "editor", `{"target":"ocean"}`)
		},
		"typed":    func(_ *testing.T, h *fakeHost) { h.engine.State.revision++ },
		"settings": func(_ *testing.T, h *fakeHost) { h.settings.key = "another font" },
		"form":     func(_ *testing.T, h *fakeHost) { h.settings.form.Session++ },
		"run":      func(_ *testing.T, h *fakeHost) { h.run = "next run" },
		"closing":  func(_ *testing.T, h *fakeHost) { h.Closes = true },
	} {
		h := editing(t, "ocean")
		h.importing(t, path)
		publish := h.Next(t)
		meanwhile(t, h)
		before := h.snapshot()
		publish()
		if h.snapshot() != before {
			t.Error("replaced the editor that was", name)
		}
	}
	// Opening another theme gives the file nothing to go to. What another command
	// reads in the same place goes on.
	h := editing(t, "ocean")
	h.importing(t, path)
	h.do(t, "cancel", `{}`)
	if h.files.slot.Busy {
		t.Error("goes on reading for a closed editor")
	}
	h = editing(t, "ocean")
	v, err := h.commands().Prepare("theme.import", encoded(t, map[string]any{"path": path}))
	if err != nil {
		t.Fatal(err)
	}
	other := h.commands().Start(t, "theme.import", v)
	other.Result.CommandID = "repo.browse"
	h.files.slot.Busy, h.files.slot.Command = true, &cmdexec.Task{Execution: other}
	h.do(t, "cancel", `{}`)
	if !h.files.slot.Busy {
		t.Error("stopped the dialog of another command")
	}
}

func TestPreparedImportNeedsItsOwnTurn(t *testing.T) {
	path := themeFile(t, shared)
	for name, meanwhile := range map[string]func(*fakeHost){
		"busy":     func(h *fakeHost) { h.files.slot.Busy = true },
		"another":  func(h *fakeHost) { h.files.slot.Seq++ },
		"closing":  func(h *fakeHost) { h.Closes = true },
		"settings": func(h *fakeHost) { h.settings.chosen = "ocean" },
	} {
		h := newHost()
		v, err := h.commands().Prepare("theme.import", encoded(t, map[string]any{"path": path}))
		if err != nil {
			t.Fatal(err)
		}
		e := h.commands().Start(t, "theme.import", v)
		meanwhile(h)
		if err := v.Apply(h, e); !errors.Is(err, errChanged) || h.Waiting() != 0 {
			t.Error(name, err)
		}
	}
}

func TestExportWritesADraftOrASavedTheme(t *testing.T) {
	h, own := withOwn(t)
	write := func(x feature.Export) string {
		t.Helper()
		var out bytes.Buffer
		if err := x.Write(context.Background(), &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	x, err := prepareExport(h, ExportRequest{Target: own, Path: "/new.json"})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := themeedit.Decode([]byte(write(x)), palettes(h))
	if err != nil || saved.Name != "Own" || saved.Colors["ui.Text"] != "#eeeeee" || x.Destination != "/new.json" || x.Name != "xggit-theme.json" {
		t.Error("saved theme", saved, err)
	}
	if s := x.Summary; s.Kind != "theme" || s.Mode != "definition" || s.Format != "json" || s.Count != 1 || s.Revision != cmdkernel.Key(h.settings.own[own]) {
		t.Error("summary", s)
	}
	h.refuses(t, "export", `{}`, "请先打开主题编辑器")
	h.refuses(t, "export", `{"target":"ocean"}`, "主题不存在")

	h.do(t, "editor", `{"target":"ocean"}`)
	h.do(t, "edit", `{"name":"Draft"}`)
	if x, err = prepareExport(h, ExportRequest{}); err != nil || x.Destination != "" {
		t.Fatal(x, err)
	}
	h.do(t, "edit", `{"name":"Later"}`)
	if draft, err := themeedit.Decode([]byte(write(x)), palettes(h)); err != nil || draft.Name != "Draft" {
		t.Error("draft", draft.Name, err)
	}
	h.do(t, "draft", `{"fields":[{"name":"name","value":""}]}`)
	h.refuses(t, "export", `{}`, "")
}
