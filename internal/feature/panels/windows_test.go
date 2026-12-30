package panels

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

func TestPanelCommandsChooseTheirOwnDismissals(t *testing.T) {
	commands := map[string]feature.Command[Host]{}
	for _, c := range Feature().Commands {
		commands[c.Definition().ID] = c
	}
	for _, tt := range []struct {
		id, panel, section, via string
		close                   []string
	}{
		{"settings.open", "settings", "settings", "", []string{"commands"}},
		{"diagnostics.settings", "settings", "settings", "diagnostics.settings", []string{"commands", "diagnostics"}},
		{"operations.open", "operations", "", "", []string{"commands"}},
		{"diagnostics.operations", "operations", "", "diagnostics.operations", []string{"commands", "diagnostics"}},
		{"repo.ssh.dialog", "ssh", "", "", []string{"commands"}},
		{"app.updates", "updates", "", "", []string{"commands", "activity"}},
		{"app.about", "about", "", "", nil},
	} {
		h := &host{}
		if _, e := commands[tt.id].Prepare(h, nil); e != nil {
			t.Fatal(tt.id, e)
		}
		v := h.opening
		if v.Panel() != tt.panel || v.Section() != tt.section || v.Diagnostic() != tt.via || !reflect.DeepEqual(v.Dismiss(), tt.close) {
			t.Fatal(tt.id, v, v.Dismiss())
		}
		if close := v.Dismiss(); len(close) > 0 {
			close[0] = "changed"
			if !reflect.DeepEqual(v.Dismiss(), tt.close) {
				t.Fatal("shared close list")
			}
		}
	}
	h := &host{program: true}
	if settingsUnavailable(h, feature.Question{}) == "" {
		t.Fatal("active probe")
	}
	h.program = false
	h.settings = true
	if settingsUnavailable(h, feature.Question{}) != "" {
		t.Fatal("wrong probe")
	}
	if _, e := settings(h, SettingsRequest{Target: "bad"}); e == nil || e.Error() != "请等待设置探测完成" {
		t.Fatal(e)
	}
	h.settings = false
	if _, e := settings(h, SettingsRequest{Target: "bad"}); e == nil || e.Error() != "未知管理分类" {
		t.Fatal(e)
	}
	for _, id := range []string{"settings", "drafts"} {
		if _, e := settings(h, SettingsRequest{Target: id}); e != nil || h.opening.Section() != id {
			t.Fatal(e)
		}
	}
	if _, e := commands["panel.close"].Prepare(h, json.RawMessage(`{"panel":"about","projectionToken":"old"}`)); e != nil || h.closed.Panel != "about" || h.closed.ProjectionToken != "old" {
		t.Fatal(e, h.closed)
	}
}
func TestPanelFactsComeFromTheCurrentWindow(t *testing.T) {
	base := feature.PanelSummary{Session: 3, SettingsSession: 8, ProbeGeneration: 11, Key: "old", Bytes: 42}
	for _, name := range []string{"commands", "operations", "updates", "about", "ssh", "message", "activity", "command-library", "settings", "navigator", "export-notice", "notification"} {
		op := OpenState{Panel: name, Section: "drafts", SSHKey: "ssh"}
		visible := op.Shown(base)
		again := op.Shown(visible)
		if !visible.Visible || visible != again || base.Visible || base.Session != 3 {
			t.Fatal(name, visible)
		}
		session := uint64(3)
		if slices.Contains([]string{"commands", "operations", "updates", "about", "ssh"}, name) {
			session++
		}
		if name != "settings" && visible.Mode != "" {
			t.Fatal("settings leaked", name, visible)
		}
		if visible.Session != session || name == "settings" && visible.Mode != "drafts" || name == "ssh" && visible.Key != "ssh" || name != "ssh" && visible.Key != "old" {
			t.Fatal(name, visible)
		}
		closed := CloseRequest{Panel: name}.Closed(visible, "closed")
		if slices.Contains([]string{"commands", "operations", "updates", "about", "ssh", "message", "activity", "command-library"}, name) {
			session++
		}
		if closed.Visible || closed.Session != session || closed != (CloseRequest{Panel: name}).Closed(closed, "another") {
			t.Fatal(name, closed)
		}
		switch name {
		case "settings":
			if closed.SettingsSession != 9 || closed.ProbeGeneration != 11 {
				t.Fatal(closed)
			}
		case "notification":
			if closed.Key != "" {
				t.Fatal(closed)
			}
		case "export-notice":
			if closed.Bytes != 0 || closed.Key != cmdkernel.Key("") {
				t.Fatal(closed)
			}
		case "ssh":
			if closed.Key != "closed" {
				t.Fatal(closed)
			}
		}
	}
	if got := (OpenState{Panel: "settings", SettingsKey: "filled"}).Shown(base); got.Key != "filled" || got.SettingsSession != 9 {
		t.Fatal(got)
	}
	hidden := base
	hidden.ProbeRunning = true
	if got := (CloseRequest{Panel: "settings"}).Closed(hidden, ""); got.SettingsSession != 9 || got.ProbeRunning || got.ProbeGeneration != 12 {
		t.Fatal(got)
	}
	form := feature.PanelSummary{CommandID: "x", Session: 30, Key: "prefill", Fields: 2, Bytes: 17}
	op := OpenState{Panel: "commands", Form: &form}
	if got := op.Shown(base); got.CommandID != "x" || got.Key != "prefill" || got.Fields != 2 || got.Bytes != 17 ||
		got.Session != base.Session+1 || got != op.Shown(got) || !got.Visible || form.Visible || form.Session != 30 {
		t.Fatal(got)
	}
}
func TestDraftAndManagementDoNotLoseUnrelatedFields(t *testing.T) {
	h := &host{}
	for _, r := range []DraftRequest{
		{Target: "none"}, {Target: "local"}, {Target: "local", Fields: []cmdexec.FormField{{Name: "host"}}},
		{Target: "local", Fields: []cmdexec.FormField{{Name: "path"}}, ProjectionToken: "stale"},
		{Target: "local", Fields: []cmdexec.FormField{{Name: "path"}, {Name: "host"}}},
		{Target: "ssh", Fields: []cmdexec.FormField{{Name: "user"}, {Name: "user"}}},
	} {
		if _, e := editDraft(h, r); e == nil || h.draft.Target != "" {
			t.Fatal("invalid draft", r)
		}
	}
	if _, e := editDraft(h, DraftRequest{Target: "local", Fields: []cmdexec.FormField{{Name: "path"}, {Name: "path"}}}); e == nil || e.Error() != "请提供有效的表单草稿" {
		t.Fatal("check size before duplicates", e)
	}
	for _, target := range []string{"repository", "ssh"} {
		keys, key := LocalFields(), "local"
		if target == "ssh" {
			keys, key = SSHFields(), "ssh"
		}
		v := DraftRequest{Target: key, ProjectionToken: "token-" + target}
		for _, field := range keys {
			v.Fields = append(v.Fields, cmdexec.FormField{Name: field})
		}
		if _, e := editDraft(h, v); e != nil || !reflect.DeepEqual(h.draft, v) {
			t.Fatal(v, e)
		}
		h.draft = DraftRequest{}
		v.ProjectionToken = ""
		if _, e := editDraft(h, v); e != nil || h.draft.Target != key {
			t.Fatal(v, e)
		}
		f := DraftFact(target, key, v, true)
		if f.Panel != target || f.Selected != key || f.Key != cmdkernel.Key(v) || !f.Visible {
			t.Fatal(f)
		}
	}
	m := Management{}.Show("drafts").Failed("previous")
	failure := fmt.Errorf("new")
	for _, tc := range []struct {
		catalog, acted bool
		detail         string
		err            error
		want           string
	}{
		{true, false, "new", failure, ""}, {false, false, "new", failure, "new"}, {true, false, "other", failure, "new"},
		{false, true, "", nil, ""}, {true, false, "", nil, ""}, {false, false, "", nil, "previous"},
	} {
		next := m.AfterReport(tc.catalog, tc.acted, tc.detail, tc.err)
		if next.Problem() != tc.want || m.Problem() != "previous" || next.Section() != "drafts" {
			t.Fatal(tc, next)
		}
	}
}

