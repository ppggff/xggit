package catalog

import (
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/sourceaccess"
)

type WriteResult struct {
	EntryID        string `json:"entryId"`
	SourceID       string `json:"sourceId"`
	Validated      bool   `json:"validated"`
	CatalogChanged bool   `json:"catalogChanged"`
	ReloadTotal    int    `json:"reloadTotal"`
	Reloaded       int    `json:"reloaded"`
	Opened         bool   `json:"opened"`
	ReadingReady   bool   `json:"readingReady"`
	Activated      bool   `json:"activated"`
}

// Discovery collects the catalog fields confirmed by the repository read.
func Discovery(r *gitread.Repo) Found {
	return Found{Identity: r.Identity(), Path: r.Path, Location: r.Location(), Name: DiscoveredName(r)}
}

// WritePlan describes validation, before any Git binding is acquired.
// The validation executable can differ from the one used for subsequent
// reading, so the command itself names no executable.
type WritePlan struct {
	Result              WriteResult
	State               feature.LifecycleSummary
	Default, Validation gitread.Executor
	Verify              bool
}

func (v *Saving) Plan(reloads int, window bool, application func() gitread.Executor) (WritePlan, error) {
	var plan WritePlan
	if v.Verifies() {
		if !window {
			return WritePlan{}, fmt.Errorf("此命令需要应用窗口")
		}
		plan.Default = application()
		if err := v.Reach(plan.Default); err != nil {
			return WritePlan{}, err
		}
		plan.Verify, plan.Validation = true, v.Executor()
	}
	ref := v.Reference()
	plan.Result = WriteResult{EntryID: ref.EntryID, SourceID: ref.SourceID, ReloadTotal: reloads}
	plan.State = feature.LifecycleSummary{Operation: v.Command(), Phase: "prepared", SourceID: ref.SourceID, Location: v.Location(), Repository: v.Expected()}
	return plan, nil
}

// Validation ends after the catalog write was committed. Before that, undo
// must not take any of the pages selected for reloading.
func CheckWrite[T any](v *Saving, h Host, targets []T, busy func(T) bool) error {
	if err := v.Valid(h); err != nil || v.Saved() {
		return err
	}
	for _, t := range targets {
		if busy(t) {
			return fmt.Errorf("请等待撤销或重做结束，原页面已保留")
		}
	}
	return nil
}

// AfterWrite chooses either activation or reloading. Both use the source
// actually registered by the completed change.
type AfterWrite struct {
	Open     *EntryRequest
	Reload   bool
	Route    Route
	Executor gitread.Executor
}

func (v *Saving) AfterWrite(h Host, opens bool, count int, application gitread.Executor) (AfterWrite, error) {
	ref := v.Reference()
	if opens {
		return AfterWrite{Open: &EntryRequest{Repository: ref.SourceID}}, nil
	}
	if count == 0 {
		return AfterWrite{}, nil
	}
	c := h.Catalog()
	route, err := c.RouteTo(ref)
	if err != nil {
		return AfterWrite{}, fmt.Errorf("目录已保存，来源读取合同不完整")
	}
	executor, err := sourceaccess.Executor(c.Snapshot(), ref, application)
	if err != nil {
		return AfterWrite{}, err
	}
	return AfterWrite{Reload: true, Route: route, Executor: executor}, nil
}

// Transport handles are private to the binding. Compare configurations only.
func (v AfterWrite) Reuses(executor gitread.Executor) bool {
	return cmdkernel.Key(executor) == cmdkernel.Key(v.Executor)
}

func (v WriteResult) WithActivation(installed, ready bool, receipts []cmdkernel.Receipt) WriteResult {
	v.Opened, v.ReadingReady = installed, ready
	for _, r := range receipts {
		for _, effect := range r.Effects {
			if effect.Kind == "repository.activated" {
				v.Activated = true
				return v
			}
		}
	}
	return v
}
