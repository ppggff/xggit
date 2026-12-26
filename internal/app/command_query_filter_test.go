package app

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/searchterm"

	"github.com/egoist/mygo/ui"
)

// Hold Git's completion on the owner queue after issuing the first filter.
// Every entry point must see the same installed terms and pending request.
func (f queryFixture) startFilterEdit(t *testing.T, expr string) (string, cmdexec.Result) {
	t.Helper()
	a, p := f.app, f.page
	v := f.locateState(t)
	roots, ticket := len(a.commands.order), automation.NewCallID()
	cliUICall(t, a, f.req, "find", automation.UIRequest{
		View: v.Find.ViewToken, Operation: ticket,
		Find: &automation.UIFindRequest{Scope: "filter", Action: "set", Expr: &expr},
	}, "")
	if !p.filterRunning || !p.primaryJob.Busy || len(a.commands.order) != roots+1 {
		t.Fatal("filter was not left pending")
	}
	return ticket, mustUICommandResult(t, a, a.commands.order[roots])
}

func TestCommandQueryActiveFilterEdits(t *testing.T) {
	for _, scope := range []string{"locate", "filter"} {
		for _, entry := range []string{"window", "command", "cli"} {
			t.Run(scope+"/"+entry, func(t *testing.T) {
				f := newQueryFixture(t)
				a, p := f.app, f.page
				readRun(t, a, f.wait, "history.filters.clear", cmdexec.Args{})
				both := cmdexec.Text("/message First OR /message Second")
				id, wire := "history.find", ""
				if scope == "locate" {
					f.find(t, automation.UIFindRequest{Action: "set", Expr: both})
				} else {
					id, wire = "history.search", "filter"
					readRun(t, a, f.wait, id, cmdexec.Args{Mode: "expression", Query: both})
				}
				first := p.commit.Parents[0]
				ticket, original := f.startFilterEdit(t, "/message First")
				tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, a.current(), p) }, 1100, 540)
				tt.Frame()
				current := f.locateState(t)
				filter := current.Search["filter"].(map[string]any)
				if current.Readiness != "loading" || current.Find.Availability != "available" || filter["status"] != "running" || filter["requested"] == nil {
					t.Fatal("missing active filter", current.Readiness, filter)
				}
				// A filter must have one visible cancel control even when
				// the search bar is displaying the independent locate input.
				progress := a.shellProgressUIState(p.primaryJob.Started.Add(time.Second))
				if scope == "locate" {
					if progress == nil || progress.Cancel.ID != "task.cancel" || progress.Generation != p.primaryJob.Seq {
						t.Fatal("locate mode hid the pending filter", progress)
					}
				} else if progress != nil {
					t.Fatal("inline filter has a duplicate cancel control", progress)
				}
				seq, roots := p.primaryJob.Seq, len(a.commands.order)
				next := automation.NewCallID()
				switch entry {
				case "window":
					if err := tt.Click("OR"); err != nil {
						t.Fatal(err)
					}
				case "command":
					if r := a.ExecuteUICommand(a.pageExportRequest(id, cmdexec.Args{Mode: "join", Target: "1", Scope: "effective", Join: "and"})); r.Error != nil {
						t.Fatal(r.Error)
					}
				case "cli":
					data := cliUICall(t, a, f.req, "find", automation.UIRequest{View: current.Find.ViewToken, Operation: next,
						Find: &automation.UIFindRequest{Scope: wire, Action: "join", Target: "1", Join: "and"}}, "")
					var response cliUIFindView
					if json.Unmarshal(data, &response) != nil || response.Status != "running" || response.Scope != scope {
						t.Fatalf("wrong pending receipt: %s", data)
					}
				}
				if len(a.commands.order) != roots+1 || !p.primaryJob.Busy || (seq == p.primaryJob.Seq) != (scope == "locate") {
					t.Fatalf("wrong task after %s: %d -> %d, roots=%d", entry, seq, p.primaryJob.Seq, len(a.commands.order)-roots)
				}
				cliUICall(t, a, f.req, "find.result", automation.UIRequest{Operation: ticket}, "view_changed")
				f.rejectFindToken(t, current.Find.ViewToken)
				f.command(t, roots, id)
				old := f.wait(mustUICommandResult(t, a, original.RequestID))
				if scope == "locate" {
					if old.Status != "completed" || !slices.Equal(p.historyIndex.IDs(), []string{first}) {
						t.Fatal("locate edit replaced the filter", old.Status)
					}
					for p.historyLocate().status == "running" {
						fileSelectionApply(t, f.queue)
					}
				} else if old.Status != "canceled" || p.historyIndex.Len() != 0 {
					t.Fatal("new filter did not supersede the first one", old.Status)
				}
				ready := f.locateState(t)
				edited := ready.Search[scope].(map[string]any)
				if edited["status"] != "complete" || edited["matchCount"] != float64(0) || edited["expression"] != "/message \"First\" AND /message \"Second\"" {
					t.Fatal("wrong final query", edited)
				}
				if entry == "cli" {
					data := cliUICall(t, a, f.req, "find.result", automation.UIRequest{Operation: next}, "")
					var got cliUIFindView
					if json.Unmarshal(data, &got) != nil || got.Status != "complete" || got.Scope != scope || got.Count != 0 || got.ViewToken != ready.Find.ViewToken || len(a.commands.order) != roots+1 {
						t.Fatalf("wrong settled receipt: %s", data)
					}
				}
				if current.Actions["ui.find"] != "available" || current.Actions["ui.filter"] != "available" || current.Actions["ui.background"] != "view_not_ready" {
					t.Fatal("action availability disagreed with the editors", current.Actions)
				}
			})
		}
	}
}

