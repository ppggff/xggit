package preferences

import "xggit/internal/workspacesnapshot"

// The persisted shape is defined by the workspace. The order of the groups
// can differ between a form fingerprint and the workspace, but the keys and
// types within each group cannot drift.
type DraftControls = workspacesnapshot.AppDraftControls
type TextSettings = workspacesnapshot.AppTextSettings
type DisplaySettings = workspacesnapshot.AppDisplaySettings
type OptIns[T bool | *bool] = workspacesnapshot.AppOptIns[T]

// ConnectionSwitch is one opt-in from the supplied settings or draft.
// Value addresses the caller's copy. The declaration order is the command
// and display order, independent of the historical JSON key order.
type ConnectionSwitch[T bool | *bool] struct {
	Field, Label, Caption string
	Value                 *T
}

func ConnectionSwitches[T bool | *bool](v *OptIns[T]) []ConnectionSwitch[T] {
	return []ConnectionSwitch[T]{
		{"cliUsageRecording", "使用记录", "记录 xggitctl 调用", &v.CLIUsageRecording},
		{"cliFeedback", "主动反馈", "接收 AI 主动反馈", &v.CLIFeedback},
	}
}

// All optional scalars of one draft can share a single allocation. They
// remain independent of one another, the active settings and other drafts.
type controlCopy struct {
	slots                                             int
	enabled, content, motion, updates, legacy, source bool
	choices                                           OptIns[bool]
}

func (v *controlCopy) draftOptIns() (draft OptIns[*bool]) {
	values := ConnectionSwitches(&v.choices)
	for i, field := range ConnectionSwitches(&draft) {
		*field.Value = values[i].Value
	}
	return draft
}

func applyOptIns(installed OptIns[bool], draft OptIns[*bool]) OptIns[bool] {
	values := ConnectionSwitches(&installed)
	for i, field := range ConnectionSwitches(&draft) {
		if choice := *field.Value; choice != nil {
			*values[i].Value = *choice
		}
	}
	return installed
}

func copyChoice[T bool | int](dst, src *T) *T {
	if src == nil {
		return nil
	}
	*dst = *src
	return dst
}

// CloneChoices owns the optional scalars of a draft. It preserves the
// difference between absent and explicit values even when a saved source
// setting is equal to the diff setting. Only an edit can normalize that.
func CloneChoices(d DraftControls, source *bool) (DraftControls, *bool) {
	if d == (DraftControls{}) && source == nil {
		return d, nil
	}
	var detached controlCopy
	d.LegacyAutomation = copyChoice(&detached.legacy, d.LegacyAutomation)
	d.AutomationEnabled = copyChoice(&detached.enabled, d.AutomationEnabled)
	d.AutomationContentRead = copyChoice(&detached.content, d.AutomationContentRead)
	d.ActivityMotion = copyChoice(&detached.motion, d.ActivityMotion)
	d.AutoUpdateChecks = copyChoice(&detached.updates, d.AutoUpdateChecks)
	d.ToolbarSlots = copyChoice(&detached.slots, d.ToolbarSlots)
	values := ConnectionSwitches(&detached.choices)
	for i, field := range ConnectionSwitches(&d.AppOptIns) {
		*field.Value = copyChoice(values[i].Value, *field.Value)
	}
	return d, copyChoice(&detached.source, source)
}
