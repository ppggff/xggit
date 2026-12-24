package feature

import (
	"xggit/internal/cmdkernel"
)

type PanelSummary struct {
	ProfileSelected           string `json:"profileSelected,omitempty"`
	Mode                      string `json:"mode,omitempty"`
	TaskGeneration            uint64 `json:"taskGeneration,omitempty"`
	TaskCancellationRequested bool   `json:"taskCancellationRequested,omitempty"`
	DetailVisible             bool   `json:"detailVisible,omitempty"`
	OutputExpanded            bool   `json:"outputExpanded,omitempty"`
	OutputBytes               int    `json:"outputBytes,omitempty"`
	Panel                     string `json:"panel"`
	Visible                   bool   `json:"visible"`
	CommandID                 string `json:"commandId,omitempty"`
	Key                       string `json:"key,omitempty"`
	Fields                    int    `json:"fieldCount,omitempty"`
	Bytes                     int    `json:"bytes,omitempty"`
	SettingsSession           uint64 `json:"settingsSession,omitempty"`
	Session                   uint64 `json:"session,omitempty"`
	ProbeGeneration           uint64 `json:"probeGeneration,omitempty"`
	ProbeRunning              bool   `json:"probeRunning,omitempty"`
	Category                  string `json:"category,omitempty"`
	Selected                  string `json:"selected,omitempty"`
	Count                     int    `json:"count,omitempty"`
	FocusRequested            bool   `json:"focusRequested,omitempty"`
}

var PanelFact = cmdkernel.NewFact[PanelSummary](210, "auxiliary")