// A refresh, a sort and a cold restore are not pending filters. They must
// not be canceled by a stale chip gesture or by editing the locate bar.
func TestCommandQueryFilterAdmissionDuringLoad(t *testing.T) {
	for _, phase := range []string{"sort", "page", "refresh-source", "refresh-list", "restore"} {
		t.Run(phase, func(t *testing.T) {
			f := newQueryFixture(t)
			a, p := f.app, f.page
			if phase == "page" {
				a.prefs.HistoryBatch, a.prefs.AutoHistoryLimit = 1, 0
			}
			both := cmdexec.Text("/message First OR /message Second")
			readRun(t, a, f.wait, "history.search", cmdexec.Args{Mode: "expression", Query: both})
			f.find(t, automation.UIFindRequest{Action: "set", Expr: both})
			v := f.locateState(t)
			id, args := "history.order", cmdexec.Args{Sort: "topo"}
			if phase == "page" {
				if !p.timeline.More() || p.timeline.Len() != 1 {
					t.Fatal("missing next page")
				}
				id, args = "history.load", cmdexec.Args{Mode: "next"}
			} else if phase == "refresh-source" || phase == "refresh-list" {
				id, args = "page.refresh", cmdexec.Args{}
			}
			var pending cmdexec.Result
			if phase == "restore" {
				saved := roundTripFindPage(t, capturePage(p))
				p = newPage(p.repo, p.title, p.kind)
				applyPageInputs(p, saved)
				p.primary.begin(primaryTarget{saved: &saved, unverified: true}, p.primaryJob.Seq)
				s := a.current()
				s.pages.Replace(s.pages.Index(), p)
				f.page = p
			} else {
				pending = a.ExecuteUICommand(a.pageExportRequest(id, args))
				if phase == "refresh-list" {
					for p.sourceJob.Busy {
						fileSelectionApply(t, f.queue)
					}
				}
				if pending.Status != "accepted" || phase == "refresh-source" && !p.sourceJob.Busy || phase != "refresh-source" && !p.primaryJob.Busy {
					t.Fatal(id, pending.Status, pending.Error)
				}
			}
			var frame historyFrame
			tt := ui.NewTester(func(c *ui.Context) { frame = a.projectHistory(c, a.current(), p) }, 1100, 500)
			tt.Frame()
			state := f.locateState(t)
			core := f.pageState(t).HistorySearch
			native := frame.model.Values()
			filter := state.Search["filter"].(map[string]any)
			if state.Readiness != "loading" || core == nil || core.CanEdit || core.FilterAction != "" || filter["canCancel"] == true || state.Find.Availability != "view_not_ready" ||
				state.Find.ViewToken != "" || state.Actions["ui.find"] != "view_not_ready" || state.Actions["ui.filter"] != "view_not_ready" ||
				!native.FindInputDisabled || !native.Search.Disabled || !native.Pin.Disabled {
				t.Fatal("edit was available on a changing list", state.Find, state.Actions, core)
			}
			for _, chip := range native.Conditions {
				if chip.Join.Key != "" && !chip.Join.Disabled {
					t.Fatal("join remained enabled")
				}
			}
			roots, seq, saved := len(a.commands.order), p.primaryJob.Seq, queryCheckpoint(p)
			for _, op := range []struct{ command, scope string }{{"history.find", ""}, {"history.search", "filter"}} {
				cliUICall(t, a, f.req, "find", automation.UIRequest{View: v.Find.ViewToken, Find: &automation.UIFindRequest{Scope: op.scope, Action: "join", Target: "1", Join: "and"}}, "view_not_ready")
				r := a.ExecuteUICommand(a.pageExportRequest(op.command, cmdexec.Args{Mode: "join", Target: "1", Join: "and", Scope: "effective"}))
				if r.Status != "rejected" || r.Error == nil || r.Error.Code != "view_not_ready" {
					t.Fatal(op.command, r.Status, r.Error)
				}
			}
			if len(a.commands.order) != roots || p.primaryJob.Seq != seq || queryCheckpoint(p) != saved {
				t.Fatal("busy rejection published an effect")
			}
			if phase == "restore" {
				readRun(t, a, f.wait, "page.refresh", cmdexec.Args{})
			} else if r := f.wait(pending); r.Status != "completed" {
				t.Fatal(id, r.Status, r.Error)
			}
			for p.historyLocate().status == "running" {
				fileSelectionApply(t, f.queue)
			}
			ready := f.locateState(t)
			if !f.pageState(t).HistorySearch.CanEdit || ready.Actions["ui.filter"] != "available" || ready.Find.Availability != "available" ||
				ready.Find.ViewToken == v.Find.ViewToken || ready.Find.Count != 2 || !p.timeline.Query().Terms()[1].Or || !searchterm.Of(p.timeline.Find())[1].Or {
				t.Fatal("settled list did not retain the original conditions", ready.Find)
			}
			f.rejectFindToken(t, v.Find.ViewToken)
		})
	}
}

