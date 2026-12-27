package app

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/feature/browse"
	"xggit/internal/typeface"
)

func TestSettingsFileKeepsTheOrderUsedByPairedCheckpoints(t *testing.T) {
	// Include the optional keys on both sides of the repository fields.
	p := defaults()
	p.CLIFeedback, p.CLIUsageRecording, p.AutomationContentRead = true, true, true
	p.ToolbarOrder = []string{"settings"}
	p.GitExecutable, p.ActiveRepo = "git", "repo"
	p.AvatarDirectory = "faces"
	p.ListHoverDisabled = []string{"files"}
	p.SourceWrap = new(false)
	p.BlameWrap, p.SearchContextWrap, p.MarkdownCodeWrap, p.CommandOutputWrap = true, true, true, true
	p.RepositoryBrowserHistory = []browse.Visit{{Source: "local", Path: "folder"}}
	p.AutoUpdateChecksDisabled, p.AutoUpdateCheckIntervalHours, p.InterfaceZoom = true, 48, 125
	p.Typefaces = typeface.Set{"diff": {Family: "Menlo", Size: 14}}

	data, err := (&App{}).preferenceData(p)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Fields(`localCLIEnabled cliFeedback cliUsageRecording AutomationContentRead ActivityMotionDisabled ToolbarOrder ToolbarSlots ToolbarUsage
SSHProfiles GitExecutable OperationsDisabled Diagnostics Searches OpenSessions ActiveRepo Font CustomThemes Theme SidebarHidden
HoverModifier AvatarSource AvatarDirectory AvatarShape Language FontSize TabSize ShowWhitespace DiffMarkerPosition ListHoverDisabled
DiffContext HashLength GraphLaneSpacing HistoryBatch AutoHistoryLimit Wrap SourceWrap BlameWrap SearchContextWrap MarkdownCodeWrap CommandOutputWrap Layout
Sidebar History Files RecentRepos RepositoryBrowserHistory NavigatorRecent Stars Recent AutoUpdateChecksDisabled AutoUpdateCheckIntervalHours InterfaceZoom Typefaces`)
	var got []string
	for _, line := range strings.Split(string(data), "\n") {
		if field, ok := strings.CutPrefix(line, `  "`); ok {
			name, _, _ := strings.Cut(field, `":`)
			got = append(got, name)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("settings keys in save order: %v", got)
	}
	// Check all emitted values against the ungrouped fields, independent of order.
	type fields prefs
	raw, err := json.Marshal(fields(p))
	if err != nil {
		t.Fatal(err)
	}
	var before, after map[string]any
	if json.Unmarshal(raw, &before) != nil || json.Unmarshal(data, &after) != nil || !reflect.DeepEqual(before, after) {
		t.Error("saved values do not match the settings")
	}
}
