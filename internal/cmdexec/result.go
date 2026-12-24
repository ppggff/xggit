package cmdexec

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// Result is what a caller sees of an execution.
type Result struct {
	ParentRequestID string                `json:"parentRequestId,omitempty"`
	RootRequestID   string                `json:"rootRequestId,omitempty"`
	StepID          string                `json:"stepId,omitempty"`
	Target          *cmdkernel.Target     `json:"target,omitempty"`
	Receipts        []cmdkernel.Receipt   `json:"receipts,omitempty"`
	CommittedToken  *cmdkernel.StateToken `json:"committedToken,omitempty"`
	OriginContext   Context               `json:"originContext"`
	OmittedTasks    int                   `json:"omittedTasks,omitempty"`
	Version         int                   `json:"version"`
	RequestID       string                `json:"requestId"`
	CommandID       string                `json:"commandId"`
	Status          string                `json:"status"`
	BeforeToken     cmdkernel.StateToken  `json:"before"`
	AfterToken      cmdkernel.StateToken  `json:"after"`
	ActionID        string                `json:"actionId,omitempty"`
	Tasks           []TaskState           `json:"tasks,omitempty"`
	Error           *cmdkernel.Error      `json:"error,omitempty"`
	Data            any                   `json:"data,omitempty"`
}

// Context describes the UI at admission, not a normalized command target.
// Actual read locations/bindings are captured independently per task.
type Context struct {
	SourceID   string `json:"sourceId,omitempty"`
	Repository string `json:"repository,omitempty"`
	Worktree   string `json:"worktree,omitempty"`
	PageID     string `json:"pageId,omitempty"`
}

type TaskState struct {
	ReusedExecutionID string               `json:"reusedExecutionId,omitempty"`
	ExecutionID       string               `json:"executionId,omitempty"`
	ExecutionTaskID   uint64               `json:"executionTaskId,omitempty"`
	SourceID          string               `json:"sourceId,omitempty"`
	Location          string               `json:"location,omitempty"`
	Binding           *gitread.BindingInfo `json:"executionBinding,omitempty"`
	Run               string               `json:"run,omitempty"`
	ID                uint64               `json:"id,omitempty"`
	Kind              string               `json:"kind"`
	Generation        uint64               `json:"generation"`
	Status            string               `json:"status"`
}