func TestCommandQueryFilterFailureRecovery(t *testing.T) {
	for _, outcome := range []string{"failed", "canceled", "interrupted-on-restore"} {
		t.Run(outcome, func(t *testing.T) {
			f := newQueryFixture(t)
			a, p := f.app, f.page
			readRun(t, a, f.wait, "history.filters.clear", cmdexec.Args{})
			before := slices.Clone(p.historyIndex.IDs())
			expr := "/message First"
			if outcome == "failed" {
				expr = "/regex /message ["
			}
			ticket, r := f.startFilterEdit(t, expr)
			pending := f.locateState(t)
			original := f.pageState(t).HistorySearch
			if !original.CanEdit || original.FilterAction != "cancel" || pending.Search["filter"].(map[string]any)["canCancel"] != true {
				t.Fatal("missing pending filter action")
			}
			// No retry, background edit or invalid term may displace the
			// existing operation. The same receipt must still be observable.
			roots := len(a.commands.order)
			for _, scope := range []string{"filter", "background"} {
				cliUICall(t, a, f.req, "find", automation.UIRequest{View: pending.Find.ViewToken, Find: &automation.UIFindRequest{Scope: scope, Action: "retry"}}, "view_not_ready")
			}
			cliUICall(t, a, f.req, "find", automation.UIRequest{View: pending.Find.ViewToken, Find: &automation.UIFindRequest{Scope: "filter", Action: "join", Join: "or", Target: "0"}}, "invalid_arguments")
			cliUICall(t, a, f.req, "find.result", automation.UIRequest{Operation: ticket}, "")
			if len(a.commands.order) != roots || !p.primaryJob.Busy {
				t.Fatal("a rejected operation replaced the active filter")
			}
			status := outcome
			if outcome == "interrupted-on-restore" {
				// Capture before cancellation. Restoration installs the applied
				// list and keeps the saved request available for explicit retry.
				saved := roundTripFindPage(t, capturePage(p))
				readRun(t, a, f.wait, "task.cancel", a.cancelArguments(p.jobRefs(a.current())[pageHistorySlot]))
				s := a.current()
				p = newPage(p.repo, p.title, p.kind)
				applyPageInputs(p, saved)
				p.primary.begin(primaryTarget{saved: &saved, unverified: true}, p.primaryJob.Seq)
				s.pages.Replace(s.pages.Index(), p)
				f.page = p
				roots = len(a.commands.order)
				readRun(t, a, f.wait, "page.refresh", cmdexec.Args{})
				if len(a.commands.order) != roots+1 {
					t.Fatal("restore replayed an operation")
				}
				status = "canceled"
			} else if outcome == "canceled" {
				tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, a.current(), p) }, 1100, 540)
				if err := tt.Click("取消筛选"); err != nil {
					t.Fatal(err)
				}
			}
			if settled := f.wait(mustUICommandResult(t, a, r.RequestID)); settled.Status != status {
				t.Fatal(settled.Status, settled.Error)
			}
			state := f.locateState(t)
			core := f.pageState(t).HistorySearch
			filter := state.Search["filter"].(map[string]any)
			var frame historyFrame
			ui.NewTester(func(c *ui.Context) { frame = a.projectHistory(c, a.current(), p) }, 1100, 510).Frame()
			native := frame.model.Values()
			retry := native.ProgressAction
			if retry.Key == "" && len(native.JobControls) == 1 {
				retry = native.JobControls[0]
			}
			if !core.CanEdit || core.FilterStatus != status || core.FilterAction != "retry" || filter["status"] != status || filter["canRetry"] != true ||
				filter["canCancel"] == true || retry.Disabled || frame.plan.requests[retry.Key].ID != "page.query.retry" ||
				!slices.Equal(before, p.historyIndex.IDs()) || state.Find.ViewToken == pending.Find.ViewToken {
				t.Fatal("filter state diverged after failure or restore", core, filter, retry)
			}
			f.rejectFindToken(t, pending.Find.ViewToken)
			roots = len(a.commands.order)
			cliUICall(t, a, f.req, "find", automation.UIRequest{View: state.Find.ViewToken, Find: &automation.UIFindRequest{Scope: "filter", Action: "retry"}}, "")
			if len(a.commands.order) != roots+1 || !p.primaryJob.Busy || f.pageState(t).HistorySearch.FilterAction != "cancel" {
				t.Fatal("retry did not start one cancelable read")
			}
			finish := f.wait(mustUICommandResult(t, a, a.commands.order[roots]))
			if outcome == "failed" {
				if finish.Status != "failed" || !slices.Equal(before, p.historyIndex.IDs()) || f.pageState(t).HistorySearch.FilterAction != "retry" {
					t.Fatal("repeated failure replaced the list")
				}
			} else if finish.Status != "completed" || !slices.Equal(p.historyIndex.IDs(), before[1:]) || f.pageState(t).HistorySearch.FilterAction != "" {
				t.Fatal("retry lost the submitted request", finish.Status, finish.Error)
			}
		})
	}
}
