package cli

import (
	"strings"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// PublicSnapshot is the allowlist for the read-only state method. The CLI
// protocol exposes neither the internal command drafts nor raw result data.
type PublicSnapshot interface {
	Header() Header
	Repository(int) Tab
	Page(tab, index int) Page
	Job(int) Job
}
type Header struct {
	AppVersion, Build, ActiveRepository, ActivePage string
	Token                                           cmdkernel.StateToken
	Repositories, Jobs                              int
}
type Tab struct {
	ID, Name string
	Active   bool
	Pages    int
}
type Page struct {
	ID, Kind, Title, Commit, File, DetailMode, HistoryState, DetailState, FileState string
	Active                                                                          bool
}
type Job struct {
	Name, Owner, ExecutionID string
	Generation               uint64
	Loading                  bool
}

func ProjectState(state PublicSnapshot) automation.Response {
	v := state.Header()
	tabs := []any{}
	pages := []any{}
	jobs := []any{}
	pageCount := 0
	for i := range v.Repositories {
		r := state.Repository(i)
		if i < 128 {
			tabs = append(tabs, map[string]any{"id": r.ID, "name": r.Name, "active": r.Active, "pageCount": r.Pages})
		}
		if !r.Active {
			continue
		}
		pageCount = r.Pages
		for j := range r.Pages {
			if j >= 64 {
				break
			}
			p := state.Page(i, j)
			pages = append(pages, map[string]any{"id": p.ID, "kind": p.Kind, "title": p.Title, "active": p.Active, "commit": p.Commit, "file": p.File, "mode": p.DetailMode, "historyState": p.HistoryState, "detailState": p.DetailState, "fileState": p.FileState})
		}
	}
	jobCount := 0
	for i := range v.Jobs {
		j := state.Job(i)
		if !j.Loading {
			continue
		}
		jobCount++
		if len(jobs) < 64 {
			jobs = append(jobs, map[string]any{"name": j.Name, "owner": j.Owner, "generation": j.Generation, "executionId": j.ExecutionID})
		}
	}
	return Response(map[string]any{"version": 1, "appVersion": v.AppVersion, "build": v.Build, "token": v.Token, "activeRepository": v.ActiveRepository, "activePage": v.ActivePage, "repositories": tabs, "repositoriesOmitted": max(0, v.Repositories-len(tabs)), "pages": pages, "pagesOmitted": max(0, pageCount-len(pages)), "jobs": jobs, "jobsOmitted": max(0, jobCount-len(jobs)), "readOnly": true}, true)
}

type Command struct {
	ID, Title, Kind, Disabled string
	Parameters                []feature.Parameter
}

func ProjectCommands(run, query string, commands []Command) automation.Response {
	out := []any{}
	total := 0
	q := strings.ToLower(query)
	for _, s := range commands {
		if !strings.Contains(strings.ToLower(s.ID+" "+s.Title), q) {
			continue
		}
		total++
		if len(out) < 256 {
			out = append(out, map[string]any{"id": s.ID, "title": s.Title, "kind": s.Kind, "available": s.Disabled == "", "parameters": s.Parameters, "externalExecution": false})
		}
	}
	return Response(map[string]any{"run": run, "commands": out, "total": total, "omitted": total - len(out), "readOnly": true}, true)
}

type SequenceProgress struct {
	Mode, Cause      string
	Completed, Total int
}

func ProjectResult(req automation.Request, r cmdexec.Result, seq *SequenceProgress) automation.Response {
	tasks := []any{}
	for i, t := range r.Tasks {
		if i >= 64 {
			break
		}
		tasks = append(tasks, map[string]any{"kind": t.Kind, "status": t.Status})
	}
	data := map[string]any{"run": req.Run, "requestId": r.RequestID, "commandId": r.CommandID, "status": r.Status, "actionId": r.ActionID, "parentRequestId": r.ParentRequestID, "rootRequestId": r.RootRequestID, "stepId": r.StepID, "tasks": tasks, "taskCount": len(r.Tasks) + r.OmittedTasks, "receiptCount": len(r.Receipts)}
	if r.Error != nil {
		data["errorCode"] = r.Error.Code
	}
	if seq != nil {
		data["sequence"] = map[string]any{"mode": seq.Mode, "completed": seq.Completed, "total": seq.Total, "cause": seq.Cause}
	}
	return Response(data, r.Status != "accepted")
}

// PublicResult reads the original execution only after validating the run. It
// never triggers a second state observation or exposes unfiltered result data.
func PublicResult(req automation.Request, run string, lookup func(string) (cmdexec.Result, bool), sequence func(any) *SequenceProgress) automation.Response {
	if req.Run != run {
		return Error("stale_run")
	}
	r, ok := lookup(req.RequestID)
	if !ok {
		return Error("unknown_request")
	}
	return ProjectResult(req, r, sequence(r.Data))
}
