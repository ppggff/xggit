package commandaudit

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Slot identity is shared between the scheduler, a feature and projections.
// Only the scheduler can start or link a task. A publisher may refine the
// outcome and a retiring owner may stop it. New methods default to denied.
var slotController = controllerRule{
	free: []string{"Root"},
	steps: map[string][]string{
		"LoadStatus":  {"app/automation_context.go:contextPageReady", "app/cli_ui_state.go:*App.cliViewToken", "app/cli_ui_state.go:cliViewStatus", "app/ui_summary_page.go:summarizePageLoading", "app/result_navigation.go:resultNavigationState"},
		"Info":        {"app/ui_summary_app.go:summarizeJobs"},
		"AlsoObserve": {"app/reading_reuse.go:*App.whenReadingReady"},
		"BindRead":    {"app/app.go:*App.runTask"},
		"EndRead":     {"app/task_completion.go:*App.completeTask"},
		"Invalidate": {
			"app/app.go:*App.openConfigured",
			"app/collaboration_handoff.go:*App.allowCommentPublication",
			"app/detail_read_result.go:*App.installSnapshotDetailResult",
			"app/detail_read_result.go:*App.publishCommandDetailResult",
			"app/filebody_result.go:*App.publishFileBody",
			"app/navigator_actions.go:*session.invalidateWorktreeRead",
			"app/page_read.go:*pageRead.discard",
			"app/page_slots.go:*page.invalidatePrimaryRead",
			"app/repository_snapshot_read.go:*App.publishRepositorySnapshotRead",
		},
		"RegisterTask": {"app/ui_command_execution.go:*App.trackUICommandTask"},
		"Observe": {
			"app/detail_read_result.go:*App.beginDetailRead",
			"app/page_slots.go:*page.beginPrimary",
			"app/page_slots.go:*page.observePrimaryRead",
			"app/query_failure.go:trackQuery",
			"app/repository_snapshot_read.go:*App.readRepositorySnapshot",
			"feature/files/commands.go:*subject.settle",
		},
		"ReportError": {
			"app/app.go:*App.openConfigured",
			"app/app.go:Run",
			"app/body_pages.go:*page.reportFileReadError",
			"app/collaboration_index.go:*page.reportLocationReadError",
			"app/detail_read_result.go:*App.installDetailResult",
			"app/directory_derived_read.go:*App.installDirectoryDerivedRead",
			"app/file_list.go:*page.reportTreeReadError",
			"app/filebody_result.go:*App.publishFileBody",
			"app/history_background.go:*App.advanceHistoryWorkers",
			"app/history_scan.go:*App.readFindPreview",
			"app/history_scan.go:*App.readFindTarget",
			"app/navigator_actions.go:*session.reportRecentReadError",
			"app/page_history_state.go:*page.reportReferenceReadError",
			"app/page_history_state.go:*session.reportLocateReadError",
			"app/repository_snapshot_read.go:*App.publishRepositorySnapshotRead",
			"app/search_context_result.go:*App.readNearby",
			"app/task_cancel_commands.go:cancelPageHistoryRead",
			"app/task_completion.go:applyTaskResult",
			"feature/browse/browse.go:*change.Apply",
			"feature/browse/engine.go:*Engine.show",
			"feature/connections/engine.go:*Engine.ForgetProgram",
			"feature/files/folders.go:*folding.Apply",
			"feature/updates/check.go:checkHost.Failed",
			"feature/updates/install.go:admittedInstall.Fail",
		},
		"Reset": {
			"app/avatars_host.go:*App.requestAvatars",
			"app/history_background.go:*App.advanceHistoryWorkers",
			"app/history_scan.go:*page.resetScan",
		},
		"SetOutcome": {
			"app/app.go:*App.openConfigured",
			"app/application_tasks.go:*App.settleRepositoryOpen",
			"app/blame_read_result.go:*App.publishBlameResult",
			"app/body_pages.go:*page.settleFileRead",
			"app/detail_read_result.go:*App.installSnapshotDetailResult",
			"app/detail_read_result.go:discardDetailRead",
			"app/feature_work.go:commandAnswer.FailWork",
			"app/navigator_recent_typed.go:*App.rebuildRecentTypedPage",
			"app/page_slots.go:*page.settlePrimaryRead",
			"app/repository_snapshot_read.go:*App.publishRepositorySnapshotRead",
			"feature/export/saving.go:*Saving.install",
			"feature/updates/install.go:installHost.Settled",
		},
		"SignalCancel": {"app/avatars_host.go:*App.requestAvatars", "feature/updates/cancel.go:*cancel.Apply"},
		"Start":        {"app/app.go:*App.runTask"},
		"Stop": {
			"app/app.go:*App.runTask",
			"app/app.go:Run",
			"app/application_tasks.go:*App.stopRepositoryOpen",
			"app/application_tasks.go:*session.stopModuleRead",
			"app/avatars_host.go:*App.requestAvatars",
			"app/avatars_host.go:*page.stopAvatarRead",
			"app/body_pages.go:*page.stopFileRead",
			"app/catalog_reload_commands.go:*App.installCatalogReload",
			"app/catalog_source_execution.go:*App.installCatalogSource",
			"app/collaboration_index.go:*page.stopLocationRead",
			"app/command_sequence_execution.go:sequenceBridge.CancelChild",
			"app/comparison_pages.go:*App.maintainComparisonHistoryRead",
			"app/comparison_pages.go:*App.stopComparisonHistory",
			"app/connections_pages.go:*App.stopSSHWindow",
			"app/detail_read_result.go:*App.prepareDetailRead",
			"app/detail_state.go:*page.stopDetailRead",
			"app/detail_state.go:*page.stopMetadataRead",
			"app/detail_state.go:*page.stopStatsRead",
			"app/directory_derived_read.go:*App.maintainDirectoryReads",
			"app/external_host.go:*App.stopExternalChecks",
			"app/external_pages.go:*App.maintainExternalReads",
			"app/external_pages.go:*App.releaseRemovedExternalOwner",
			"app/external_pages.go:*session.stopExternalRead",
			"app/file_list.go:*page.stopTreeRead",
			"app/fixed_file_commands.go:*App.beginCachedFixedFileRestore",
			"app/fixed_file_commands.go:*App.retireFileChoices",
			"app/fixed_file_commands.go:*App.retireFixedFileSource",
			"app/history_background.go:*App.advanceHistoryWorkers",
			"app/history_background.go:*page.backgroundPlan",
			"app/history_background.go:*page.stopHistoryWorkers",
			"app/history_location_execution.go:stopLegacyLocation",
			"app/history_read_commands.go:*App.applyMainHistory",
			"app/history_read_result.go:*App.beginHistoryRead",
			"app/history_requests.go:*App.cancelLocationExecution",
			"app/history_requests.go:*App.retryQuery",
			"app/history_scan.go:*page.dropLocateMove",
			"app/history_scan.go:*page.resetScan",
			"app/navigator_actions.go:*session.stopRecentRead",
			"app/navigator_actions.go:*session.stopWorktreeRead",
			"app/navigator_recent_typed.go:*App.rebuildRecentTypedPage",
			"app/page_history_state.go:*page.stopReferenceRead",
			"app/page_history_state.go:*session.stopLocateRead",
			"app/page_slots.go:*App.retirePage",
			"app/page_slots.go:*page.stopPrimaryRead",
			"app/page_visits.go:*App.applyVisit",
			"app/pages.go:*session.stop",
			"app/reference_scope_commands.go:*App.applyReferenceScope",
			"app/search_context_result.go:*App.readNearby",
			"app/search_pages.go:*page.stopSearchRead",
			"app/search_read_result.go:*App.beginSearchRead",
			"app/task_cancel_commands.go:*App.applyTaskCancel",
			"app/task_cancel_commands.go:cancelPageHistoryRead",
			"app/task_completion.go:*App.completeTask",
			"app/versions_pages.go:*session.stopVersionFilesRead",
			"feature/browse/browse.go:*change.Apply",
			"feature/catalog/engine.go:*Engine.Restore",
			"feature/catalog/window.go:*Change.Settle",
			"feature/connections/engine.go:*Engine.Retire",
			"feature/connections/engine.go:*Engine.Stop",
			"feature/connections/engine.go:*Engine.StopSettings",
			"feature/connections/engine.go:*Engine.StopWindow",
			"feature/files/commands.go:*listing.stop",
			"feature/files/folders.go:*folding.Apply",
			"feature/files/folders.go:*folding.leave",
			"feature/files/folders.go:*folding.stopAll",
			"feature/logs/cancel.go:*cancel.Apply",
			"feature/logs/clean.go:*cleaning.Apply",
			"feature/logs/console.go:*decision.Apply",
			"feature/logs/engine.go:*Engine.Stop",
			"feature/logs/engine.go:*Engine.StopReading",
			"feature/logs/read.go:*reading.Apply",
			"feature/logs/watch.go:*Engine.Resume",
			"feature/theme/edit.go:*change.Apply",
			"feature/updates/cancel.go:*cancel.Apply",
			"feature/updates/engine.go:*Engine.Stop",
			"feature/versions/change.go:*change.Apply",
			"feature/versions/engine.go:*Engine.Follow",
			"feature/versions/engine.go:*Engine.Restore",
		},
		"TakeObserver": {"app/task_completion.go:*App.completeTask"},
	},
}

