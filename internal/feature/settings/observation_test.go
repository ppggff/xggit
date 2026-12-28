package settings

import (
	"testing"
	"xggit/internal/preferences"
	"xggit/internal/workspacesnapshot"
)

func TestLayoutSnapshotAndDraftAreIndependent(t *testing.T) {
	p := preferences.Values{Layout: 1, Typefaces: map[string]workspacesnapshot.AppTypeface{"source": {}}, ListHoverDisabled: []string{"files"}}
	layout := DescribeLayout(p, "token", PaneLayout{Sidebar: 120, History: 30, Files: 60, SidebarHidden: true})
	if layout.DiffColumns != 1 || layout.SidebarVisible || !layout.SidebarPreferredVisible || layout.TitlebarToken != "token" || layout.SidebarWidth != 120 || layout.HistoryHeight != 30 || layout.FilesWidth != 60 {
		t.Fatal(layout)
	}
	delete(layout.Typefaces, "source")
	layout.ListHoverDisabled[0] = "other"
	if len(p.Typefaces) != 1 || p.ListHoverDisabled[0] != "files" {
		t.Fatal("borrowed settings")
	}
	if form, limit := OpenDraft(State{}); form != nil || limit != "" {
		t.Fatal(form, limit)
	}
	s := Restore(SavedSettings{Settings: true, SettingsDraft: preferences.Form{Typefaces: p.Typefaces}, AutoLimitText: "invalid"})
	form, limit := OpenDraft(s)
	if form == nil || limit != "invalid" {
		t.Fatal(form, limit)
	}
	delete(form.Typefaces, "source")
	if len(s.Form().Typefaces) != 1 {
		t.Fatal("shared draft")
	}
}