func TestOpeningOrdersPanelChanges(t *testing.T) {
	check := func(effect cmdkernel.Effect, kind string, before, after feature.PanelSummary) {
		t.Helper()
		b, a := feature.PanelFact.In(effect.Before), feature.PanelFact.In(effect.After)
		if b == nil || a == nil || *b != before || *a != after || effect.Kind != kind {
			t.Fatal(effect.Kind, b, a)
		}
	}
	task := feature.PanelSummary{Panel: "diagnostic-follow", TaskGeneration: 9}
	requested := task
	requested.TaskCancellationRequested = true
	check(RequestCancellation(task.Panel, 9), "panel.task.cancel.requested", task, requested)
	files := feature.PanelSummary{Panel: "version-files", Visible: true}
	focus := files
	focus.FocusRequested = true
	check(DeferVersionFocus(), "panel.focus.deferred", files, focus)
	for _, panel := range []string{"commands", "command-library", "activity", "operations", "diagnostics", "catalog", "about"} {
		before := feature.PanelSummary{Panel: panel, Session: 3, Selected: "row"}
		if _, changed := Yield(before, nil); changed {
			t.Fatal("closed", before)
		}
		if _, changed := Show(before, before); changed {
			t.Fatal("unchanged", before)
		}
		shown := before
		shown.Visible = true
		effect, ok := Show(before, shown)
		if !ok {
			t.Fatal(before)
		}
		check(effect, "panel.opened", before, shown)
		refreshed := shown
		refreshed.Key = "reloaded"
		effect, ok = Show(shown, refreshed)
		if !ok {
			t.Fatal(shown)
		}
		check(effect, "panel.refreshed", shown, refreshed)
		for _, v := range []feature.PanelSummary{shown, {Panel: panel, Session: 3, DetailVisible: true, Selected: "row"}} {
			expected := before
			if panel == "diagnostics" || v.Visible && panel != "catalog" && panel != "about" {
				expected.Session++
			}
			effect, ok = Yield(v, nil)
			if !ok {
				t.Fatal(v)
			}
			check(effect, "panel.closed", v, expected)
		}
		replacement := before
		replacement.Key = "remembered"
		effect, ok = Yield(before, &replacement)
		if ok != (panel == "catalog") {
			t.Fatal(panel)
		}
		if ok {
			check(effect, "panel.closed", before, replacement)
		}
	}
}
