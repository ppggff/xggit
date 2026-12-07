package app

import (
	"context"
	"errors"
	"testing"

	"xggit/internal/gitread"
)

func TestProviderCapabilitiesAgreeAcrossCommandSidebarAndData(t *testing.T) {
	a, s, _ := operationFixture(t)
	s.repo.Bare = true
	state := a.UIState()
	info := state.Repositories[0].ProviderInfo
	if info.Kind != "git-cli" || info.Backend != "local" || info.Identity != s.repo.Identity() {
		t.Fatal(info)
	}
	support := s.repo.Capability(gitread.CapWorkingTree)
	if support.Available || support.Reason == "" {
		t.Fatal(support)
	}
	var found bool
	for _, command := range a.UICommands() {
		if command.ID == "workspace.open" {
			found = true
			if command.Disabled != support.Reason {
				t.Fatal(command)
			}
		}
	}
	if !found {
		t.Fatal("workspace command missing")
	}
	for _, row := range a.sideRows(s) {
		if row.Kind == "working" {
			t.Fatal("sidebar offered unsupported workspace")
		}
	}
	if _, err := s.repo.WorkingFileContext(context.Background(), "file", 100); !errors.Is(err, gitread.ErrUnsupported) || err.Error() != support.Reason {
		t.Fatal("data/command capability mismatch", err)
	}
	if len(a.UICommands()) != len(commandDefinitions()) {
		t.Fatal("UI command catalog omitted registered declarations")
	}
	before := a.UIState()
	mutated := a.UIState()
	mutated.Repositories[0].ProviderInfo.Capabilities[0].Reason = "changed"
	if got := a.UIState(); got.Token != before.Token {
		t.Fatal("provider query aliases live data")
	}
	s.repo.Bare = false
	after := a.UIState()
	if after.Token == before.Token || !s.repo.Capability(gitread.CapWorkingTree).Available {
		t.Fatal("capability change not reflected in state")
	}
}