// Keep exported observations read-only even when a caller has a pointer to
// the slot. Rebinding a local pointer does not replace the job it identifies.
func checkSlotControl(info *types.Info, owner string, n ast.Node, stack []ast.Node, issue func(string)) {
	replacedSlot := func(expr ast.Expr) {
		if expr != nil && rosterTypeName(info.TypeOf(expr)) == "cmdexec.Slot" {
			issue("replaces a task slot")
		}
	}
	switch x := n.(type) {
	case *ast.AssignStmt:
		for _, expr := range x.Lhs {
			replacedSlot(expr)
		}
	case *ast.RangeStmt:
		replacedSlot(x.Key)
		replacedSlot(x.Value)
	case *ast.CompositeLit:
		if rosterTypeName(info.TypeOf(x)) == "cmdexec.Slot" && len(x.Elts) > 0 && owner != "app/execution_binding.go:*App.locationCommitTask" {
			issue("fabricates a task slot")
		}
	case *ast.Field:
		if len(stack) >= 2 && len(x.Names) == 0 && typeName(info.TypeOf(x.Type)) == executionPackage+".Slot" {
			if _, field := stack[len(stack)-2].(*ast.StructType); !field {
				return
			}
			issue("embeds a task slot")
		}
	case *ast.TypeSpec:
		if !x.Assign.IsValid() && typeName(info.TypeOf(x.Type)) == executionPackage+".Slot" {
			issue("redefines a task slot")
		}
	case *ast.CallExpr:
		if len(x.Args) == 1 && info.Types[x.Fun].IsType() && (typeName(info.TypeOf(x.Args[0])) == executionPackage+".Slot" || typeName(info.TypeOf(x)) == executionPackage+".Slot") {
			issue("converts a task slot")
		}
	case *ast.SelectorExpr:
		s := info.Selections[x]
		if s == nil || len(stack) == 0 {
			return
		}
		if s.Kind() == types.FieldVal {
			if typeName(s.Recv()) != executionPackage+".Slot" {
				return
			}
			if replaced(info, x.Sel, append(stack, n)) {
				issue("edits task field " + s.Obj().Name())
			}
			if _, callback := s.Obj().Type().Underlying().(*types.Signature); callback {
				// An owner can check availability. Invoking or retaining a callback
				// would let a consumer cancel or settle a job without its owner.
				if b, ok := stack[len(stack)-1].(*ast.BinaryExpr); !ok || (b.Op != token.EQL && b.Op != token.NEQ) {
					issue("accesses task callback " + s.Obj().Name())
				}
			}
			return
		}
		if typeName(s.Obj().(*types.Func).Signature().Recv().Type()) != executionPackage+".Slot" || s.Obj().Name() == "Root" {
			return
		}
		call, ok := stack[len(stack)-1].(*ast.CallExpr)
		if s.Kind() != types.MethodVal || !ok || call.Fun != x {
			issue("retains task control " + s.Obj().Name())
		}
	}
}
