package activity

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

type JobState[C any] struct {
	Lifecycle       *feature.LifecycleSummary `json:"lifecycle,omitempty"`
	Cancel          *C                        `json:"cancel,omitempty"`
	ExecutionID     string                    `json:"executionId,omitempty"`
	ExecutionTaskID uint64                    `json:"executionTaskId,omitempty"`
	SourceID        string                    `json:"sourceId,omitempty"`
	Binding         *gitread.BindingInfo      `json:"executionBinding,omitempty"`
	Executor        gitread.Executor          `json:"gitExecutor"`
	Name            string                    `json:"name"`
	Owner           string                    `json:"owner,omitempty"`
	Generation      uint64                    `json:"generation"`
	Loading         bool                      `json:"loading"`
	Error           string                    `json:"error,omitempty"`
}

// JobDetails contains the slot description and the two possible sources
// of a lifecycle summary. The running command has priority over its start.
type JobDetails struct {
	Slot             cmdexec.SlotInfo
	Page, Repository string
	Current, Initial *feature.LifecycleSummary
	Update           bool
}

func JobStates[C any](count int, kind func(i int) (name string, application, follow bool), read func(i int) JobDetails, cancel func(i int) *C) []JobState[C] {
	out := make([]JobState[C], 0, count)
	add := func(i int, name string) {
		ref := read(i)
		j := ref.Slot
		state := JobState[C]{SourceID: j.SourceID, Executor: j.Executor, Name: name, Owner: ref.Repository, Generation: j.Generation, Loading: j.Busy, Error: j.Error,
			Binding: j.Binding, ExecutionID: j.ExecutionID, ExecutionTaskID: j.TaskID}
		if ref.Page != "" {
			state.Owner = ref.Page
		}
		if !ref.Update && j.Busy {
			state.Cancel = cancel(i)
		}
		v := ref.Current
		if v == nil {
			v = ref.Initial
		}
		if v != nil {
			value := *v
			state.Lifecycle = &value
		}
		out = append(out, state)
	}
	// Insert updates just after application jobs. The log follower and file
	// statistics already have their own reports. Do not read those slots.
	added := false
	for i := range count {
		name, application, follow := kind(i)
		if !added && application {
			if !follow {
				add(i, name)
			}
			continue
		}
		if !added {
			add(-1, "updates")
			added = true
		}
		if name != "file-statistics" {
			add(i, name)
		}
	}
	if !added {
		add(-1, "updates")
	}
	return out
}
