package app

// Cross-feature coordination. Translate the runtime records through the registered codecs.

import (
	"xggit/internal/workspacesnapshot"
)

// workspaceRecord carries the encoder's borrowing mode for the duration
// of one synchronous conversion. The mode is never part of the saved value.
type workspaceRecord struct {
	*workspaceState
	streaming bool
}

func encodeState(v workspaceState) workspacesnapshot.State { return v.encoded(false) }
func (v workspaceState) encoded(streaming bool) workspacesnapshot.State {
	var out workspacesnapshot.State
	checkpoints.root.Encode(&workspaceRecord{workspaceState: &v, streaming: streaming}, &out)
	return out
}

func decodeState(v workspacesnapshot.State) workspaceState {
	var out workspaceState
	checkpoints.root.Decode(&v, &workspaceRecord{workspaceState: &out})
	return out
}
func encodeAppSavedSession(v savedSession) workspacesnapshot.AppSavedSession {
	var out workspacesnapshot.AppSavedSession
	checkpoints.session.Encode(&v, &out)
	return out
}

func decodeAppSavedSession(v workspacesnapshot.AppSavedSession) savedSession {
	var out savedSession
	checkpoints.session.Decode(&v, &out)
	return out
}

func encodeAppSavedPage(v savedPage) workspacesnapshot.AppSavedPage {
	var out workspacesnapshot.AppSavedPage
	checkpoints.page.Encode(&v, &out)
	return out
}

func decodeAppSavedPage(v workspacesnapshot.AppSavedPage) savedPage {
	var out savedPage
	checkpoints.page.Decode(&v, &out)
	return out
}

func encodeAppPageInputs(v pageInputs) workspacesnapshot.AppPageInputs {
	var out workspacesnapshot.AppPageInputs
	checkpoints.inputs.Encode(&v, &out)
	return out
}

func decodeAppPageInputs(v workspacesnapshot.AppPageInputs) pageInputs {
	var out pageInputs
	checkpoints.inputs.Decode(&v, &out)
	return out
}

func encodeAppPageReading(v pageReading) workspacesnapshot.AppPageReading {
	var out workspacesnapshot.AppPageReading
	checkpoints.reading.Encode(&v, &out)
	return out
}

func decodeAppPageReading(v workspacesnapshot.AppPageReading) pageReading {
	var out pageReading
	checkpoints.reading.Decode(&v, &out)
	return out
}
